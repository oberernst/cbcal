package parse

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"cbcal/internal/meeting"
)

var fetched = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func load(t *testing.T, name string) Document {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return Document{URL: "https://www.nyc.gov/site/bronxcb4/calendar/calendar.page", Body: b, Fetched: fetched}
}

func bronx4(t *testing.T) meeting.Board {
	t.Helper()
	b, err := meeting.LoadBoard("../../../boards/bronx-4.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDateListReadsTheBronx4Page(t *testing.T) {
	got, err := DateList(context.Background(), bronx4(t), load(t, "bronx-4-calendar.html"))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		body, date string
		status     meeting.Status
	}{
		{"municipal", "2026-11-04", meeting.Confirmed},
		{"housing", "2026-11-02", meeting.Confirmed},
		{"health", "2026-11-09", meeting.Confirmed},
		{"parks", "", meeting.Cancelled},
		{"youth", "2026-11-19", meeting.Confirmed},
		{"economic", "2026-11-17", meeting.Confirmed},
		{"executive", "2026-11-12", meeting.Confirmed},
		{"general", "2026-11-24", meeting.Confirmed},
	}
	if len(got) != len(want) {
		t.Fatalf("read %d meetings, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Body != w.body || string(g.Date) != w.date || g.Status != w.status || g.Month != "2026-11" {
			t.Errorf("%d: got %s %q %s in %s, want %+v", i, g.Body, g.Date, g.Status, g.Month, w)
		}
	}
}

func TestDateListPutsANewYearDateInTheNextYear(t *testing.T) {
	d := Document{Body: []byte(`<ul><li>January 4&nbsp; Housing Committee</li></ul>`), Fetched: fetched}
	got, err := DateList(context.Background(), bronx4(t), d)
	if err != nil || len(got) != 1 || got[0].Date != "2027-01-04" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestDateListWithNothingToReadIsAnError(t *testing.T) {
	d := Document{Body: []byte(`<html><title>Access Denied</title></html>`), Fetched: fetched}
	if _, err := DateList(context.Background(), bronx4(t), d); err == nil {
		t.Error("an empty page was read as an empty calendar")
	}
}

func TestLinksAreResolvedAndNewestFirst(t *testing.T) {
	src := bronx4(t).Sources[1]
	got, err := Links(load(t, "bronx-4-calendar.html"), src.Link, src.Latest)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://www.nyc.gov/assets/bronxcb4/downloads/pdf/2026/November-2026-Calendar.pdf",
		"https://www.nyc.gov/assets/bronxcb4/downloads/pdf/calendar/2026/October-2026-calendar.pdf",
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestALinkIsJudgedByItsWordsBeforeItsFileName(t *testing.T) {
	d := Document{URL: "https://www.nyc.gov/site/bronxcb5/calendar/calendar.page", Body: []byte(`
		<a href="/a/Agenda-2027.pdf">January 2027 Agenda</a>
		<a href="/a/October-2026.pdf">October 2026</a>
		<a href="/a/October-2026December-2026.pdf"><span>November</span> 2026</a>
		<a href="/a/-2026-CB1-Calendars-5.pdf">Download the December 2026 Calendar</a>`)}
	got, err := Links(d, `(?i)^(?:download the )?\pL+ 20\d\d(?: calendar)?$`, 2)
	if err != nil || len(got) != 2 || !strings.HasSuffix(got[0], "Calendars-5.pdf") || !strings.HasSuffix(got[1], "October-2026December-2026.pdf") {
		t.Errorf("got %v, %v", got, err)
	}
}
