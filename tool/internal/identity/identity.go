// Package identity signs a workflow in to other services with the token
// GitHub issues it, so that no key is stored.
package identity

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

var client = &http.Client{Timeout: 20 * time.Second}

// GitHub asks for identity tokens the way a job granted id-token: write may.
type GitHub struct{ URL, Token string }

func FromEnv() GitHub {
	return GitHub{URL: os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"), Token: os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")}
}

func (g GitHub) IdentityToken(ctx context.Context, audience string) (string, error) {
	if g.URL == "" {
		return "", errors.New("not a GitHub job with id-token: write")
	}
	var out struct{ Value string }
	err := call(ctx, http.MethodGet, g.URL+"&audience="+url.QueryEscape(audience), g.Token, nil, &out)
	return out.Value, err
}

// Google trades a GitHub token for one that acts as a service account, by
// Workload Identity Federation.
type Google struct {
	GitHub            GitHub
	Provider, Account string
	STS, IAM          string
}

func (g Google) AccessToken(ctx context.Context) (string, error) {
	audience := "//iam.googleapis.com/" + g.Provider
	jwt, err := g.GitHub.IdentityToken(ctx, audience)
	if err != nil {
		return "", err
	}
	var federated struct {
		AccessToken string `json:"access_token"`
	}
	err = call(ctx, http.MethodPost, cmp.Or(g.STS, "https://sts.googleapis.com")+"/v1/token", "", map[string]string{
		"audience":           audience,
		"grantType":          "urn:ietf:params:oauth:grant-type:token-exchange",
		"requestedTokenType": "urn:ietf:params:oauth:token-type:access_token",
		"scope":              "https://www.googleapis.com/auth/cloud-platform",
		"subjectTokenType":   "urn:ietf:params:oauth:token-type:jwt",
		"subjectToken":       jwt,
	}, &federated)
	if err != nil {
		return "", err
	}
	var acting struct{ AccessToken string }
	err = call(ctx, http.MethodPost, cmp.Or(g.IAM, "https://iamcredentials.googleapis.com")+"/v1/projects/-/serviceAccounts/"+g.Account+":generateAccessToken",
		federated.AccessToken, map[string]any{"scope": []string{"https://www.googleapis.com/auth/calendar.events"}, "lifetime": "600s"}, &acting)
	return acting.AccessToken, err
}

func call(ctx context.Context, method, address, token string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
