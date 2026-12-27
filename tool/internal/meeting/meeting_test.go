package meeting

import (
	"os"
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
