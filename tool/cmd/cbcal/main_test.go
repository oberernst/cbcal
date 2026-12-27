package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"cbcal/internal/meeting"
	"cbcal/internal/parse"
	"cbcal/internal/sync"
)

func TestTheCommitSaysWhatChanged(t *testing.T) {
	old := sync.State{Checked: "2026-12-26", Meetings: []meeting.Meeting{
		{ID: "a", Title: "Parks Committee", Date: "2027-01-13", Status: meeting.Tentative},
		{ID: "b", Title: "General Board Meeting", Date: "2027-01-26", Status: meeting.Confirmed},
	}}
	now := sync.State{Checked: "2026-12-27", Meetings: []meeting.Meeting{
		{ID: "a", Title: "Parks Committee", Date: "2027-01-14", Status: meeting.Cancelled, Sequence: 1},
		{ID: "b", Title: "General Board Meeting", Date: "2027-01-26", Status: meeting.Confirmed},
		{ID: "c", Title: "Executive Committee", Date: "2027-01-07", Status: meeting.Confirmed},
	}}
	got := message("bronx-4", old, now)
	for _, want := range []string{"Update bronx-4: 2 meetings", "Parks Committee: 2027-01-13 tentative -> 2027-01-14 cancelled", "Executive Committee: 2027-01-07 confirmed"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}
	if got := message("bronx-4", old, sync.State{Checked: "2026-12-27", Meetings: old.Meetings}); got != "Check bronx-4 on 2026-12-27" {
		t.Errorf("a day with no change is called %q", got)
	}
}

func TestAWarningIsOneLine(t *testing.T) {
	if got := warning("a:\n  1. b\n\n  2. c"); got != "::warning::a: 1. b 2. c" {
		t.Errorf("got %q", got)
	}
}

func TestABrokenBoardAlertsOnceADay(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/x.json"
	config := `{"id":"x","name":"X","timezone":"America/New_York","google_calendar":"abc","publish":["google"],"project_months":1,
"bodies":[{"id":"g","name":"General","match":["general"],"rule":"4 tuesday"}],"sources":[{"id":"pattern","parser":"pattern"}]}`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOOGLE_ACCESS_TOKEN", "")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "")
	engine := sync.Engine{Parsers: map[string]parse.Func{"pattern": parse.Pattern}, Log: t.Logf}
	at := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	for i, c := range []struct {
		later time.Duration
		alert bool
	}{{0, true}, {time.Hour, false}, {24 * time.Hour, true}} {
		o := one(context.Background(), engine, path, dir+"/data", at.Add(c.later))
		if o.err != nil {
			t.Fatal(o.err)
		}
		if o.failed != c.alert || !o.state.Unpublished {
			t.Errorf("run %d: failed %t, want %t; unpublished %t", i, o.failed, c.alert, o.state.Unpublished)
		}
	}
}

func TestANewDesignIsPublishedThoughNoMeetingChanged(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{"index.html": []byte("one")}
	for i, c := range []struct {
		body string
		want bool
	}{{"one", true}, {"one", false}, {"two", true}} {
		files["index.html"] = []byte(c.body)
		got, err := redrawn(dir, files)
		if err != nil || got != c.want {
			t.Errorf("run %d: %t %v, want %t", i, got, err, c.want)
		}
	}
}
