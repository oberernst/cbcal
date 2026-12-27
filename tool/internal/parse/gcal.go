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

var (
	held    = regexp.MustCompile(`(?i)^\W*(?:on )?hold\b\W*`)
	prefix  = regexp.MustCompile(`^\w*CB\d+:\s*`)
	country = regexp.MustCompile(`, (?:USA|United States)$`)
	address = regexp.MustCompile(`(?i)https?://\S+`)
)

type googleTime struct {
	Date meeting.Date `json:"date"`
	At   time.Time    `json:"dateTime"`
}

// GoogleCalendar reads the events of a public Google Calendar as its API lists
// them, each day of one that repeats apart. An event that repeats may have no
// last day, so those past meeting.MonthsAhead are left out. A calendar kept for
// one committee can be empty.
func GoogleCalendar(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	var answer struct {
		Items *[]struct {
			Status      string     `json:"status"`
			Summary     string     `json:"summary"`
			Description string     `json:"description"`
			Location    string     `json:"location"`
			Start       googleTime `json:"start"`
			End         googleTime `json:"end"`
		} `json:"items"`
	}
	if err := json.Unmarshal(d.Body, &answer); err != nil {
		return nil, err
	}
	if answer.Items == nil {
		return nil, errors.New("not a list of events")
	}
	from, zone, err := since(board, d)
	if err != nil {
		return nil, err
	}
	now := d.Fetched.In(zone)
	until := meeting.DateOf(time.Date(now.Year(), now.Month()+meeting.MonthsAhead+1, 1, 0, 0, 0, 0, zone))

	var found []meeting.Observation
	for _, e := range *answer.Items {
		title := strings.ReplaceAll(prefix.ReplaceAllString(strip(e.Summary), ""), "*", "")
		p := posting{
			url: d.URL, title: title, about: e.Description, date: e.Start.Date,
			cancelled: e.Status == "cancelled", tentative: e.Status == "tentative",
		}
		if !e.Start.At.IsZero() {
			start, err := time.Parse(time.DateTime, e.Start.At.In(zone).Format(time.DateTime))
			if err != nil {
				return nil, err
			}
			p.date = meeting.DateOf(start)
			p.start, p.end, p.problem = hours(start, e.End.At.In(zone).Format(time.DateTime))
		}
		if p.date < from || p.date >= until {
			continue
		}
		if held.MatchString(title) {
			p.title, p.tentative, p.problem = held.ReplaceAllString(title, ""), true, "The board has this day on hold"
		}
		p.location, p.address = whereabouts(board, e.Location)
		if address.MatchString(e.Location) {
			p.about += " " + e.Location
		}
		if o, ok := p.observe(board); ok {
			found = append(found, o)
		}
	}
	return found, nil
}

// whereabouts gives the name and address of the place an event is put at. Some
// boards put the link to join there, which is no place.
func whereabouts(board meeting.Board, text string) (name, at string) {
	text = country.ReplaceAllString(strip(address.ReplaceAllString(text, "")), "")
	if p, ok := board.Find(text); ok {
		return p.Name, p.Address
	}
	if remotely.MatchString(text) {
		return online, ""
	}
	return printed(board, text)
}
