package reconcile

import (
	"strings"
	"testing"
	"time"

	"cbcal/internal/meeting"
)

var now = time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)

func board(t *testing.T) meeting.Board {
	t.Helper()
	b, err := meeting.LoadBoard("../../../boards/bronx-4.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func seen(source, body, date string, status meeting.Status) meeting.Observation {
	d := meeting.Date(date)
	return meeting.Observation{Source: source, URL: "https://x/" + source, Body: body, Date: d, Month: d.Month(), Status: status}
}

func one(t *testing.T, ms []meeting.Meeting, body string) meeting.Meeting {
	t.Helper()
	var found []meeting.Meeting
	for _, m := range ms {
		if m.Body == body {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d meetings of %s, want 1: %+v", len(found), body, found)
	}
	return found[0]
}

func TestAnUndatedCancellationCancelsTheDatedMeeting(t *testing.T) {
	pdf := seen("pdf", "parks", "2026-11-11", meeting.Confirmed)
	pdf.Start, pdf.End, pdf.Location = "19:00", "20:30", "BronxCare"
	page := meeting.Observation{Source: "page", Body: "parks", Month: "2026-11", Status: meeting.Cancelled}
	m := one(t, Merge(board(t), nil, []meeting.Observation{page, pdf}, now), "parks")
	if m.Status != meeting.Cancelled || m.Date != "2026-11-11" || m.Start != "19:00" || m.Location != "BronxCare" {
		t.Errorf("got %+v", m)
	}
}

func TestACancellationNoSourceDatesFallsOnTheUsualDay(t *testing.T) {
	page := meeting.Observation{Source: "page", Body: "parks", Month: "2026-11", Status: meeting.Cancelled}
	m := one(t, Merge(board(t), nil, []meeting.Observation{page}, now), "parks")
	if m.Status != meeting.Cancelled || m.Date != "2026-11-11" || m.Start != "19:00" || len(m.Problems) != 0 {
		t.Errorf("got %+v", m)
	}
}

func TestSourcesThatDisagreeOnTheDayAreFlagged(t *testing.T) {
	ms := Merge(board(t), nil, []meeting.Observation{
		seen("page", "health", "2026-11-09", meeting.Confirmed),
		seen("pdf", "health", "2026-11-16", meeting.Confirmed),
	}, now)
	m := one(t, ms, "health")
	if m.Date != "2026-11-09" || !strings.Contains(m.Problems[0], "2026-11-16") {
		t.Errorf("got %+v", m)
	}
}

func TestAProjectionGivesWayToThePostedMonthAndKeepsItsID(t *testing.T) {
	b := board(t)
	projected := []meeting.Observation{
		seen("pattern", "health", "2026-12-14", meeting.Tentative),
		seen("pattern", "parks", "2026-12-09", meeting.Tentative),
	}
	before := Merge(b, nil, projected, now)
	posted := append(projected, seen("page", "health", "2026-12-21", meeting.Confirmed))
	after := Merge(b, before, posted, now.AddDate(0, 0, 1))
	was, is := one(t, before, "health"), one(t, after, "health")
	if is.ID != was.ID || is.Date != "2026-12-21" || is.Status != meeting.Confirmed || is.Sequence != was.Sequence+1 {
		t.Errorf("was %+v, is %+v", was, is)
	}
	for _, m := range after {
		if m.Body == "parks" {
			t.Errorf("a projection outlived the posted month: %+v", m)
		}
	}
}

func TestAMeetingThatVanishesIsDoubtedNotCancelled(t *testing.T) {
	b := board(t)
	both := []meeting.Observation{seen("page", "youth", "2026-11-19", meeting.Confirmed), seen("page", "general", "2026-11-24", meeting.Confirmed)}
	before := Merge(b, nil, both, now)
	m := one(t, Merge(b, before, both[1:], now), "youth")
	if m.Status != meeting.Tentative || !strings.Contains(m.Problems[0], "No longer listed") {
		t.Errorf("got %+v", m)
	}
}

func TestAMonthNoSourceCoversAnyMoreIsKept(t *testing.T) {
	b := board(t)
	before := Merge(b, nil, []meeting.Observation{seen("page", "youth", "2026-10-15", meeting.Confirmed)}, now)
	m := one(t, Merge(b, before, []meeting.Observation{seen("page", "general", "2026-11-24", meeting.Confirmed)}, now), "youth")
	if m.Status != meeting.Confirmed {
		t.Errorf("got %+v", m)
	}
}

func TestNothingNewChangesNothing(t *testing.T) {
	b := board(t)
	obs := []meeting.Observation{seen("page", "youth", "2026-11-19", meeting.Confirmed)}
	before := Merge(b, nil, obs, now)
	after := Merge(b, before, obs, now.AddDate(0, 0, 3))
	if len(after) != 1 || after[0].Sequence != 0 || !after[0].Updated.Equal(before[0].Updated) {
		t.Errorf("before %+v, after %+v", before, after)
	}
}

func TestTwoMeetingsOfABodyInAMonthStayTwo(t *testing.T) {
	ms := Merge(board(t), nil, []meeting.Observation{
		seen("pdf", "general", "2026-11-10", meeting.Confirmed), seen("pdf", "general", "2026-11-24", meeting.Confirmed),
		seen("page", "general", "2026-11-24", meeting.Confirmed),
	}, now)
	if len(ms) != 2 || ms[0].ID == ms[1].ID || len(ms[1].Sources) != 2 {
		t.Errorf("got %+v", ms)
	}
}

func TestAPostedMeetingWithNoTimeTakesTheUsualOne(t *testing.T) {
	m := one(t, Merge(board(t), nil, []meeting.Observation{seen("page", "youth", "2026-11-19", meeting.Confirmed)}, now), "youth")
	if m.Start != "18:30" || m.End != "20:00" || len(m.Problems) != 1 {
		t.Errorf("got %+v", m)
	}
	if m.Problems[0] != "The board has not posted a time or place, so these are the usual ones" {
		t.Errorf("got %q", m.Problems)
	}
}

func TestAMeetingHasTheAddressOfItsPlace(t *testing.T) {
	const care = "1650 Grand Concourse, Bronx, NY 10457"
	printed := seen("pdf", "housing", "2026-11-02", meeting.Confirmed)
	printed.Start, printed.Location = "18:30", "BronxCare- 1650 Grand Concourse Murray Cohen Auditorium"
	silent := seen("pdf", "municipal", "2026-11-04", meeting.Confirmed)
	silent.Start = "19:00"
	elsewhere := seen("pdf", "youth", "2026-11-19", meeting.Confirmed)
	elsewhere.Start, elsewhere.Location = "18:30", "On Zoom"
	usual := seen("pattern", "general", "2027-01-26", meeting.Tentative)
	usual.Start = "18:00"
	ms := Merge(board(t), nil, []meeting.Observation{printed, silent, elsewhere, usual}, now)
	if m := one(t, ms, "housing"); m.Location != "BronxCare, Murray Cohen Auditorium" || m.Address != care || len(m.Problems) != 0 {
		t.Errorf("a printed place: %+v", m)
	}
	if m := one(t, ms, "municipal"); m.Address != care || len(m.Problems) != 1 || !strings.Contains(m.Problems[0], "place") {
		t.Errorf("no place printed: %+v", m)
	}
	if m := one(t, ms, "youth"); m.Location != "On Zoom" || m.Address != "" {
		t.Errorf("a place not known: %+v", m)
	}
	if m := one(t, ms, "general"); m.Address != "1040 Grand Concourse, Bronx, NY 10456" || len(m.Problems) != 0 {
		t.Errorf("a projection: %+v", m)
	}
}

func TestAPostedAddressIsKept(t *testing.T) {
	o := seen("events", "parks", "2026-11-11", meeting.Confirmed)
	o.Location, o.Address = "A School", "99 Example Street, Bronx, NY 10456"
	m := one(t, Merge(board(t), nil, []meeting.Observation{o}, now), "parks")
	if m.Location != "A School" || m.Address != "99 Example Street, Bronx, NY 10456" {
		t.Errorf("got %+v", m)
	}
}

func TestMeetingsOfNoKnownBodyKeepTheirOwnTitles(t *testing.T) {
	b := board(t)
	b.Bodies = append(b.Bodies, meeting.Body{ID: "other", Match: []string{""}})
	hearing, forum := seen("events", "other", "2026-11-19", meeting.Confirmed), seen("events", "other", "2026-11-19", meeting.Confirmed)
	hearing.Title, forum.Title = "Public Hearing on a Rezoning", "Budget Forum"
	first := Merge(b, nil, []meeting.Observation{hearing, forum}, now)
	if len(first) != 2 || first[0].ID == first[1].ID {
		t.Fatalf("got %+v", first)
	}
	titles := map[string]string{}
	for _, m := range first {
		titles[m.ID] = m.Title
	}
	for _, m := range Merge(b, first, []meeting.Observation{forum, hearing}, now) {
		if titles[m.ID] != m.Title || m.Sequence != 0 {
			t.Errorf("%s was %q: %+v", m.ID, titles[m.ID], m)
		}
	}
}
