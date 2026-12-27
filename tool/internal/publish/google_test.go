package publish

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"cbcal/internal/meeting"
)

type calendar struct {
	events  map[string]map[string]any
	deleted []string
	writes  []string
}

func (c *calendar) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	var in map[string]any
	json.NewDecoder(r.Body).Decode(&in)
	if r.Method != http.MethodGet {
		c.writes = append(c.writes, r.Method)
	}
	switch r.Method {
	case http.MethodGet:
		items := []any{}
		for _, e := range c.events {
			items = append(items, e)
		}
		json.NewEncoder(w).Encode(map[string]any{"items": items})
	case http.MethodPost:
		id = in["id"].(string)
		if slices.Contains(c.deleted, id) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		c.events[id] = in
	case http.MethodPut:
		in["id"] = id
		c.events[id] = in
	case http.MethodDelete:
		delete(c.events, id)
		c.deleted = append(c.deleted, id)
	}
}

func TestGoogleHoldsWhatTheBoardHolds(t *testing.T) {
	cal := &calendar{events: map[string]map[string]any{}}
	srv := httptest.NewServer(cal)
	defer srv.Close()
	b := board(t)
	b.GoogleCalendar = "abc@group.calendar.google.com"
	g := Google{Base: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	put := func(ms []meeting.Meeting) {
		t.Helper()
		cal.writes = nil
		if err := g.Publish(context.Background(), b, ms); err != nil {
			t.Fatal(err)
		}
	}

	ms := meetings()
	put(ms)
	if len(cal.events) != 3 {
		t.Fatalf("got %d events", len(cal.events))
	}
	for id, e := range cal.events {
		if !regexp.MustCompile(`^[a-v0-9]{5,1000}$`).MatchString(id) {
			t.Errorf("Google refuses the ID %q", id)
		}
		if e["status"] == "cancelled" {
			t.Error("a status of cancelled deletes the event")
		}
	}
	put(ms)
	if len(cal.writes) != 0 {
		t.Errorf("nothing changed, yet wrote %v", cal.writes)
	}
	ms[0].Start = "19:00"
	put(ms)
	if !slices.Equal(cal.writes, []string{"PUT"}) {
		t.Errorf("one change wrote %v", cal.writes)
	}
	put(ms[:2])
	if !slices.Equal(cal.writes, []string{"DELETE"}) || len(cal.events) != 2 {
		t.Errorf("a dropped projection wrote %v", cal.writes)
	}
	put(ms)
	if len(cal.events) != 3 {
		t.Error("an event once deleted did not come back")
	}
}
