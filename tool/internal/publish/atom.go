package publish

import (
	"encoding/xml"
	"fmt"
	"slices"
	"time"

	"cbcal/internal/meeting"
)

// recent is how many changes the feed of changes goes back.
const recent = 40

type atomLink struct {
	Href string `xml:"href,attr"`
}

type atomEntry struct {
	ID      string   `xml:"id"`
	Title   string   `xml:"title"`
	Updated string   `xml:"updated"`
	Link    atomLink `xml:"link"`
	Content string   `xml:"content"`
}

type atomFeed struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated string      `xml:"updated"`
	Author  string      `xml:"author>name"`
	Entries []atomEntry `xml:"entry"`
}

// Atom is a feed of the meetings posted, moved or cancelled, the latest
// change first. Each change is an entry of its own. Projections are left out.
func Atom(board meeting.Board, ms []meeting.Meeting) []byte {
	posted := slices.DeleteFunc(slices.Clone(ms), func(m meeting.Meeting) bool { return m.Projected })
	slices.SortStableFunc(posted, func(a, b meeting.Meeting) int { return b.Updated.Compare(a.Updated) })
	if len(posted) > recent {
		posted = posted[:recent]
	}
	feed := atomFeed{ID: "tag:cbcal,2026:" + board.ID, Title: board.Name + " meeting changes", Author: board.Name, Updated: time.Unix(0, 0).UTC().Format(time.RFC3339)}
	for i, m := range posted {
		at := m.Updated.Format(time.RFC3339)
		if i == 0 {
			feed.Updated = at
		}
		when := string(m.Date)
		if from, _, ok := Hours(board, m); ok {
			when = from.Format("Monday, January 2, 2006 at 3:04 PM")
		}
		content := when
		if where := m.Where(); where != "" {
			content += "\n" + where
		}
		feed.Entries = append(feed.Entries, atomEntry{
			ID: fmt.Sprintf("tag:cbcal,2026:%s:%d", m.ID, m.Sequence), Title: Title(m) + ", " + when, Updated: at,
			Link: atomLink{board.URL}, Content: content + "\n" + Description(board, m),
		})
	}
	b, err := xml.MarshalIndent(feed, "", " ")
	if err != nil {
		panic(err)
	}
	return append([]byte(xml.Header), append(b, '\n')...)
}
