package parse

import (
	"context"
	"testing"

	"cbcal/internal/meeting"
)

func TestTribeReadsAWordPressCalendar(t *testing.T) {
	b := meeting.Board{Timezone: "America/New_York", Bodies: []meeting.Body{
		{ID: "general", Name: "General Board", Match: []string{"general board", "full board"}},
		{ID: "health", Name: "Health", Match: []string{"health"}},
		{ID: "aging", Name: "Aging", Match: []string{"aging"}},
	}}
	got, err := Tribe(context.Background(), b, load(t, "bronx-6-tribe.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The site cut this list in December.
	var general []meeting.Observation
	for _, o := range got {
		if o.Body == "general" {
			general = append(general, o)
		}
	}
	if len(general) != 1 || general[0].Date != "2026-11-18" || general[0].Start != "18:30" || general[0].End != "20:00" || general[0].Location == "" || general[0].URL == "" {
		t.Errorf("got %+v", general)
	}

	// This site calls its clock UTC, though the times are New York's, and
	// lists one meeting five times.
	got, err = Tribe(context.Background(), b, load(t, "bronx-8-tribe.json"))
	if err != nil {
		t.Fatal(err)
	}
	aging := 0
	for _, o := range got {
		if o.Body == "aging" {
			aging++
			if o.Start != "16:00" {
				t.Errorf("aging starts at %s", o.Start)
			}
		}
	}
	if aging != 1 {
		t.Errorf("aging is listed %d times", aging)
	}
}

func TestTribeSeesACancellationInATitle(t *testing.T) {
	d := Document{Fetched: fetched, Body: []byte(`{"events":[{"title":"CANCELED &#8211; Housing Committee","start_date":"2027-01-04 18:30:00","end_date":"2027-01-04 20:00:00","venue":[]}]}`)}
	got, err := Tribe(context.Background(), bronx4(t), d)
	if err != nil || len(got) != 1 || got[0].Status != meeting.Cancelled {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := Tribe(context.Background(), bronx4(t), Document{Body: []byte(`{"code":"rest_forbidden"}`), Fetched: fetched}); err == nil {
		t.Error("a refusal was read as an empty calendar")
	}
}

func TestCalEventsReadsTheDataBehindAnNYCPage(t *testing.T) {
	b := meeting.Board{Timezone: "America/New_York", Bodies: []meeting.Body{
		{ID: "general", Name: "Board Meeting", Match: []string{"board meeting"}},
		{ID: "transport", Name: "Transportation", Match: []string{"transportation"}},
		{ID: "safety", Name: "Public Safety", Match: []string{"public safety"}},
	}}
	got, err := CalEvents(context.Background(), b, load(t, "queens-5-calendar_events.js"))
	if err != nil {
		t.Fatal(err)
	}
	january := map[string]meeting.Observation{}
	for _, o := range got {
		if o.Month == "2027-01" {
			january[o.Body] = o
		}
	}
	if o := january["general"]; o.Date != "2027-01-13" || o.Start != "19:30" {
		t.Errorf("board meeting: %+v", o)
	}
	if o, there := january["transport"]; there {
		t.Errorf("read an entry the board commented out: %+v", o)
	}
}
