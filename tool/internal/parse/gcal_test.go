package parse

import (
	"context"
	"strings"
	"testing"

	"cbcal/internal/meeting"
)

func TestGoogleCalendarReadsWhatEachBoardPosts(t *testing.T) {
	jay := "350 Jay Street, 8th Floor, Brooklyn, NY 11201"
	for _, c := range []struct {
		board, file, date, body string
		start, end              string
		location, address       string
		status                  meeting.Status
		title, note, problem    string
	}{
		{board: "brooklyn-2", date: "2027-01-05", body: "health", start: "18:00", end: "20:00", location: "Brooklyn CB2 Office", address: jay},
		{board: "brooklyn-2", date: "2026-11-18", body: "board", start: "18:00", end: "20:00", location: "St. Francis College", address: "179 Livingston Street, Brooklyn, NY 11201"},
		{board: "brooklyn-2", date: "2026-11-04", body: "other", start: "18:00", end: "20:00", location: "150 South Portland Avenue", address: "150 South Portland Avenue, Brooklyn, NY 11217", title: "ELURP (153 Nevins & 108-114 Third Ave)"},
		{board: "brooklyn-3", date: "2027-01-04", body: "board", start: "19:00", end: "21:30", location: "Restoration Plaza", address: "1368 Fulton Street, Brooklyn, NY 11216"},
		{board: "brooklyn-3", date: "2027-01-13", body: "housing", start: "18:30", end: "20:00", status: meeting.Tentative, problem: "on hold"},
		{board: "brooklyn-8", date: "2026-11-19", body: "health", start: "18:00", end: "19:00", location: "Brooklyn CB8 Office", address: "1291 St. Marks Avenue, Brooklyn, NY 11213", status: meeting.Cancelled},
		{board: "brooklyn-8", date: "2027-01-20", body: "veterans", start: "18:30", end: "19:30", location: "Online"},
		{board: "manhattan-7", date: "2026-11-09", body: "safety", start: "18:30", end: "19:30", location: "Manhattan CB7 Office", address: "250 West 87th Street, New York, NY 10024", note: "joint"},
		{board: "manhattan-7", date: "2027-01-05", body: "board", start: "18:30", end: "22:00", location: "Church of St. Paul & St. Andrew", address: "263 West 86th Street, New York, NY 10024"},
		{board: "manhattan-7", date: "2026-11-05", body: "business", start: "18:30", end: "21:30", location: "Manhattan CB7 Office", address: "250 West 87th Street, New York, NY 10024", note: "“Business & Consumer Issues Committee NEW DATE”"},
		{board: "manhattan-9", date: "2026-11-19", body: "board", start: "18:30", end: "21:00", location: "The Forum at Columbia University", address: "601 West 125th Street, New York, NY 10027"},
		{board: "manhattan-9", date: "2026-11-05", body: "economic", start: "18:30", end: "20:30", location: "Manhattan CB9 Office", address: "3295 Broadway, New York, NY 10027"},
		{board: "queens-13", date: "2026-11-09", body: "land", start: "19:00", end: "21:00", status: meeting.Cancelled},
		{board: "queens-13", date: "2026-12-14", body: "board", start: "19:00", end: "21:00", location: "Next City Church", address: "240-15 Hillside Avenue, Bellerose, NY 11426"},
		{board: "queens-13", date: "2026-12-07", body: "land", start: "19:00", end: "21:00", location: "Online", note: "no room"},
		{board: "queens-6", date: "2027-01-04", body: "health", start: "19:00", end: "21:00", location: "Online", note: "no room"},
		{board: "queens-6", date: "2026-12-17", body: "board", start: "19:00", end: "22:00", location: "Helen Marshall Cultural Center", address: "120-55 Queens Boulevard, Kew Gardens, NY 11415"},
		{board: "queens-6", date: "2027-01-13", body: "board", start: "19:00", end: "22:00"},
		{board: "queens-2", file: "queens-2-board", date: "2027-01-07", body: "board", start: "18:30", end: "22:00", location: "Sunnyside Community Services", address: "43-31 39th Street, Sunnyside, NY 11104"},
		{board: "queens-2", file: "queens-2-land", date: "2027-01-20", body: "land", start: "18:00", end: "20:00", location: "Online", note: "no room"},
	} {
		t.Run(c.board+" "+c.date, func(t *testing.T) {
			if c.file == "" {
				c.file = c.board
			}
			got, err := GoogleCalendar(context.Background(), boardFile(t, c.board), load(t, c.file+"-google.json"))
			if err != nil {
				t.Fatal(err)
			}
			var on []meeting.Observation
			for _, o := range got {
				if string(o.Date) == c.date {
					on = append(on, o)
				}
			}
			if len(on) != 1 {
				t.Fatalf("%d meetings that day: %+v", len(on), on)
			}
			o := on[0]
			if c.status == "" {
				c.status = meeting.Confirmed
			}
			if o.Body != c.body || o.Start != c.start || o.End != c.end || o.Location != c.location || o.Address != c.address || o.Status != c.status {
				t.Errorf("got %+v", o)
			}
			if o.Title != c.title {
				t.Errorf("title %q, want %q", o.Title, c.title)
			}
			if (c.note == "") != (o.Note == "") || !strings.Contains(o.Note, c.note) {
				t.Errorf("note %q, want %q", o.Note, c.note)
			}
			if (c.problem == "") != (o.Problem == "") || !strings.Contains(o.Problem, c.problem) {
				t.Errorf("problem %q, want %q", o.Problem, c.problem)
			}
		})
	}
}

func TestGoogleCalendarLeavesOutWhatIsNotTheBoards(t *testing.T) {
	for _, id := range []string{"brooklyn-3", "brooklyn-8", "manhattan-9"} {
		got, err := GoogleCalendar(context.Background(), boardFile(t, id), load(t, id+"-google.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range got {
			title := strings.ToLower(o.Title + o.Note)
			for _, no := range []string{"precinct", "association", "closed", "day", "community meeting"} {
				if strings.Contains(title, no) {
					t.Errorf("%s: got %+v", id, o)
				}
			}
			if o.Start == "" {
				t.Errorf("%s: no time: %+v", id, o)
			}
		}
	}
}

func TestGoogleCalendarReadsWholeMonthsToTheSixthAhead(t *testing.T) {
	event := func(at string) string {
		return `{"status":"confirmed","summary":"General Board Meeting","start":{"dateTime":"` + at + `"},"end":{"dateTime":"` + at + `"}}`
	}
	d := Document{Fetched: fetched, Body: []byte(`{"items":[` + strings.Join([]string{
		event("2026-10-31T23:00:00-04:00"), event("2026-11-01T19:00:00-04:00"), event("2027-01-05T00:30:00Z"),
		event("2027-06-30T21:00:00-04:00"), event("2027-07-01T19:00:00-04:00")}, ",") + `]}`)}
	got, err := GoogleCalendar(context.Background(), boardFile(t, "brooklyn-5"), d)
	if err != nil || len(got) != 3 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if o := got[1]; o.Date != "2027-01-04" || o.Start != "19:30" || o.End != "" {
		t.Errorf("got %+v", o)
	}
	if got[2].Date != "2027-06-30" {
		t.Errorf("got %+v", got[2])
	}
}

func TestGoogleCalendarDoesNotTakeAPlaceNotChosenYetForAMeetingOnline(t *testing.T) {
	d := Document{Fetched: fetched, Body: []byte(`{"items":[{"summary":"Full Board Meeting","location":"Location to be determined",
		"description":"<b>Location: </b>To be announced<br>Meeting Link: https://www.zoomgov.com/j/1","start":{"dateTime":"2027-02-02T18:30:00-05:00"},"end":{"dateTime":"2027-02-02T22:00:00-05:00"}}]}`)}
	got, err := GoogleCalendar(context.Background(), boardFile(t, "manhattan-7"), d)
	if err != nil || len(got) != 1 || got[0].Location != "" || got[0].Note != "" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestGoogleCalendarMayBeEmptyButMustBeACalendar(t *testing.T) {
	b := boardFile(t, "queens-2")
	if got, err := GoogleCalendar(context.Background(), b, Document{Fetched: fetched, Body: []byte(`{"summary":"CB2 - Tech","items":[]}`)}); err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := GoogleCalendar(context.Background(), b, Document{Fetched: fetched, Body: []byte(`{"error":{"code":404}}`)}); err == nil {
		t.Error("an error was read as a calendar")
	}
}
