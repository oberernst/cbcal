package parse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

// venue is where The Events Calendar says an event is. It writes one it lacks
// as [].
type venue struct{ Venue, Address, City, Zip string }

func (v *venue) UnmarshalJSON(b []byte) error {
	if bytes.HasPrefix(b, []byte("[")) {
		return nil
	}
	type plain venue
	return json.Unmarshal(b, (*plain)(v))
}

type tribeEvent struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Start       string `json:"start_date"`
	End         string `json:"end_date"`
	Whole       bool   `json:"all_day"`
	Venue       venue  `json:"venue"`
}

// Tribe reads the REST answer of The Events Calendar, a WordPress plugin:
// /wp-json/tribe/events/v1/events?per_page=50, at most fifty events. A list
// cut there is read to the end of its last whole month. Asked for with
// start_date=first+day+of+this+month it holds the meetings already over this
// month, which would otherwise look withdrawn. Its clock times are taken as the
// board's own whatever zone the site claims, since some leave WordPress set to
// UTC.
func Tribe(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	var answer struct {
		Pages  int           `json:"total_pages"`
		Events *[]tribeEvent `json:"events"`
	}
	if err := json.Unmarshal(d.Body, &answer); err != nil {
		return nil, err
	}
	if answer.Events == nil {
		return nil, errors.New("not a list of events")
	}
	events := *answer.Events
	if answer.Pages > 1 && len(events) > 0 {
		month := func(e tribeEvent) string { return meeting.Date(e.Start).Month() }
		cut := month(events[len(events)-1])
		if month(events[0]) == cut {
			return nil, errors.New("the list of events ends within its first month")
		}
		events = slices.DeleteFunc(events, func(e tribeEvent) bool { return month(e) == cut })
	}
	var found []meeting.Observation
	for _, e := range events {
		o, ok, err := e.read(board)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		at := slices.IndexFunc(found, func(f meeting.Observation) bool {
			return f.Body == o.Body && f.Title == o.Title && f.Date == o.Date && f.Start == o.Start && f.Status == o.Status
		})
		switch {
		case at < 0:
			found = append(found, o)
		case found[at].Problem != "" && o.Problem == "":
			found[at] = o
		}
	}
	return found, nil
}

func (e tribeEvent) read(board meeting.Board) (o meeting.Observation, ok bool, err error) {
	start, err := time.Parse(time.DateTime, e.Start)
	if err != nil {
		return o, false, fmt.Errorf("%s: %w", plain(e.Title), err)
	}
	p := posting{url: e.URL, title: e.Title, about: e.Description, date: meeting.DateOf(start)}
	if !e.Whole {
		p.start, p.end, p.problem = hours(start, e.End)
	}
	p.location, p.address = e.Venue.where(board)
	o, ok = p.observe(board)
	return o, ok, nil
}

// hours gives a meeting's clock times, and what is doubtful in them. An
// evening meeting entered as starting in the morning is a common slip.
func hours(start time.Time, until string) (from, to, problem string) {
	from = start.Format("15:04")
	end, err := time.Parse(time.DateTime, until)
	if err != nil || !end.After(start) {
		return from, "", ""
	}
	to = end.Format("15:04")
	posted := start.Format("3:04 PM") + " to " + end.Format("3:04 PM")
	if evening := start.Add(12 * time.Hour); evening.Before(end) {
		if meeting.DateOf(evening) != meeting.DateOf(start) || meeting.DateOf(end) != meeting.DateOf(start) {
			return from, to, "The board posted hours that run past the day"
		}
		return evening.Format("15:04"), to, "The board posted " + posted + ", taken to mean " + evening.Format("3:04 PM")
	}
	if end.Sub(start) > 6*time.Hour {
		return from, to, "The board posted " + posted + ", long for a meeting"
	}
	return from, to, ""
}

// where gives a venue's name and address.
func (v venue) where(board meeting.Board) (name, address string) {
	name = plain(v.Venue)
	street := plain(v.Address)
	if undecided.MatchString(name) || name+street == "" {
		return "", ""
	}
	if p, ok := board.Find(name + ", " + street); ok {
		return p.Name, p.Address
	}
	if street == "" || undecided.MatchString(street) {
		return name, ""
	}
	address = street
	if city := plain(v.City); city != "" {
		address += ", " + city
	}
	address = strings.TrimSpace(address + ", NY " + plain(v.Zip))
	if name == "" {
		name = street
	}
	return name, address
}
