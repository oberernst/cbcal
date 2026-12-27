package parse

import (
	"context"
	"strings"
	"testing"

	"cbcal/internal/meeting"
)

func boardFile(t *testing.T, id string) meeting.Board {
	t.Helper()
	b, err := meeting.LoadBoard("../../../boards/" + id + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTribeReadsWhatEachBoardPosts(t *testing.T) {
	office1 := "1 Centre Street, Room 2202A North, New York, NY 10007"
	office7 := "4201 4th Avenue, Brooklyn, NY 11232"
	for _, c := range []struct {
		board, date, body    string
		start, end           string
		location, address    string
		status               meeting.Status
		title, note, problem string
	}{
		{board: "manhattan-1", date: "2027-01-06", body: "transportation", start: "18:00", end: "21:00", location: "Manhattan CB1 Office, Conference Room", address: office1},
		{board: "manhattan-1", date: "2026-10-08", body: "landmarks", start: "18:00", end: "21:00", location: "Manhattan CB1 Office, Conference Room", address: office1, status: meeting.Cancelled},
		{board: "manhattan-1", date: "2026-06-16", body: "other", start: "18:00", end: "21:00", location: "Manhattan CB1 Office, Conference Room", address: office1, title: "Joint Youth & Education/Waterfront, Parks & Cultural Committees"},
		{board: "brooklyn-7", date: "2026-02-25", body: "board", start: "18:30", end: "20:30", location: "Online"},
		{board: "brooklyn-7", date: "2026-11-16", body: "transportation", start: "18:30", end: "20:00", location: "Brooklyn CB7 Office, 43rd Street entrance", address: office7, note: "Joint CB7 Executive and Transportation Committee meeting"},
		{board: "brooklyn-7", date: "2026-12-14", body: "safety", start: "18:30", end: "20:00", location: "Brooklyn CB7 Office, 43rd Street entrance", address: office7, status: meeting.Cancelled, note: "Postponed"},
		{board: "manhattan-10", date: "2026-12-14", body: "health", start: "18:30", end: "20:30", location: "Manhattan CB10 Office", address: "215 West 125th Street, 4th Floor, New York, NY 10027", problem: "6:30 AM"},
		{board: "manhattan-10", date: "2027-01-07", body: "health", start: "18:30", end: "20:30", location: "Manhattan CB10 Office", address: "215 West 125th Street, 4th Floor, New York, NY 10027"},
		{board: "manhattan-10", date: "2027-01-25", body: "other", start: "13:00", end: "15:00", location: "Manhattan CB10 Office", address: "215 West 125th Street, 4th Floor, New York, NY 10027", title: "NYS Division of Human Rights – Housing Presentation"},
		{board: "manhattan-4", date: "2026-02-23", body: "executive", start: "18:30", end: "21:00", location: "Online", note: "VIRTUAL ONLY"},
		{board: "manhattan-4", date: "2026-03-16", body: "chelsea", start: "18:30", end: "21:00"},
		{board: "manhattan-4", date: "2027-01-06", body: "board", start: "18:30", end: "21:00", location: "Pier 57", address: "25 11th Avenue, New York, NY 10011"},
		{board: "brooklyn-14", date: "2026-10-07", body: "other", start: "18:30", end: "20:30", location: "Brooklyn CB14 District Office", address: "810 East 16th Street, Brooklyn, NY 11230", title: "Public Hearing on the East 14th and Locust Avenue ULURP Application"},
		{board: "brooklyn-14", date: "2027-01-11", body: "board", start: "18:45", end: "20:30", location: "East Midwood Jewish Center", address: "1625 Ocean Avenue, Brooklyn, NY 11230", note: "Public Hearing on the Citywide Statement of Needs"},
		{board: "manhattan-2", date: "2026-06-09", body: "cannabis", start: "18:30", end: "21:30", location: "Manhattan CB2 Conference Room", address: "3 Washington Square Village, Suite 1A, New York, NY 10012", status: meeting.Cancelled, note: "IN PERSON ONLY"},
		{board: "manhattan-2", date: "2027-01-05", body: "sla", start: "18:30", end: "23:30", location: "Northwell Greenwich Village Hospital, 6th Floor Conference Room", address: "200 West 13th Street, New York, NY 10011", note: "IN PERSON ONLY"},
		{board: "brooklyn-17", date: "2027-01-05", body: "parks", start: "19:30", end: "21:00", location: "Online", note: "no room"},
		{board: "brooklyn-17", date: "2027-01-20", body: "general", start: "19:00", end: "21:30", location: "SUNY Downstate Medical Center Auditorium", address: "395 Lenox Road, Brooklyn, NY 11203"},
		{board: "brooklyn-10", date: "2026-10-28", body: "transportation", start: "19:00", end: "22:00", location: "Brooklyn CB10 District Office, limited room, or by Zoom", address: "8119 5th Avenue, Brooklyn, NY 11209"},
		{board: "brooklyn-11", date: "2026-12-10", body: "general", start: "19:00", location: "Bensonhurst Center for Rehabilitation and Healthcare", address: "1740 84th Street, Brooklyn, NY 11214", note: "General Meeting and Public Hearing"},
		{board: "brooklyn-11", date: "2027-01-05", body: "planning", start: "19:00", location: "Homecrest Bensonhurst Community Center, 70th Street entrance", address: "6915 15th Avenue, Brooklyn, NY 11228"},
		{board: "queens-3", date: "2026-12-17", body: "board", start: "19:00", end: "21:30", location: "Langston Hughes Library", address: "100-01 Northern Boulevard, Queens, NY 11368"},
		{board: "queens-3", date: "2027-01-21", body: "board", start: "19:00", end: "21:30"},
		{board: "brooklyn-10", date: "2027-02-16", body: "board", start: "19:00", end: "21:30", location: "Bay Ridge Center", address: "15 Bay Ridge Avenue, Brooklyn, NY 11220"},
	} {
		t.Run(c.board+" "+c.date, func(t *testing.T) {
			got, err := Tribe(context.Background(), boardFile(t, c.board), load(t, c.board+"-tribe.json"))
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

func TestTribeLeavesOutADayTheOfficeIsClosed(t *testing.T) {
	got, err := Tribe(context.Background(), boardFile(t, "manhattan-1"), load(t, "manhattan-1-tribe.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range got {
		if o.Date == "2027-01-18" {
			t.Errorf("got %+v", o)
		}
	}
}

func TestTribeKeepsAnAddressTheBoardFileDoesNotKnow(t *testing.T) {
	d := Document{Fetched: fetched, Body: []byte(`{"events":[
		{"title":"Full Board","start_date":"2027-01-04 18:30:00","end_date":"2027-01-04 18:30:00","venue":{"venue":"A School","address":"99 Example Street","city":"New York","zip":"10001"}},
		{"title":"Executive Committee","start_date":"2027-01-05 18:30:00","end_date":"2027-01-05 20:30:00","venue":{"venue":"To Be Determined","address":"TBD","city":"New York","zip":"10012"}},
		{"title":"Budget Forum (Cancelled)","start_date":"2027-01-06 18:30:00","end_date":"2027-01-06 20:30:00","venue":[]}]}`)}
	got, err := Tribe(context.Background(), boardFile(t, "manhattan-4"), d)
	if err != nil || len(got) != 3 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if o := got[0]; o.Location != "A School" || o.Address != "99 Example Street, New York, NY 10001" || o.End != "" {
		t.Errorf("got %+v", o)
	}
	if o := got[2]; o.Title != "Budget Forum" || o.Status != meeting.Cancelled {
		t.Errorf("got %+v", o)
	}
	if o := got[1]; o.Location != "" || o.Address != "" {
		t.Errorf("a place not chosen yet was read as %q, %q", o.Location, o.Address)
	}
}

func TestTribeReadsOnlyWholeMonthsOfACutList(t *testing.T) {
	event := func(day string) string {
		return `{"title":"Full Board","start_date":"` + day + ` 18:30:00","end_date":"` + day + ` 20:30:00","venue":[]}`
	}
	d := Document{Fetched: fetched, Body: []byte(`{"total_pages":2,"events":[` + event("2027-01-06") + "," + event("2027-02-03") + "," + event("2027-03-03") + `]}`)}
	got, err := Tribe(context.Background(), boardFile(t, "manhattan-4"), d)
	if err != nil || len(got) != 2 || got[1].Date != "2027-02-03" {
		t.Errorf("got %+v, %v", got, err)
	}
	d.Body = []byte(`{"total_pages":2,"events":[` + event("2027-01-06") + "," + event("2027-01-07") + `]}`)
	if got, err := Tribe(context.Background(), boardFile(t, "manhattan-4"), d); err == nil {
		t.Errorf("a list that does not reach the end of its first month was read as %+v", got)
	}
}
