package parse

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

var unescape = strings.NewReplacer(`\\`, `\`, `\,`, `,`, `\;`, `;`, `\n`, "\n", `\N`, "\n")

// ICS reads an iCalendar feed. Only the first day of an event that repeats is
// read, and it is marked.
func ICS(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(d.Body), []byte("BEGIN:VCALENDAR")) {
		return nil, errors.New("not an iCalendar feed")
	}
	from, zone, err := since(board, d)
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(d.Body), "\r\n", "\n")
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)

	var found []meeting.Observation
	var p posting
	var tentative bool
	for line := range strings.SplitSeq(text, "\n") {
		name, value, _ := strings.Cut(line, ":")
		name, params, _ := strings.Cut(name, ";")
		switch name {
		case "BEGIN":
			if value == "VEVENT" {
				p, tentative = posting{url: d.URL}, false
			}
		case "SUMMARY":
			p.title = unescape.Replace(value)
		case "DESCRIPTION":
			p.about = unescape.Replace(value)
		case "URL":
			p.url = value
		case "LOCATION":
			p.location, p.address = printed(board, strip(unescape.Replace(value)))
		case "DTSTART":
			p.date, p.start = moment(value, params, zone)
		case "DTEND":
			_, p.end = moment(value, params, zone)
		case "RRULE":
			p.problem = "The board lists this as repeating; only its first day is shown"
		case "STATUS":
			p.cancelled, tentative = value == "CANCELLED", value == "TENTATIVE"
		case "END":
			if value != "VEVENT" || p.date < from {
				continue
			}
			o, ok := p.observe(board)
			if !ok {
				continue
			}
			if tentative && o.Status == meeting.Confirmed {
				o.Status = meeting.Tentative
			}
			found = append(found, o)
		}
	}
	return found, nil
}

func moment(value, params string, zone *time.Location) (meeting.Date, string) {
	if t, err := time.Parse("20060102", value); err == nil {
		return meeting.DateOf(t), ""
	}
	in := zone
	for p := range strings.SplitSeq(params, ";") {
		if id, ok := strings.CutPrefix(p, "TZID="); ok {
			if named, err := time.LoadLocation(strings.Trim(id, `"`)); err == nil {
				in = named
			}
		}
	}
	t, err := time.Parse("20060102T150405Z", value)
	if err != nil {
		if t, err = time.ParseInLocation("20060102T150405", value, in); err != nil {
			return "", ""
		}
	}
	t = t.In(zone)
	return meeting.DateOf(t), t.Format("15:04")
}
