// Package sync reads a board's sources and brings its meetings up to date.
package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	gosync "sync"
	"time"

	"cbcal/internal/meeting"
	"cbcal/internal/parse"
	"cbcal/internal/reconcile"
)

// State is everything held about a board between runs. A run that finds
// nothing new on the same day gives the same state, byte for byte.
type State struct {
	Checked meeting.Date `json:"checked"`
	// Unpublished is set while Google Calendar cannot be written to.
	Unpublished bool                `json:"unpublished,omitempty"`
	Failing     []string            `json:"failing,omitempty"`
	Google      string              `json:"google,omitempty"`
	Documents   map[string]Document `json:"documents"`
	Meetings    []meeting.Meeting   `json:"meetings"`
}

// Document is what was read at an address. Hash is of the bytes the reading
// was made from, and Read the last day the address answered.
type Document struct {
	Source string                `json:"source"`
	Read   meeting.Date          `json:"read,omitempty"`
	Hash   string                `json:"hash,omitempty"`
	Seen   []meeting.Observation `json:"seen"`
}

type Engine struct {
	Web interface {
		Get(context.Context, string) ([]byte, error)
	}
	Parsers map[string]parse.Func
	Log     func(format string, args ...any)
}

type result struct {
	address string
	doc     Document
	body    []byte
	failed  bool
}

// Run reads every source and merges what they say into what was held. A
// source that cannot be read keeps its last reading and is listed as failing,
// unless it only did not answer and had the day before.
func (e Engine) Run(ctx context.Context, board meeting.Board, held State, now time.Time) State {
	zone, err := time.LoadLocation(board.Timezone)
	if err != nil {
		zone = time.UTC
	}
	next := State{Checked: meeting.DateOf(now.In(zone)), Google: held.Google, Documents: map[string]Document{}}

	results := map[string][]result{}
	pages := map[string]result{}
	var direct, linked []meeting.Source
	for _, s := range board.Sources {
		if s.From == "" {
			direct = append(direct, s)
		} else {
			linked = append(linked, s)
		}
	}
	for i, r := range each(direct, func(s meeting.Source) result { return e.read(ctx, board, held, s, s.URL, now) }) {
		results[direct[i].ID] = []result{r}
		pages[direct[i].ID] = r
	}
	type job struct {
		source  meeting.Source
		address string
	}
	var jobs []job
	for _, s := range linked {
		from := pages[s.From]
		addresses, err := parse.Links(parse.Document{URL: from.address, Body: from.body}, s.Link, s.Latest)
		if err != nil {
			e.Log("%s: %s: %v", board.ID, s.ID, err)
		}
		if len(addresses) == 0 {
			if from.body != nil && !from.failed {
				results[s.ID] = append(results[s.ID], result{address: from.address, failed: true})
			}
			for address, doc := range held.Documents {
				if doc.Source == s.ID {
					results[s.ID] = append(results[s.ID], result{address: address, doc: doc})
				}
			}
		}
		for _, a := range addresses {
			jobs = append(jobs, job{s, a})
		}
	}
	for i, r := range each(jobs, func(j job) result { return e.read(ctx, board, held, j.source, j.address, now) }) {
		results[jobs[i].source.ID] = append(results[jobs[i].source.ID], r)
	}

	var seen []meeting.Observation
	for _, s := range board.Sources {
		rs := results[s.ID]
		slices.SortFunc(rs, func(a, b result) int { return strings.Compare(a.address, b.address) })
		for _, r := range rs {
			if r.failed {
				next.Failing = append(next.Failing, r.address)
			}
			if r.address != "" && (len(r.doc.Seen) > 0 || s.From == "" && r.doc.Source != "") {
				next.Documents[r.address] = r.doc
			}
			seen = append(seen, r.doc.Seen...)
		}
	}
	next.Meetings = reconcile.Merge(board, held.Meetings, seen, now)
	return next
}

func (e Engine) read(ctx context.Context, board meeting.Board, held State, s meeting.Source, address string, now time.Time) result {
	last := held.Documents[address]
	fail := func(err error) result {
		e.Log("%s: %s: %v", board.ID, s.ID, err)
		return result{address: address, doc: last, failed: true}
	}
	read, ok := e.Parsers[s.Parser]
	if !ok {
		return fail(fmt.Errorf("no parser is called %q", s.Parser))
	}
	zone, err := time.LoadLocation(board.Timezone)
	if err != nil {
		zone = time.UTC
	}
	local := now.In(zone)
	today, yesterday := meeting.DateOf(local), meeting.DateOf(local.AddDate(0, 0, -1))
	var body []byte
	if address != "" {
		if body, err = e.Web.Get(ctx, address); err != nil {
			r := fail(err)
			r.failed = last.Read < yesterday
			return r
		}
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:16])
	// Only a linked document is known by its bytes: a page can carry a script
	// that differs on every request.
	if s.From != "" && last.Hash == hash {
		last.Read = today
		return result{address: address, doc: last, body: body}
	}
	seen, err := read(ctx, board, parse.Document{URL: address, Body: body, Fetched: now})
	if err != nil {
		r := fail(err)
		r.body = body
		return r
	}
	for i := range seen {
		seen[i].Source = s.ID
		if s.Page != "" && seen[i].URL == address {
			seen[i].URL = s.Page
		}
	}
	doc := Document{Source: s.ID, Read: today, Seen: seen}
	if s.From != "" {
		doc.Hash = hash
	}
	return result{address: address, doc: doc, body: body}
}

func each[T, R any](in []T, do func(T) R) []R {
	out := make([]R, len(in))
	var wg gosync.WaitGroup
	for i, v := range in {
		wg.Go(func() { out[i] = do(v) })
	}
	wg.Wait()
	return out
}
