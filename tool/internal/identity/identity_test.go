package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGoogleTokenComesFromTheGitHubOne(t *testing.T) {
	const provider = "projects/1/locations/global/workloadIdentityPools/p/providers/gh"
	mux := http.NewServeMux()
	mux.HandleFunc("/oidc", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer req" || r.URL.Query().Get("audience") != "//iam.googleapis.com/"+provider || r.URL.Query().Get("v") != "1" {
			t.Errorf("asked GitHub %s", r.URL)
		}
		json.NewEncoder(w).Encode(map[string]string{"value": "jwt"})
	})
	mux.HandleFunc("/v1/token", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		json.NewDecoder(r.Body).Decode(&in)
		if in["subjectToken"] != "jwt" || in["audience"] != "//iam.googleapis.com/"+provider {
			t.Errorf("exchanged %v", in)
		}
		json.NewEncoder(w).Encode(map[string]string{"access_token": "sts"})
	})
	mux.HandleFunc("/v1/projects/-/serviceAccounts/bot@x:generateAccessToken", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sts" {
			t.Error("impersonated without the exchanged token")
		}
		json.NewEncoder(w).Encode(map[string]string{"accessToken": "cal"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	gh := GitHub{URL: srv.URL + "/oidc?v=1", Token: "req"}
	g := Google{GitHub: gh, Provider: provider, Account: "bot@x", STS: srv.URL, IAM: srv.URL}
	got, err := g.AccessToken(context.Background())
	if err != nil || got != "cal" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := (GitHub{}).IdentityToken(context.Background(), "x"); err == nil {
		t.Error("a job without id-token permission gave a token")
	}
}
