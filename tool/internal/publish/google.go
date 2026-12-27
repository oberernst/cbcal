package publish

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

// Google keeps a Google Calendar holding a board's meetings and nothing else
// this program put there.
type Google struct {
	Base  string
	Token func(context.Context) (string, error)
}

type when struct {
	DateTime string `json:"dateTime,omitempty"`
	Date     string `json:"date,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
}

type tags struct {
	Private map[string]string `json:"private"`
}

type googleEvent struct {
	ID           string `json:"id,omitempty"`
	Summary      string `json:"summary"`
	Description  string `json:"description"`
	Location     string `json:"location,omitempty"`
	Start        when   `json:"start"`
	End          when   `json:"end"`
	Status       string `json:"status"`
	Transparency string `json:"transparency"`
	ColorID      string `json:"colorId,omitempty"`
	Extended     tags   `json:"extendedProperties"`
}

var googleHTTP = &http.Client{Timeout: 20 * time.Second}

// GoogleHash changes when what Google should hold does.
func GoogleHash(board meeting.Board, ms []meeting.Meeting) string {
	b, _ := json.Marshal(wanted(board, ms))
	sum := sha256.Sum256(append(b, board.GoogleCalendar...))
	return hex.EncodeToString(sum[:8])
}

func wanted(board meeting.Board, ms []meeting.Meeting) []googleEvent {
	var out []googleEvent
	for _, m := range ms {
		// A status of cancelled would delete the event, so the title says it.
		e := googleEvent{
			Summary: Title(m), Description: Description(board, m), Location: m.Location, Status: "confirmed", Transparency: "opaque",
		}
		if m.Status != meeting.Confirmed {
			e.Transparency, e.ColorID = "transparent", "8"
		}
		if from, to, ok := Hours(board, m); ok {
			e.Start = when{DateTime: from.Format(time.RFC3339), TimeZone: board.Timezone}
			e.End = when{DateTime: to.Format(time.RFC3339), TimeZone: board.Timezone}
		} else if day, err := m.Date.Time(); err == nil {
			e.Start, e.End = when{Date: string(m.Date)}, when{Date: string(meeting.DateOf(day.AddDate(0, 0, 1)))}
		} else {
			continue
		}
		b, _ := json.Marshal(e)
		sum := sha256.Sum256(b)
		e.Extended.Private = map[string]string{"cbcal": board.ID, "hash": hex.EncodeToString(sum[:8])}
		id := sha256.Sum256([]byte(m.ID))
		e.ID = strings.ToLower(base32.HexEncoding.WithPadding(base32.NoPadding).EncodeToString(id[:20]))
		out = append(out, e)
	}
	return out
}

func (g Google) Publish(ctx context.Context, board meeting.Board, ms []meeting.Meeting) error {
	token, err := g.Token(ctx)
	if err != nil {
		return err
	}
	base := cmp.Or(g.Base, "https://www.googleapis.com/calendar/v3") + "/calendars/" + url.PathEscape(board.GoogleCalendar) + "/events"
	held := map[string]string{}
	for next := ""; ; {
		var list struct {
			Items         []googleEvent
			NextPageToken string
		}
		query := url.Values{"privateExtendedProperty": {"cbcal=" + board.ID}, "maxResults": {"2500"}, "pageToken": {next}}
		if _, err := g.call(ctx, http.MethodGet, base+"?"+query.Encode(), token, nil, &list); err != nil {
			return err
		}
		for _, e := range list.Items {
			held[e.ID] = e.Extended.Private["hash"]
		}
		if next = list.NextPageToken; next == "" {
			break
		}
	}
	for _, e := range wanted(board, ms) {
		hash, there := held[e.ID]
		delete(held, e.ID)
		if there && hash == e.Extended.Private["hash"] {
			continue
		}
		if !there {
			code, err := g.call(ctx, http.MethodPost, base, token, e, nil)
			if err == nil {
				continue
			}
			// Google remembers the ID of a deleted event and only an update
			// brings it back.
			if code != http.StatusConflict {
				return err
			}
		}
		if _, err := g.call(ctx, http.MethodPut, base+"/"+e.ID, token, e, nil); err != nil {
			return err
		}
	}
	for id := range held {
		if code, err := g.call(ctx, http.MethodDelete, base+"/"+id, token, nil, nil); err != nil && code != http.StatusGone {
			return err
		}
	}
	return nil
}

func (g Google) call(ctx context.Context, method, address, token string, in, out any) (int, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := googleHTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("Google Calendar answered %s to %s", resp.Status, method)
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(resp.Body).Decode(out)
}
