package parse

import (
	"context"
	"strings"
	"testing"

	"cbcal/internal/meeting"
)

func TestEachBoardIsReadAsPosted(t *testing.T) {
	read := map[string]struct {
		file string
		with Func
	}{
		"bronx-2":      {"bronx-2-calevents.js", CalEvents},
		"brooklyn-1":   {"brooklyn-1-calevents.js", CalEvents},
		"brooklyn-4":   {"brooklyn-4-calevents.js", CalEvents},
		"brooklyn-18":  {"brooklyn-18-calevents.js", CalEvents},
		"queens-5":     {"queens-5-calendar_events.js", CalEvents},
		"brooklyn-9":   {"brooklyn-9.csv", CSV},
		"manhattan-8":  {"manhattan-8.json", CB8M},
		"manhattan-12": {"manhattan-12.ics", ICS},
	}
	const cancelled = meeting.Cancelled
	for _, c := range []struct {
		board, date, body    string
		start, end           string
		location, address    string
		status               meeting.Status
		title, note, problem string
	}{
		{board: "bronx-2", date: "2027-01-05", body: "health", start: "18:00", location: "Bronx CB2 Office", address: "1029 East 163rd Street, Suite 202, Bronx, NY 10459"},
		{board: "bronx-2", date: "2027-01-27", body: "board", start: "18:00", location: "Open Arms", address: "858 Westchester Avenue, Bronx, NY 10459"},
		{board: "bronx-2", date: "2027-01-13", body: "youth", start: "18:00", location: "PS 333", address: "888 Rev. James A. Polite Avenue, Bronx, NY 10459"},
		{board: "bronx-2", date: "2026-12-02", body: "events", start: "12:00", location: "Bronx CB2 Office", address: "1029 East 163rd Street, Suite 202, Bronx, NY 10459"},
		{board: "bronx-2", date: "2026-12-02", body: "housing", start: "18:00", location: "Bronx CB2 Office", address: "1029 East 163rd Street, Suite 202, Bronx, NY 10459"},
		{board: "brooklyn-1", date: "2027-01-12", body: "board", start: "18:00", location: "Borinquen Plaza Senior Center", address: "80 Seigel Street, Brooklyn, NY 11206"},
		{board: "brooklyn-1", date: "2027-01-04", body: "environment", start: "18:15", location: "Brooklyn CB1 District Office", address: "435 Graham Avenue, Brooklyn, NY 11211"},
		{board: "brooklyn-1", date: "2026-12-01", body: "land", start: "18:00", location: "Polish & Slavic Center", address: "176 Java Street, Brooklyn, NY 11222", note: "Economic Development Committees"},
		{board: "brooklyn-4", date: "2026-12-16", body: "board", start: "18:00", location: "Online", note: "no room"},
		{board: "brooklyn-4", date: "2026-12-08", body: "licenses", start: "18:00", location: "Online", note: "no room"},
		{board: "brooklyn-18", date: "2027-01-20", body: "board", start: "19:00", location: "Online", note: "no room"},
		{board: "brooklyn-18", date: "2026-12-14", body: "sla", start: "18:30", location: "Brooklyn CB18 Office", address: "1097 Bergen Avenue, Brooklyn, NY 11234"},
		{board: "brooklyn-18", date: "2026-12-14", body: "planning", start: "18:45", location: "Brooklyn CB18 Office", address: "1097 Bergen Avenue, Brooklyn, NY 11234"},
		{board: "queens-5", date: "2027-01-13", body: "board", start: "19:30"},
		{board: "brooklyn-9", date: "2027-01-07", body: "environment", start: "19:00", end: "20:30", location: "Brooklyn CB9 Office", address: "890 Nostrand Avenue, Brooklyn, NY 11225", status: cancelled},
		{board: "manhattan-8", date: "2026-12-09", body: "land", start: "18:30", end: "21:30", location: "The Mezzanine, Northeastern University", address: "221 East 71st Street, New York, NY 10021", status: cancelled},
		{board: "manhattan-8", date: "2027-01-06", body: "roosevelt", start: "18:30", end: "20:30", location: "Online", status: cancelled},
		{board: "manhattan-8", date: "2027-01-20", body: "board", start: "18:30", end: "21:30"},
		{board: "manhattan-8", date: "2027-01-12", body: "other", start: "18:30", end: "20:30", location: "Online", title: "Voting Reform and Charter Revision Task Force"},
		{board: "manhattan-12", date: "2027-01-26", body: "general", start: "18:30", end: "20:30", location: "CB12M District Office", address: "530 West 166th Street, 6th Floor, New York, NY 10032"},
	} {
		t.Run(c.board+" "+c.date+" "+c.body, func(t *testing.T) {
			from := read[c.board]
			got, err := from.with(context.Background(), boardFile(t, c.board), load(t, from.file))
			if err != nil {
				t.Fatal(err)
			}
			var on []meeting.Observation
			for _, o := range got {
				if string(o.Date) == c.date && o.Body == c.body {
					on = append(on, o)
				}
			}
			if len(on) != 1 {
				t.Fatalf("%d such meetings that day: %+v", len(on), on)
			}
			o := on[0]
			if c.status == "" {
				c.status = meeting.Confirmed
			}
			if o.Start != c.start || o.End != c.end || o.Location != c.location || o.Address != c.address || o.Status != c.status || o.Title != c.title {
				t.Errorf("got %+v", o)
			}
			if (c.note == "") != (o.Note == "") || !strings.Contains(o.Note, c.note) {
				t.Errorf("note %q, want %q", o.Note, c.note)
			}
			if (c.problem == "") != (o.Problem == "") || !strings.Contains(o.Problem, c.problem) {
				t.Errorf("problem %q, want %q", o.Problem, c.problem)
			}
			for _, o := range got {
				if o.Date < "2026-11-01" {
					t.Errorf("read a meeting of %s", o.Date)
				}
			}
		})
	}
}

func TestCalEventsGivesAPlaceTheBoardFileLacks(t *testing.T) {
	d := Document{Fetched: fetched, Body: []byte(`calEvents[calEvents.length] = '1/7/2027|<p><strong>Women\'s Issues Committee Meeting</strong><br>When: Friday, January 8, 2027<br><strong>Time:</strong> 6:30 PM - 8:00 PM<br><strong>Place:</strong> National Congress of Neighborhood Women<br>249 Manhattan Avenue<br>Brooklyn, NY 11211</p>||0|na|';`)}
	got, err := CalEvents(context.Background(), boardFile(t, "brooklyn-1"), d)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if o := got[0]; o.Body != "women" || o.Start != "18:30" || o.End != "20:00" || o.Location != "National Congress of Neighborhood Women" || o.Address != "249 Manhattan Avenue, Brooklyn, NY 11211" {
		t.Errorf("got %+v", o)
	}
	if o := got[0]; !strings.Contains(o.Problem, "January 8") {
		t.Errorf("problem %q does not say the board gives two days", o.Problem)
	}
}

func TestAListThatIsNotOneIsAnError(t *testing.T) {
	for name, f := range map[string]Func{"csv": CSV, "cb8m": CB8M, "calevents": CalEvents, "ics": ICS} {
		for _, body := range []string{"", "<html><title>Access Denied</title></html>", "{}"} {
			if got, err := f(context.Background(), bronx4(t), Document{Fetched: fetched, Body: []byte(body)}); err == nil {
				t.Errorf("%s read %q as %+v", name, body, got)
			}
		}
	}
}
