package parse

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

var monthLast = regexp.MustCompile(`(?i) [-–] (?:january|february|march|april|may|june|july|august|september|october|november|december) 20\d\d$`)

// CB8M reads the list of meetings the site of Manhattan's Community Board 8
// is drawn from.
func CB8M(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	var list struct {
		Records *[]struct {
			ID, Name  string
			Start     time.Time `json:"startTime"`
			End       time.Time `json:"endTime"`
			Mode      string
			Address   string
			Cancelled bool `json:"canceled"`
		}
	}
	if err := json.Unmarshal(d.Body, &list); err != nil {
		return nil, err
	}
	if list.Records == nil {
		return nil, errors.New("not a list of meetings")
	}
	from, zone, err := since(board, d)
	if err != nil {
		return nil, err
	}
	var found []meeting.Observation
	for _, r := range *list.Records {
		start, end := r.Start.In(zone), r.End.In(zone)
		if r.Start.IsZero() || meeting.DateOf(start) < from {
			continue
		}
		p := posting{url: "https://cb8m.com/mtg/" + r.ID, title: monthLast.ReplaceAllString(r.Name, ""), date: meeting.DateOf(start), start: start.Format("15:04"), cancelled: r.Cancelled}
		if end.After(start) {
			p.end = end.Format("15:04")
		}
		if at, known := board.Find(r.Address); known {
			p.location, p.address = at.Name, at.Address
		} else if r.Address != "" {
			p.location, p.address = printed(board, strings.ReplaceAll(r.Address, "\n", ", "))
		} else if r.Mode == "Virtual" {
			p.location = online
		}
		if o, ok := p.observe(board); ok {
			found = append(found, o)
		}
	}
	return found, nil
}
