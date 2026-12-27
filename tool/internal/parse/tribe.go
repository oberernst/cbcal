package parse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

// place is a venue. The Events Calendar writes one it lacks as [].
type place struct{ Venue, Address, City string }

func (p *place) UnmarshalJSON(b []byte) error {
	if bytes.HasPrefix(b, []byte("[")) {
		return nil
	}
	type plain place
	return json.Unmarshal(b, (*plain)(p))
}

// Tribe reads the REST answer of The Events Calendar, a WordPress plugin:
// /wp-json/tribe/events/v1/events?per_page=50, the fifty events ahead. Its
// clock times are taken as the board's own whatever zone the site claims,
// since some leave WordPress set to UTC.
func Tribe(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	var answer struct {
		Events *[]struct {
			Title string `json:"title"`
			URL   string `json:"url"`
			Start string `json:"start_date"`
			End   string `json:"end_date"`
			Whole bool   `json:"all_day"`
			Venue place  `json:"venue"`
		} `json:"events"`
	}
	if err := json.Unmarshal(d.Body, &answer); err != nil {
		return nil, err
	}
	if answer.Events == nil {
		return nil, errors.New("not a list of events")
	}
	var found []meeting.Observation
	for _, e := range *answer.Events {
		title := html.UnescapeString(e.Title)
		body, ok := board.Body(title)
		if !ok {
			continue
		}
		start, err := time.Parse(time.DateTime, e.Start)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", title, err)
		}
		where := slices.DeleteFunc([]string{e.Venue.Venue, e.Venue.Address, e.Venue.City}, func(s string) bool { return s == "" })
		o := meeting.Observation{
			URL: e.URL, Body: body.ID, Date: meeting.DateOf(start), Month: meeting.DateOf(start).Month(),
			Location: html.UnescapeString(strings.Join(where, ", ")), Status: meeting.Confirmed,
		}
		if !e.Whole {
			o.Start = start.Format("15:04")
			if end, err := time.Parse(time.DateTime, e.End); err == nil {
				o.End = end.Format("15:04")
			}
		}
		if cancelled.MatchString(title) {
			o.Status = meeting.Cancelled
		}
		if !slices.ContainsFunc(found, func(f meeting.Observation) bool {
			return f.Body == o.Body && f.Date == o.Date && f.Start == o.Start && f.Status == o.Status
		}) {
			found = append(found, o)
		}
	}
	return found, nil
}
