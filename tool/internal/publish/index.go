package publish

import (
	"bytes"
	"encoding/json"
	"html/template"
	"slices"
	"time"

	"cbcal/internal/meeting"
	"cbcal/internal/publish/citymap"
)

// Covered is a board whose calendar is read, with what was read.
type Covered struct {
	Board    meeting.Board
	Meetings []meeting.Meeting
	Checked  meeting.Date
}

type mapBoard struct {
	citymap.Board
	Covered *mapCovered `json:"covered,omitempty"`
}

type mapCovered struct {
	Page     string          `json:"page"`
	Feed     string          `json:"feed,omitempty"`
	Phone    string          `json:"phone,omitempty"`
	Email    string          `json:"email,omitempty"`
	Checked  meeting.Date    `json:"checked"`
	Streets  json.RawMessage `json:"streets"`
	Meetings []mapMeeting    `json:"meetings"`
}

type mapMeeting struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Date    meeting.Date   `json:"date"`
	From    string         `json:"from,omitempty"`
	To      string         `json:"to,omitempty"`
	Until   string         `json:"until,omitempty"`
	Status  meeting.Status `json:"status"`
	Place   string         `json:"place,omitempty"`
	Address string         `json:"address,omitempty"`
	At      []float64      `json:"at,omitempty"`
	Notes   []string       `json:"notes,omitempty"`
}

var indexTemplate = template.Must(template.New("index").Parse(citymap.Page))

// Index is the map of every board in the city, the covered ones filled in.
func Index(covered []Covered) []byte {
	var boards []mapBoard
	for _, b := range citymap.Boards() {
		m := mapBoard{Board: b}
		if at := slices.IndexFunc(covered, func(c Covered) bool { return c.Board.ID == b.ID }); at >= 0 {
			m.Covered = cover(covered[at])
		}
		boards = append(boards, m)
	}
	var out bytes.Buffer
	if err := indexTemplate.Execute(&out, map[string]any{
		"Style": template.CSS(citymap.Style()), "Script": template.JS(citymap.Script()), "Covered": covered, "Total": len(boards),
		"Data": map[string]any{"city": citymap.City, "boards": boards},
	}); err != nil {
		panic(err)
	}
	return out.Bytes()
}

func cover(c Covered) *mapCovered {
	out := &mapCovered{
		Page: c.Board.ID + ".html", Phone: c.Board.Phone, Email: c.Board.Email, Checked: c.Checked,
		Streets: citymap.Streets(c.Board.ID), Meetings: []mapMeeting{},
	}
	if slices.Contains(c.Board.Publish, "ics") {
		out.Feed = c.Board.ID + ".ics"
	}
	for _, m := range c.Meetings {
		if m.Date < c.Checked {
			continue
		}
		x := mapMeeting{ID: m.ID, Title: m.Title, Date: m.Date, Status: m.Status, Place: m.Location, Address: m.Address, Notes: notes(m)}
		if from, to, ok := Hours(c.Board, m); ok {
			x.From, x.To = from.Format(time.RFC3339), to.Format(time.RFC3339)
			if unended(m) {
				x.Until = "unposted"
			}
		}
		for _, p := range c.Board.Places {
			if p.Address == m.Address && p.At != [2]float64{} {
				x.At = p.At[:]
			}
		}
		out.Meetings = append(out.Meetings, x)
	}
	return out
}
