package parse

import (
	"context"
	"strings"
	"testing"

	"cbcal/internal/meeting"
)

func TestICSReadsAFeed(t *testing.T) {
	feed := strings.ReplaceAll(`BEGIN:VCALENDAR
BEGIN:VEVENT
DTSTART:20270104T233000Z
DTEND:20270105T010000Z
SUMMARY:Housing & Land Use Commit
 tee Meeting
LOCATION:1650 Grand Concourse\, Bronx
STATUS:CONFIRMED
END:VEVENT
BEGIN:VEVENT
DTSTART;TZID=America/New_York:20270113T190000
SUMMARY:CANCELLED - Parks Committee
END:VEVENT
BEGIN:VEVENT
DTSTART;VALUE=DATE:20270126
SUMMARY:General Board Meeting
END:VEVENT
BEGIN:VEVENT
DTSTART;VALUE=DATE:20270118
SUMMARY:Office closed
END:VEVENT
BEGIN:VEVENT
DTSTART:20200106T233000Z
SUMMARY:Housing Committee
END:VEVENT
END:VCALENDAR
`, "\n", "\r\n")
	got, err := ICS(context.Background(), bronx4(t), Document{Body: []byte(feed), Fetched: fetched})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	if g := got[0]; g.Body != "housing" || g.Date != "2027-01-04" || g.Start != "18:30" || g.End != "20:00" || g.Location != "BronxCare, Murray Cohen Auditorium" {
		t.Errorf("got %+v", g)
	}
	if g := got[1]; g.Status != meeting.Cancelled || g.Start != "19:00" || g.Date != "2027-01-13" {
		t.Errorf("got %+v", g)
	}
	if g := got[2]; g.Date != "2027-01-26" || g.Start != "" {
		t.Errorf("got %+v", g)
	}
	if _, err := ICS(context.Background(), bronx4(t), Document{Body: []byte("<html>"), Fetched: fetched}); err == nil {
		t.Error("a page was read as a feed")
	}
}
