package sync

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cbcal/internal/meeting"
	"cbcal/internal/parse"
)

const (
	page = "https://www.nyc.gov/site/bronxcb4/calendar/calendar.page"
	nov  = "https://www.nyc.gov/assets/bronxcb4/downloads/pdf/2026/November-2026-Calendar.pdf"
	oct  = "https://www.nyc.gov/assets/bronxcb4/downloads/pdf/calendar/2026/October-2026-calendar.pdf"
)

type web map[string]string

func (w web) Get(_ context.Context, address string) ([]byte, error) {
	if body, ok := w[address]; ok {
		return []byte(body), nil
	}
	return nil, errors.New("403 Forbidden")
}

func setup(t *testing.T) (meeting.Board, web, *atomic.Int32, Engine) {
	t.Helper()
	b, err := meeting.LoadBoard("../../../boards/bronx-4.json")
	if err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile("../parse/testdata/bronx-4-calendar.html")
	if err != nil {
		t.Fatal(err)
	}
	w := web{page: string(html), nov: "%PDF-nov", oct: "%PDF-oct"}
	reads := new(atomic.Int32)
	read := func(_ context.Context, _ meeting.Board, d parse.Document) ([]meeting.Observation, error) {
		reads.Add(1)
		if string(d.Body) != "%PDF-nov" {
			return []meeting.Observation{{URL: d.URL, Body: "health", Date: "2026-10-19", Month: "2026-10", Start: "18:30", Status: meeting.Confirmed}}, nil
		}
		return []meeting.Observation{{URL: d.URL, Body: "parks", Date: "2026-11-11", Month: "2026-11", Start: "19:00", Status: meeting.Confirmed}}, nil
	}
	return b, w, reads, Engine{Web: w, Parsers: map[string]parse.Func{"html-datelist": parse.DateList, "pattern": parse.Pattern, "claude-document": read}, Log: t.Logf}
}

var at = time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)

func find(s State, id string) (meeting.Meeting, bool) {
	for _, m := range s.Meetings {
		if m.ID == id {
			return m, true
		}
	}
	return meeting.Meeting{}, false
}

func TestABoardIsReadFromAllItsSources(t *testing.T) {
	b, _, reads, e := setup(t)
	s := e.Run(context.Background(), b, State{}, at)
	parks, _ := find(s, "bronx-4-parks-2026-11-1")
	if parks.Status != meeting.Cancelled || parks.Date != "2026-11-11" || parks.Start != "19:00" {
		t.Errorf("parks: %+v", parks)
	}
	if m, ok := find(s, "bronx-4-general-2027-01-1"); !ok || !m.Projected || m.Date != "2027-01-26" {
		t.Errorf("general in January: %+v", m)
	}
	if m, ok := find(s, "bronx-4-health-2026-10-1"); !ok || m.Date != "2026-10-19" {
		t.Errorf("health in October: %+v", m)
	}
	if reads.Load() != 2 || len(s.Failing) != 0 || s.Checked != "2026-12-26" {
		t.Errorf("%d reads, failing %v, checked %s", reads.Load(), s.Failing, s.Checked)
	}
}

func TestAnUnchangedBoardIsNotReadAgainAndGivesTheSameState(t *testing.T) {
	b, _, reads, e := setup(t)
	first := e.Run(context.Background(), b, State{}, at)
	saved, _ := json.Marshal(first)
	var held State
	if err := json.Unmarshal(saved, &held); err != nil {
		t.Fatal(err)
	}
	reads.Store(0)
	again, _ := json.Marshal(e.Run(context.Background(), b, held, at.Add(4*time.Hour)))
	if reads.Load() != 0 || string(saved) != string(again) {
		t.Errorf("%d reads\nfirst %s\nagain %s", reads.Load(), saved, again)
	}
}

func TestADocumentReplacedAtItsAddressIsReadAgain(t *testing.T) {
	b, w, reads, e := setup(t)
	held := e.Run(context.Background(), b, State{}, at)
	reads.Store(0)
	w[oct] = "%PDF-oct-revised"
	e.Run(context.Background(), b, held, at)
	if reads.Load() != 1 {
		t.Errorf("%d reads, want 1", reads.Load())
	}
}

func TestABlockedBoardKeepsItsMeetings(t *testing.T) {
	b, w, _, e := setup(t)
	held := e.Run(context.Background(), b, State{}, at)
	delete(w, page)
	s := e.Run(context.Background(), b, held, at.Add(48*time.Hour))
	if len(s.Meetings) != len(held.Meetings) || len(s.Failing) != 1 || !strings.Contains(s.Failing[0], "calendar.page") {
		t.Errorf("%d meetings, had %d; failing %v", len(s.Meetings), len(held.Meetings), s.Failing)
	}
	for i := range s.Meetings {
		if s.Meetings[i].Sequence != 0 {
			t.Errorf("changed %+v", s.Meetings[i])
		}
	}
}

func TestAFailedReadingKeepsTheLastOneAndIsTriedAgain(t *testing.T) {
	b, w, _, e := setup(t)
	held := e.Run(context.Background(), b, State{}, at)
	w[nov] = "%PDF-nov-revised"
	good := e.Parsers["claude-document"]
	e.Parsers["claude-document"] = func(context.Context, meeting.Board, parse.Document) ([]meeting.Observation, error) {
		return nil, errors.New("no key")
	}
	s := e.Run(context.Background(), b, held, at)
	if m, _ := find(s, "bronx-4-parks-2026-11-1"); m.Start != "19:00" || len(s.Failing) != 1 {
		t.Errorf("parks %+v, failing %v", m, s.Failing)
	}
	e.Parsers["claude-document"] = good
	if s = e.Run(context.Background(), b, s, at); len(s.Failing) != 0 {
		t.Errorf("still failing %v", s.Failing)
	}
}

func TestASiteDownForPartOfADayIsNotAFailure(t *testing.T) {
	b, w, _, e := setup(t)
	held := e.Run(context.Background(), b, State{}, at)
	delete(w, page)
	next := e.Run(context.Background(), b, held, at.Add(20*time.Hour))
	if len(next.Failing) != 0 || len(next.Meetings) != len(held.Meetings) {
		t.Errorf("failing %v with %d meetings, had %d", next.Failing, len(next.Meetings), len(held.Meetings))
	}
	if next = e.Run(context.Background(), b, next, at.Add(48*time.Hour)); len(next.Failing) != 1 || next.Failing[0] != page {
		t.Errorf("down for two days, failing %v", next.Failing)
	}
	if next = e.Run(context.Background(), b, State{}, at); len(next.Failing) != 1 {
		t.Errorf("never read, failing %v", next.Failing)
	}
}
