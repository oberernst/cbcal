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

// ICS reads an iCalendar feed, such as the public address of a Google
// Calendar, from the month before the day it was read. Only the first day of
// an event that repeats is read, and it is marked.
func ICS(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(d.Body), []byte("BEGIN:VCALENDAR")) {
		return nil, errors.New("not an iCalendar feed")
	}
	zone, err := time.LoadLocation(board.Timezone)
	if err != nil {
		return nil, err
	}
	since := meeting.DateOf(d.Fetched.In(zone).AddDate(0, -1, 0))
	text := strings.ReplaceAll(string(d.Body), "\r\n", "\n")
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)

	var found []meeting.Observation
	var o meeting.Observation
	var title string
	for line := range strings.SplitSeq(text, "\n") {
		name, value, _ := strings.Cut(line, ":")
		name, params, _ := strings.Cut(name, ";")
		switch name {
		case "BEGIN":
			if value == "VEVENT" {
				o, title = meeting.Observation{URL: d.URL, Status: meeting.Confirmed}, ""
			}
		case "SUMMARY":
			title = unescape.Replace(value)
		case "LOCATION":
			o.Location = unescape.Replace(value)
		case "DTSTART":
			o.Date, o.Start = moment(value, params, zone)
			o.Month = o.Date.Month()
		case "DTEND":
			_, o.End = moment(value, params, zone)
		case "RRULE":
			o.Problem = "The board lists this as repeating; only its first day is shown"
		case "STATUS":
			switch value {
			case "CANCELLED":
				o.Status = meeting.Cancelled
			case "TENTATIVE":
				o.Status = meeting.Tentative
			}
		case "END":
			body, ok := board.Body(title)
			if value != "VEVENT" || !ok || o.Date < since {
				continue
			}
			if cancelled.MatchString(title) {
				o.Status = meeting.Cancelled
			}
			o.Body = body.ID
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
