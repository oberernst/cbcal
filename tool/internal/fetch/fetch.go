// Package fetch reads public pages politely.
package fetch

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// agent names the program. nyc.gov refuses the names HTTP libraries send by
// default and answers a program that says what it is.
const agent = "cbcal/0.1 (public meeting calendar)"

const largest = 32 << 20

type Client struct {
	http *http.Client
	wait time.Duration
}

func New() *Client {
	return &Client{http: &http.Client{Timeout: 25 * time.Second}, wait: 500 * time.Millisecond}
}

// Get reads an address, trying once more if the server or the network fails.
// A refusal is final.
func (c *Client) Get(ctx context.Context, address string) ([]byte, error) {
	body, again, err := c.once(ctx, address)
	if !again {
		return body, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(c.wait):
	}
	body, _, err = c.once(ctx, address)
	return body, err
}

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
		return nil, resp.StatusCode >= 500, fmt.Errorf("%s answered %s", address, resp.Status)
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
