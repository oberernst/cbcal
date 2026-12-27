package publish

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cbcal/internal/meeting"
)

var updated = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func board(t *testing.T) meeting.Board {
	t.Helper()
	b, err := meeting.LoadBoard("../../../boards/bronx-4.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func meetings() []meeting.Meeting {
	return []meeting.Meeting{
		{ID: "bronx-4-housing-2027-01-1", Body: "housing", Title: "Housing & Land Use Committee", Date: "2027-01-04", Start: "18:30", End: "20:00",
			Location: "BronxCare, 1650 Grand Concourse; Murray Cohen Auditorium", Status: meeting.Confirmed, Sources: []string{"https://x/a.pdf"}, Sequence: 2, Updated: updated},
		{ID: "bronx-4-parks-2027-01-1", Body: "parks", Title: "Parks & Recreation Committee", Date: "2027-01-13", Start: "19:00", End: "20:30", Status: meeting.Cancelled, Updated: updated},
		{ID: "bronx-4-general-2027-01-1", Body: "general", Title: "General Board Meeting", Date: "2027-01-26", Status: meeting.Tentative, Projected: true, Updated: updated},
	}
}

func TestICSIsAFeedCalendarAppsAccept(t *testing.T) {
	ics := string(ICS(board(t), meetings()))
	unfolded := strings.ReplaceAll(ics, "\r\n ", "")
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n", "UID:bronx-4-housing-2027-01-1@cbcal\r\n", "SEQUENCE:2\r\n",
		"DTSTART:20270104T233000Z\r\n", "DTEND:20270105T010000Z\r\n", "DTSTAMP:20261226T120000Z\r\n",
		`LOCATION:BronxCare\, 1650 Grand Concourse\; Murray Cohen Auditorium`,
		"SUMMARY:CANCELLED: Parks & Recreation Committee\r\n",
		"SUMMARY:Tentative: General Board Meeting\r\n", "DTSTART;VALUE=DATE:20270126\r\n", "DTEND;VALUE=DATE:20270127\r\n",
		"STATUS:TENTATIVE\r\n", "END:VCALENDAR\r\n",
	} {
		if !strings.Contains(unfolded, want) {
			t.Errorf("the feed lacks %q", want)
		}
	}
	for line := range strings.SplitSeq(ics, "\r\n") {
		if len(line) > 75 || strings.Contains(line, "\n") {
			t.Errorf("a line is %d octets or holds a bare newline: %q", len(line), line)
		}
	}
	if ics != string(ICS(board(t), meetings())) {
		t.Error("the same meetings gave different bytes")
	}
}

func TestDescriptionSaysHowFarToTrustAnEvent(t *testing.T) {
	b, ms := board(t), meetings()
	if d := Description(b, ms[2]); !strings.Contains(d, "has not posted") || !strings.Contains(d, b.Phone) {
		t.Errorf("a projection reads %q", d)
	}
	ms[0].Problems = []string{"Listed as a Tuesday, but January 4 is a Monday"}
	if d := Description(b, ms[0]); !strings.Contains(d, "Check with the board: Listed as a Tuesday") || !strings.Contains(d, "https://x/a.pdf") {
		t.Errorf("a doubtful meeting reads %q", d)
	}
}

func TestJSONHoldsTheMeetings(t *testing.T) {
	var got struct {
		Board    struct{ ID, Name string }
		Meetings []meeting.Meeting
	}
	if err := json.Unmarshal(JSON(board(t), meetings()), &got); err != nil {
		t.Fatal(err)
	}
	if got.Board.ID != "bronx-4" || len(got.Meetings) != 3 {
		t.Errorf("got %+v", got)
	}
}

func TestSiteListsMeetingsAndSubscriptions(t *testing.T) {
	b := board(t)
	b.GoogleCalendar = "abc@group.calendar.google.com"
	ms := meetings()
	ms[0].Note = `<script>alert(1)</script>`
	page := string(Site(b, ms, []string{"pdf: 403"}, "2026-12-26"))
	for _, want := range []string{
		"Bronx Community Board 4", "Housing &amp; Land Use Committee", "Mon, Jan 4", "6:30 PM", "bronx-4.ics",
		"https://calendar.google.com/calendar/r?cid=abc%40group.calendar.google.com", `data-date="2027-01-26"`, "application/ld&#43;json", "pdf: 403", "Checked December 26, 2026",
	} {
		if !strings.Contains(strings.ReplaceAll(page, "application/ld+json", "application/ld&#43;json"), want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(page, "<script>alert") {
		t.Error("text read from a board reached the page unescaped")
	}
}

func TestFeedTellsWhatChangedLast(t *testing.T) {
	ms := meetings()
	ms[1].Updated = updated.Add(48 * 3600e9)
	feed := string(Atom(board(t), ms))
	first, second := strings.Index(feed, "CANCELLED: Parks"), strings.Index(feed, "Housing &amp; Land Use")
	if first < 0 || second < first || strings.Contains(feed, "Tentative: General") {
		t.Errorf("got %s", feed)
	}
	if !strings.Contains(feed, "bronx-4-parks-2027-01-1:0") {
		t.Error("an entry's ID does not name its revision")
	}
}
