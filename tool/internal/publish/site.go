package publish

import (
	"bytes"
	"cmp"
	_ "embed"
	"html/template"
	"net/url"
	"time"

	"cbcal/internal/meeting"
)

//go:embed page.html
var page string

var pageTemplate = template.Must(template.New("page").Parse(page))

type event struct {
	Date, Month, Day, Time, Title, Location, Address, Map, Status string
	Notes                                                         []string
	Sources                                                       []string
}

type linked struct {
	Context   string `json:"@context"`
	Type      string `json:"@type"`
	Name      string `json:"name"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate,omitempty"`
	Status    string `json:"eventStatus"`
	Location  any    `json:"location,omitempty"`
	Organizer any    `json:"organizer"`
}

// Site is a board's page. It lists every meeting, and the reader's own clock
// hides those that are over, so the page stays right between checks.
func Site(board meeting.Board, ms []meeting.Meeting, failing []string, checked meeting.Date) []byte {
	var events []event
	var data []linked
	for _, m := range ms {
		day, err := m.Date.Time()
		if err != nil {
			continue
		}
		e := event{
			Date: string(m.Date), Month: day.Format("January 2006"), Day: day.Format("Mon, Jan 2"), Time: "Time not posted",
			Title: m.Title, Location: m.Location, Address: m.Address, Status: string(m.Status), Sources: m.Sources, Notes: notes(m),
		}
		if m.Address != "" {
			e.Map = "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(m.Address)
		}
		from, to, timed := Hours(board, m)
		if timed {
			e.Time = from.Format("3:04 PM")
			if !unended(m) {
				e.Time += " – " + to.Format("3:04 PM")
			}
		}
		events = append(events, e)
		if m.Projected {
			continue
		}
		l := linked{
			Context: "https://schema.org", Type: "Event", Name: m.Title, StartDate: string(m.Date), Status: "https://schema.org/EventScheduled",
			Organizer: map[string]string{"@type": "GovernmentOrganization", "name": board.Name, "url": board.URL},
		}
		if timed {
			l.StartDate = from.Format(time.RFC3339)
			if !unended(m) {
				l.EndDate = to.Format(time.RFC3339)
			}
		}
		if m.Status == meeting.Cancelled {
			l.Status = "https://schema.org/EventCancelled"
		}
		if m.Location != "" {
			l.Location = map[string]string{"@type": "Place", "name": m.Location, "address": cmp.Or(m.Address, m.Location)}
		}
		data = append(data, l)
	}
	google := ""
	if board.GoogleCalendar != "" {
		google = "https://calendar.google.com/calendar/r?cid=" + url.QueryEscape(board.GoogleCalendar)
	}
	on := string(checked)
	if t, err := checked.Time(); err == nil {
		on = t.Format("January 2, 2006")
	}
	var out bytes.Buffer
	if err := pageTemplate.Execute(&out, map[string]any{
		"Board": board, "Events": events, "Data": data, "Google": google, "Failing": failing, "Checked": on,
	}); err != nil {
		panic(err)
	}
	return out.Bytes()
}

// notes is what a reader should know before relying on a meeting.
func notes(m meeting.Meeting) []string {
	var out []string
	if m.Projected {
		out = append(out, "Not posted yet. "+guess(m))
	}
	if unplaced(m) {
		out = append(out, noPlace)
	}
	out = append(out, m.Problems...)
	if m.Note != "" {
		out = append(out, m.Note)
	}
	return out
}
