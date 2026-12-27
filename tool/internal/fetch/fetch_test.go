package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGetNamesItselfAndRetriesOnce(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		calls++
		if !strings.HasPrefix(r.UserAgent(), "cbcal/") {
			t.Errorf("asked as %q", r.UserAgent())
		}
		if calls == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	b, err := New().Get(context.Background(), srv.URL)
	if err != nil || string(b) != "ok" || calls != 2 {
		t.Errorf("got %q, %v after %d calls", b, err, calls)
	}
}

func TestGetTakesARefusalAsFinal(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		calls++
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	if _, err := New().Get(context.Background(), srv.URL); err == nil || calls != 1 {
		t.Errorf("err %v after %d calls", err, calls)
	}
}

func site(t *testing.T, robots string) (*httptest.Server, *[]time.Time) {
	t.Helper()
	var mu sync.Mutex
	asked := &[]time.Time{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			if robots == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Write([]byte(robots))
			return
		}
		mu.Lock()
		*asked = append(*asked, time.Now())
		mu.Unlock()
		w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	return srv, asked
}

func TestGetLeavesTheGapASiteAsksFor(t *testing.T) {
	srv, asked := site(t, "User-agent: *\nDisallow: /wp-admin/\nCrawl-delay: 0.2\n")
	c := New()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := c.Get(context.Background(), srv.URL+"/cb6"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(*asked) != 3 {
		t.Fatalf("asked %d times", len(*asked))
	}
	for i := 1; i < 3; i++ {
		if gap := (*asked)[i].Sub((*asked)[i-1]); gap < 150*time.Millisecond {
			t.Errorf("asked again after %s", gap)
		}
	}
}

func TestGetKeepsOutOfWhereASiteSays(t *testing.T) {
	srv, asked := site(t, "User-agent: Other\nDisallow: /\n\n# everyone else\nUser-agent: *\nDisallow: /calendar/ # busy\nAllow: /calendar/public\nDisallow: /*?s=\nDisallow: /*.pdf$\n")
	c := New()
	for path, allowed := range map[string]bool{
		"/calendar/": false, "/calendar/public/a": true, "/events": true, "/?s=x": false, "/a.pdf": false, "/a.pdf.html": true,
	} {
		before := len(*asked)
		_, err := c.Get(context.Background(), srv.URL+path)
		if (err == nil) != allowed || (len(*asked) > before) != allowed {
			t.Errorf("%s: err %v, %d requests", path, err, len(*asked)-before)
		}
	}
}

func TestGetReadsTheRulesMadeForItByName(t *testing.T) {
	srv, _ := site(t, "User-agent: *\nDisallow: /\n\nUser-agent: Someone\nUser-agent: CBCal\nDisallow: /private\n")
	if _, err := New().Get(context.Background(), srv.URL+"/events"); err != nil {
		t.Error(err)
	}
	if _, err := New().Get(context.Background(), srv.URL+"/private/x"); err == nil {
		t.Error("read a page it is asked by name not to")
	}
}

func TestGetTakesNoRulesAsLeave(t *testing.T) {
	srv, _ := site(t, "")
	if _, err := New().Get(context.Background(), srv.URL+"/events"); err != nil {
		t.Error(err)
	}
}
