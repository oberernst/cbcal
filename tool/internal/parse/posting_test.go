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
		"manhattan-3":  {"manhattan-3-page.html", Headings},
		"queens-1":     {"queens-1-page.html", Headings},
		"queens-14":    {"queens-14-page.html", Headings},
		"brooklyn-15":  {"brooklyn-15-page.html", Entries},
		"brooklyn-12":  {"brooklyn-12-page.html", Entries},
		"brooklyn-16":  {"brooklyn-16-page.html", Entries},
		"brooklyn-13":  {"brooklyn-13-page.html", Dates},
		"queens-7":     {"queens-7-page.html", Dates},
		"queens-9":     {"queens-9-page.html", Dates},
		"queens-11":    {"queens-11-page.html", Dates},
		"manhattan-6":  {"manhattan-6-page.html", CB6M},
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
		{board: "manhattan-3", date: "2027-01-07", body: "health", start: "18:30", location: "Manhattan CB3 Office", address: "59 East 4th Street, New York, NY 10003"},
		{board: "manhattan-3", date: "2027-01-11", body: "sla", start: "18:30", location: "Manhattan CB3 Office", address: "59 East 4th Street, New York, NY 10003"},
		{board: "manhattan-3", date: "2027-01-14", body: "other", start: "18:30", location: "BRC Senior Services Center, 30 Delancey Street", title: "Parks, Recreation, Waterfront, & Resiliency Committee"},
		{board: "manhattan-3", date: "2027-01-21", body: "executive", start: "18:30", location: "Manhattan CB3 Office", address: "59 East 4th Street, New York, NY 10003"},
		{board: "manhattan-3", date: "2027-01-26", body: "board", start: "18:30", location: "PS 20", address: "166 Essex Street, New York, NY 10002"},
		{board: "queens-1", date: "2027-01-19", body: "board", start: "18:30"},
		{board: "queens-1", date: "2027-02-09", body: "environment", start: "18:30"},
		{board: "queens-1", date: "2026-12-08", body: "environment", start: "18:30", status: cancelled},
		{board: "queens-1", date: "2027-03-08", body: "housing", start: "18:30"},
		{board: "queens-1", date: "2026-11-24", body: "business", start: "18:30"},
		{board: "queens-14", date: "2026-12-08", body: "board", start: "19:00"},
		{board: "queens-14", date: "2026-11-10", body: "board", start: "19:00"},
		{board: "queens-14", date: "2026-12-14", body: "parks"},
		{board: "brooklyn-15", date: "2026-12-15", body: "board", start: "19:00", location: "Kingsborough Community College, Room U112, Faculty Dining Room", address: "2001 Oriental Boulevard, Brooklyn, NY 11235"},
		{board: "brooklyn-12", date: "2026-12-21", body: "zoning", start: "19:00", note: "Public Hearing"},
		{board: "brooklyn-12", date: "2026-12-22", body: "board", start: "19:00"},
		{board: "brooklyn-16", date: "2026-12-11", body: "seniors", start: "11:00", location: "Tilden Older Adult Center", address: "630 Mother Gaston Boulevard, Brooklyn, NY 11212"},
		{board: "brooklyn-16", date: "2026-12-14", body: "executive", start: "18:30", location: "Online", note: "no room"},
		{board: "brooklyn-16", date: "2026-12-15", body: "board", start: "19:00", location: "Brownsville Heritage House, 2nd Floor", address: "581 Mother Gaston Boulevard, Brooklyn, NY 11212"},
		{board: "brooklyn-13", date: "2026-12-16", body: "board", start: "19:00", location: "South Brooklyn Hospital, 2nd Floor Auditorium", address: "2601 Ocean Parkway, Brooklyn, NY 11235"},
		{board: "queens-7", date: "2027-01-25", body: "board", start: "19:00", location: "St. Luke–Msgr. Tosi Pastoral Center", address: "16-34 Clintonville Street, Whitestone, NY 11357"},
		{board: "queens-9", date: "2026-12-08", body: "board", start: "19:15", location: "Queens Borough Hall, Room 200", address: "120-55 Queens Boulevard, Kew Gardens, NY 11424"},
		{board: "queens-11", date: "2027-01-04", body: "board", start: "19:30"},
		{board: "queens-11", date: "2027-04-03", body: "board", start: "19:30", problem: "a Saturday"},
		{board: "manhattan-6", date: "2027-01-13", body: "board", start: "19:00", location: "Lewis Davis Pavilion", address: "25 Waterside Plaza, New York, NY 10010"},
		{board: "manhattan-6", date: "2027-01-07", body: "safety", start: "18:30", location: "Manhattan CB6 Office", address: "211 East 43rd Street, Suite 1404, New York, NY 10017"},
		{board: "manhattan-6", date: "2027-01-19", body: "housing", start: "18:30"},
		{board: "manhattan-6", date: "2027-03-15", body: "housing"},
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
	for name, f := range map[string]Func{"csv": CSV, "cb8m": CB8M, "calevents": CalEvents, "ics": ICS, "headings": Headings, "entries": Entries, "dates": Dates, "cb6m": CB6M} {
		for _, body := range []string{"", "<html><title>Access Denied</title></html>", "{}"} {
			if got, err := f(context.Background(), bronx4(t), Document{Fetched: fetched, Body: []byte(body)}); err == nil {
				t.Errorf("%s read %q as %+v", name, body, got)
			}
		}
	}
}

func TestDatesTakeTheYearOfTheCalendarTheyAreIn(t *testing.T) {
	got, err := Dates(context.Background(), boardFile(t, "queens-9"), load(t, "queens-9-page.html"))
	if err != nil || len(got) == 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	for _, o := range got {
		if o.Date > "2026-12-31" {
			t.Errorf("a date of the 2026 calendar was read as %s", o.Date)
		}
	}
}

func TestAMeetingHeldOnlyIfNecessaryIsTentative(t *testing.T) {
	d := Document{Fetched: fetched, Body: []byte("<p>2027 Calendar</p><p>All Board Meetings are at 7:15PM.</p><p>June 8th</p><p>** July 13th</p><p>Locations To Be Determined</p><p>** Meetings will be held if necessary</p>")}
	got, err := Dates(context.Background(), boardFile(t, "queens-9"), d)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Status != meeting.Confirmed || got[1].Status != meeting.Tentative || got[1].Start != "19:15" || got[1].Date != "2027-07-13" {
		t.Errorf("got %+v", got)
	}
}
