package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetNamesItselfAndRetriesOnce(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	if _, err := New().Get(context.Background(), srv.URL); err == nil || calls != 1 {
		t.Errorf("err %v after %d calls", err, calls)
	}
}
