// Package publish gives a board's meetings in the forms people read them in.
// The same meetings always give the same bytes.
package publish

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"cbcal/internal/meeting"
)

// usual is how long a meeting with no printed end is taken to last.
const usual = 90 * time.Minute

// Title is a meeting's name with its standing in front, which every calendar
// app shows. Many apps hide an event whose status is cancelled, so the title
// is what tells a subscriber.
func Title(m meeting.Meeting) string {
	switch m.Status {
	case meeting.Cancelled:
		return "CANCELLED: " + m.Title
	case meeting.Tentative:
		return "Tentative: " + m.Title
	}
	return m.Title
}

// Hours is when a meeting starts and ends. It is false for one with no time.
func Hours(board meeting.Board, m meeting.Meeting) (from, to time.Time, ok bool) {
	zone, err := time.LoadLocation(board.Timezone)
	if err != nil {
		return from, to, false
	}
	from, err = time.ParseInLocation("2006-01-02 15:04", string(m.Date)+" "+m.Start, zone)
	if err != nil {
		return from, to, false
	}
	to, err = time.ParseInLocation("2006-01-02 15:04", string(m.Date)+" "+m.End, zone)
	if err != nil {
		return from, from.Add(usual), true
	}
	if !to.After(from) {
		to = to.AddDate(0, 0, 1)
	}
	return from, to, true
}

const noPlace = "Place not posted"

// unended is a meeting with a start and no end, which is taken to last the
// usual time where a calendar needs one.
func unended(m meeting.Meeting) bool { return m.Start != "" && m.End == "" }

func unplaced(m meeting.Meeting) bool { return m.Location == "" && m.Status != meeting.Cancelled }

// guess says what of a projected meeting is only the usual.
func guess(m meeting.Meeting) string {
	if m.Location == "" {
		return "This is the usual day."
	}
	return "This is the usual day and place."
}

func Description(board meeting.Board, m meeting.Meeting) string {
	var lines []string
	if m.Projected {
		lines = append(lines, "The board has not posted this meeting. "+guess(m))
	}
	if unplaced(m) {
		lines = append(lines, noPlace+".")
	}
	if unended(m) && m.Status != meeting.Cancelled {
		lines = append(lines, "End time not posted, so 90 minutes are set aside.")
	}
	for _, p := range m.Problems {
		lines = append(lines, "Check with the board: "+p+".")
	}
	if m.Note != "" {
		lines = append(lines, m.Note)
	}
	for _, s := range m.Sources {
		lines = append(lines, "Source: "+s)
	}
	var contact []string
	for _, c := range []string{board.Name, board.Phone, board.Email} {
		if c != "" {
			contact = append(contact, c)
		}
	}
	return strings.Join(append(lines, strings.Join(contact, " · ")), "\n")
}

func JSON(board meeting.Board, ms []meeting.Meeting) []byte {
	type about struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		URL      string `json:"url"`
		Timezone string `json:"timezone"`
	}
	b, _ := json.MarshalIndent(struct {
		Board    about             `json:"board"`
		Meetings []meeting.Meeting `json:"meetings"`
	}{about{board.ID, board.Name, board.URL, board.Timezone}, ms}, "", "  ")
	return append(b, '\n')
}

var escape = strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, "\r", "", "\n", `\n`)

func ICS(board meeting.Board, ms []meeting.Meeting) []byte {
	var out strings.Builder
	line := func(format string, args ...any) { fold(&out, fmt.Sprintf(format, args...)) }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//cbcal//Community board meetings//EN")
	line("CALSCALE:GREGORIAN")
	line("METHOD:PUBLISH")
	line("NAME:%s", escape.Replace(board.Name))
	line("X-WR-CALNAME:%s", escape.Replace(board.Name))
	line("X-WR-TIMEZONE:%s", board.Timezone)
	line("REFRESH-INTERVAL;VALUE=DURATION:PT4H")
	line("X-PUBLISHED-TTL:PT4H")
	for _, m := range ms {
		line("BEGIN:VEVENT")
		line("UID:%s@cbcal", m.ID)
		line("DTSTAMP:%s", stamp(m.Updated))
		line("LAST-MODIFIED:%s", stamp(m.Updated))
		line("SEQUENCE:%d", m.Sequence)
		if from, to, ok := Hours(board, m); ok {
			line("DTSTART:%s", stamp(from))
			line("DTEND:%s", stamp(to))
		} else if day, err := m.Date.Time(); err == nil {
			line("DTSTART;VALUE=DATE:%s", day.Format("20060102"))
			line("DTEND;VALUE=DATE:%s", day.AddDate(0, 0, 1).Format("20060102"))
		}
		line("SUMMARY:%s", escape.Replace(Title(m)))
		if where := m.Where(); where != "" {
			line("LOCATION:%s", escape.Replace(where))
		}
		line("DESCRIPTION:%s", escape.Replace(Description(board, m)))
		if board.URL != "" {
			line("URL:%s", board.URL)
		}
		if m.Status == meeting.Confirmed {
			line("STATUS:CONFIRMED")
		} else {
			line("STATUS:TENTATIVE")
			line("TRANSP:TRANSPARENT")
		}
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return []byte(out.String())
}

func stamp(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// fold writes a line in pieces of at most 75 octets, never splitting a
// character.
func fold(out *strings.Builder, line string) {
	room := 75
	for len(line) > room {
		cut := room
		for !utf8.RuneStart(line[cut]) {
			cut--
		}
		out.WriteString(line[:cut] + "\r\n ")
		line, room = line[cut:], 74
	}
	out.WriteString(line + "\r\n")
}
