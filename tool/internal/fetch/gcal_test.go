package fetch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGetReadsEveryPageOfAGoogleCalendar(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		asked = append(asked, r.URL.EscapedPath())
		q := r.URL.Query()
		if r.Header.Get("X-Goog-Api-Key") != "secret" || strings.Contains(r.URL.String(), "secret") {
			t.Errorf("the key was not sent in its header alone: %s", r.URL)
		}
		if q.Get("singleEvents") != "true" || q.Get("timeMin") != "2026-10-31T00:00:00Z" || q.Get("timeMax") != "2027-07-02T00:00:00Z" {
			t.Errorf("asked for %v", q)
		}
		if q.Get("pageToken") == "" {
			w.Write([]byte(`{"summary":"A board","nextPageToken":"two","items":[{"id":"a"}]}`))
			return
		}
		w.Write([]byte(`{"summary":"A board","items":[{"id":"b"}]}`))
	}))
	defer srv.Close()
	c := New()
	c.calendars, c.GoogleKey = srv.URL+"/calendars/", "secret"
	c.now = func() time.Time { return time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC) }
	body, err := c.Get(context.Background(), srv.URL+"/calendars/a%40example.com/events")
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Items []struct{ ID string } }
	if err := json.Unmarshal(body, &got); err != nil || len(got.Items) != 2 || got.Items[1].ID != "b" {
		t.Errorf("got %s, %v", body, err)
	}
	if len(asked) != 2 || asked[0] != "/calendars/a%40example.com/events" {
		t.Errorf("asked %v", asked)
	}
}

func TestGetSendsTheKeyNowhereElse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "" {
			t.Errorf("sent the key to %s", r.URL)
		}
		w.Write([]byte("User-agent: *\nAllow: /\n"))
	}))
	defer srv.Close()
	c := New()
	c.GoogleKey = "secret"
	if _, err := c.Get(context.Background(), srv.URL+"/page"); err != nil {
		t.Fatal(err)
	}
}

func TestGetAsksGoogleNothingWithoutAKey(t *testing.T) {
	if _, err := New().Get(context.Background(), "https://www.googleapis.com/calendar/v3/calendars/a%40example.com/events"); err == nil || !strings.Contains(err.Error(), "GOOGLE_API_KEY") {
		t.Errorf("got %v", err)
	}
}
