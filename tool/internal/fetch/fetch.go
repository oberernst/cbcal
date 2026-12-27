// Package fetch reads public pages politely.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// agent names the program. nyc.gov refuses the names HTTP libraries send by
// default and answers a program that says what it is.
const (
	name  = "cbcal"
	agent = name + "/0.1 (public meeting calendar)"
)

const largest = 32 << 20

type Client struct {
	http  *http.Client
	wait  time.Duration
	mu    sync.Mutex
	hosts map[string]*host
}

// host is a site, what it asks in robots.txt, and when it may next be asked
// for a page.
type host struct {
	learn sync.Once
	rules robots
	err   error
	mu    sync.Mutex
	next  time.Time
}

func New() *Client {
	return &Client{http: &http.Client{Timeout: 25 * time.Second}, wait: 500 * time.Millisecond, hosts: map[string]*host{}}
}

// Get reads an address its site lets programs read, trying once more if the
// server or the network fails. A refusal is final.
func (c *Client) Get(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	h := c.host(ctx, u)
	if h.err != nil {
		return nil, h.err
	}
	if !h.rules.allows(u.RequestURI()) {
		return nil, fmt.Errorf("robots.txt keeps programs out of %s", address)
	}
	if err := h.turn(ctx); err != nil {
		return nil, err
	}
	return c.twice(ctx, address, h.turn)
}

func (c *Client) host(ctx context.Context, u *url.URL) *host {
	c.mu.Lock()
	h := c.hosts[u.Host]
	if h == nil {
		h = &host{}
		c.hosts[u.Host] = h
	}
	c.mu.Unlock()
	h.learn.Do(func() {
		address := u.Scheme + "://" + u.Host + "/robots.txt"
		text, err := c.twice(ctx, address, func(context.Context) error { return nil })
		var no refusal
		switch {
		case err == nil:
			h.rules = parseRobots(string(text), name)
		case !errors.As(err, &no) || no.code >= 500:
			h.err = err
		}
	})
	return h
}

// turn waits until the site may be asked again.
func (h *host) turn(ctx context.Context) error {
	h.mu.Lock()
	at := h.next
	if now := time.Now(); at.Before(now) {
		at = now
	}
	h.next = at.Add(h.rules.delay)
	h.mu.Unlock()
	return sleep(ctx, time.Until(at))
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (c *Client) twice(ctx context.Context, address string, turn func(context.Context) error) ([]byte, error) {
	body, again, err := c.once(ctx, address)
	if !again {
		return body, err
	}
	if err := sleep(ctx, c.wait); err != nil {
		return nil, err
	}
	if err := turn(ctx); err != nil {
		return nil, err
	}
	body, _, err = c.once(ctx, address)
	return body, err
}

type refusal struct {
	address, status string
	code            int
}

func (r refusal) Error() string { return r.address + " answered " + r.status }

func (c *Client) once(ctx context.Context, address string) (body []byte, again bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", agent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode >= 500, refusal{address, resp.Status, resp.StatusCode}
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, largest+1))
	if err != nil {
		return nil, true, err
	}
	if len(body) > largest {
		return nil, false, fmt.Errorf("%s is over %d MB", address, largest>>20)
	}
	return body, false, nil
}
