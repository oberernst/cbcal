package parse

import (
	"context"
	"testing"
	"time"

	"cbcal/internal/meeting"
)

func TestPatternProjectsTheUsualDaysAhead(t *testing.T) {
	got, err := Pattern(context.Background(), bronx4(t), Document{Fetched: fetched})
	if err != nil {
		t.Fatal(err)
	}
	january := map[string]meeting.Date{}
	for _, o := range got {
		if o.Status != meeting.Tentative {
			t.Errorf("%s on %s is %s", o.Body, o.Date, o.Status)
		}
		if o.Date < "2026-12-26" {
			t.Errorf("%s projected in the past, %s", o.Body, o.Date)
		}
		if o.Month == "2027-01" {
			january[o.Body] = o.Date
		}
	}
	want := map[string]meeting.Date{
		"housing": "2027-01-04", "municipal": "2027-01-06", "health": "2027-01-11", "parks": "2027-01-13",
		"economic": "2027-01-19", "youth": "2027-01-21", "general": "2027-01-26",
	}
	if len(january) != len(want) {
		t.Errorf("got %v", january)
	}
	for body, date := range want {
		if january[body] != date {
			t.Errorf("%s: got %s, want %s", body, january[body], date)
		}
	}
}

func TestPatternSkipsRecessAndMarksHolidays(t *testing.T) {
	d := Document{Fetched: time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)}
	got, _ := Pattern(context.Background(), bronx4(t), d)
	holiday := false
	for _, o := range got {
		if o.Month == "2026-08" {
			t.Errorf("projected %s in the recess", o.Date)
		}
		if o.Date == "2026-10-12" {
			holiday = o.Problem != ""
		}
	}
	if !holiday {
		t.Error("a meeting projected on Columbus Day carries no warning")
	}
}
