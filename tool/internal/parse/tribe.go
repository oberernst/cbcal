package parse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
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

const online = "Online"

var (
	inline    = regexp.MustCompile(`(?i)</?(?:a|b|em|font|i|span|strong|sup|u)\b[^>]*>`)
	off       = regexp.MustCompile(`(?i)\b(cancell?ed|postponed)\b`)
	offFirst  = regexp.MustCompile(`(?i)^\W*(?:this meeting (?:is|has been) )?(cancell?ed|postponed)\b`)
	standing  = regexp.MustCompile(`(?i)^\W*(?:meeting )?(?:cancell?ed|postponed)\W*|\W+(?:cancell?ed|postponed)\W*$`)
	telling   = regexp.MustCompile(`(?i)\b(amended|hearings?|joint|only|rescheduled|session|tbd)\b`)
	undecided = regexp.MustCompile(`(?i)\b(tbd|to be determined)\b`)
	remote    = regexp.MustCompile(`(?i)\bvirtual(ly)? only\b|\bvirtual meeting only\b|\bno in[- ]person\b|\b(completely|entirely|fully) (remote|virtual)\b`)
	present   = regexp.MustCompile(`(?i)\bin[- ]person\b`)
	joining   = regexp.MustCompile(`(?i)\b(webex\.com|zoom\.us|zoomgov\.com|teams\.microsoft\.com)/`)
)

// plain is the text of a piece of HTML. A tag within a word leaves it whole.
func plain(s string) string {
	s = tag.ReplaceAllString(inline.ReplaceAllString(s, ""), " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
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
	title, about := plain(e.Title), plain(e.Description)
	bodies := board.Named(title)
	if len(bodies) == 0 {
		return o, false, nil
	}
	start, err := time.Parse(time.DateTime, e.Start)
	if err != nil {
		return o, false, fmt.Errorf("%s: %w", title, err)
	}
	body := bodies[0]
	o = meeting.Observation{URL: e.URL, Body: body.ID, Date: meeting.DateOf(start), Month: meeting.DateOf(start).Month(), Status: meeting.Confirmed}
	if body.Name == "" {
		o.Title = standing.ReplaceAllString(title, "")
	}
	if !e.Whole {
		o.Start, o.End, o.Problem = hours(start, e.End)
	}
	o.Location, o.Address = e.where(board, title, about)
	var notes []string
	if o.Location == "" && !present.MatchString(about) && joining.MatchString(e.Description) {
		o.Location = online
		notes = append(notes, "The board posted a link to join and no room")
	}

	said := off.FindString(title)
	if first := offFirst.FindStringSubmatch(about); said == "" && first != nil {
		said = first[1]
	}
	if said != "" {
		o.Status = meeting.Cancelled
		if strings.EqualFold(said, "postponed") {
			notes = append(notes, "Postponed by the board")
		}
	}
	if o.Title == "" && !strings.EqualFold(title, body.Name) && (len(bodies) > 1 || telling.MatchString(title)) {
		notes = append(notes, fmt.Sprintf("Posted as “%s”", title))
	}
	o.Note = strings.Join(notes, ". ")
	return o, true, nil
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

// where gives the place and address of an event. Boards that leave its venue
// out often write the place in its description.
func (e tribeEvent) where(board meeting.Board, title, about string) (name, address string) {
	if remote.MatchString(title) {
		return online, ""
	}
	name = plain(e.Venue.Venue)
	street := plain(e.Venue.Address)
	if !undecided.MatchString(name) && name+street != "" {
		if p, ok := board.Find(name + ", " + street); ok {
			return p.Name, p.Address
		}
		if street == "" || undecided.MatchString(street) {
			return name, ""
		}
		address = street
		if city := plain(e.Venue.City); city != "" {
			address += ", " + city
		}
		address = strings.TrimSpace(address + ", NY " + plain(e.Venue.Zip))
		if name == "" {
			name = street
		}
		return name, address
	}
	if remote.MatchString(about) {
		return online, ""
	}
	if p, ok := board.Find(about); ok {
		return p.Name, p.Address
	}
	return "", ""
}
