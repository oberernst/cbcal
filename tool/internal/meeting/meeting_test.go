package meeting

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func bronx4(t *testing.T) Board {
	t.Helper()
	b, err := LoadBoard("../../../boards/bronx-4.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBodyIsFoundByItsWords(t *testing.T) {
	b := bronx4(t)
	for text, want := range map[string]string{
		"HOUSING & LAND USE COMMITTEE MEETING":      "housing",
		"Youth Services & Education Committee":      "youth",
		"General Board Meeting":                     "general",
		"10AM DISTRICT SERVICE CABINET MEETING":     "",
		"Notices/Announcements":                     "",
		"Health & Human Services Committee Meeting": "health",
	} {
		got, _ := b.Body(text)
		if got.ID != want {
			t.Errorf("Body(%q) = %q, want %q", text, got.ID, want)
		}
	}
}

func TestRuleGivesTheNthWeekdayOfAMonth(t *testing.T) {
	for _, c := range []struct {
		rule string
		y    int
		m    time.Month
		want string
	}{
		{"1 monday", 2027, time.January, "2027-01-04"},
		{"4 tuesday", 2027, time.January, "2027-01-26"},
		{"3 thursday", 2026, time.November, "2026-11-19"},
		{"last friday", 2027, time.January, "2027-01-29"},
	} {
		r, err := ParseRule(c.rule)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.In(c.y, c.m); string(got) != c.want {
			t.Errorf("%s in %d-%d = %s, want %s", c.rule, c.y, c.m, got, c.want)
		}
	}
	for _, bad := range []string{"", "6 monday", "1 someday", "first"} {
		if _, err := ParseRule(bad); err == nil {
			t.Errorf("ParseRule(%q) gave no error", bad)
		}
	}
}

func TestABoardWithAnUnknownFieldIsRefused(t *testing.T) {
	path := t.TempDir() + "/b.json"
	if err := os.WriteFile(path, []byte(`{"id":"x","name":"X","timezone":"America/New_York","sorces":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBoard(path); err == nil {
		t.Error("a misspelled field was accepted")
	}
}

func TestEveryBoardFileIsSound(t *testing.T) {
	paths, _ := filepath.Glob("../../../boards/*.json")
	if len(paths) < 2 {
		t.Fatal("no board files")
	}
	for _, path := range paths {
		b, err := LoadBoard(path)
		if err != nil {
			t.Error(err)
			continue
		}
		if b.ID+".json" != filepath.Base(path) {
			t.Errorf("%s holds %s", path, b.ID)
		}
		ids := map[string]bool{}
		for _, body := range b.Bodies {
			if ids[body.ID] || len(body.Match) == 0 {
				t.Errorf("%s: %s is there twice or matches nothing", b.ID, body.ID)
			}
			ids[body.ID] = true
		}
		for _, p := range b.Places {
			if p.At[0] < -74.26 || p.At[0] > -73.69 || p.At[1] < 40.49 || p.At[1] > 40.92 || !strings.Contains(p.Address, ", NY 1") {
				t.Errorf("%s: %s is at %v, %s", b.ID, p.ID, p.At, p.Address)
			}
		}
	}
}
