package fetch

import (
	"context"
	"encoding/json"
	"net/url"
	"time"

	"cbcal/internal/meeting"
)

// events reads a Google Calendar from last month to meeting.MonthsAhead, with
// a day to spare at each end for the board's time zone. Google can cut an
// answer anywhere, so its pages are put together. Only the fields a meeting is
// read from are asked for, which leaves out who made an event or is invited.
func (c *Client) events(ctx context.Context, address string, turn func(context.Context) error) ([]byte, error) {
	now := c.now().UTC()
	early := now.AddDate(0, 0, -1)
	query := url.Values{
		"singleEvents": {"true"},
		"orderBy":      {"startTime"},
		"maxResults":   {"2500"},
		"timeMin":      {time.Date(early.Year(), early.Month()-1, 0, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)},
		"timeMax":      {time.Date(now.Year(), now.Month()+meeting.MonthsAhead+1, 2, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)},
		"fields":       {"nextPageToken,items(status,summary,description,location,start,end)"},
	}
	type page struct {
		Next  string            `json:"nextPageToken,omitempty"`
		Items []json.RawMessage `json:"items"`
	}
	all := page{Items: []json.RawMessage{}}
	for {
		if err := turn(ctx); err != nil {
			return nil, err
		}
		body, err := c.twice(ctx, address+"?"+query.Encode(), turn)
		if err != nil {
			return nil, err
		}
		var p page
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, err
		}
		all.Items = append(all.Items, p.Items...)
		if p.Next == "" {
			return json.Marshal(all)
		}
		query.Set("pageToken", p.Next)
	}
}
