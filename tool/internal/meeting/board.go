package meeting

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Board struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	URL           string   `json:"url"`
	Email         string   `json:"email"`
	Phone         string   `json:"phone"`
	Timezone      string   `json:"timezone"`
	Places        []Place  `json:"places"`
	Bodies        []Body   `json:"bodies"`
	Ignore        []string `json:"ignore"`
	Recess        []int    `json:"recess"`
	ProjectMonths int      `json:"project_months"`
	Sources       []Source `json:"sources"`
	Publish       []string `json:"publish"`
	// GoogleCalendar is the ID of the calendar the board is published to.
	GoogleCalendar string `json:"google_calendar"`
}

// Body is a committee or the full board. Match lists the words, in lower
// case, that name it in a source. Rule is its usual day and Place the ID of its
// usual place. One with no Name stands for meetings of no body listed, and each
// of those goes by the title it was posted under.
type Body struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Match []string `json:"match"`
	Rule  string   `json:"rule"`
	Start string   `json:"start"`
	End   string   `json:"end"`
	Place string   `json:"place"`
}

// Source is something to read. One with From is found among the links of
// another source, matched by Link, and the newest Latest of them are read. Page
// is what people are sent to where URL is only the data behind it.
type Source struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Page   string `json:"page"`
	From   string `json:"from"`
	Link   string `json:"link"`
	Latest int    `json:"latest"`
	Parser string `json:"parser"`
}

func LoadBoard(path string) (Board, error) {
	f, err := os.Open(path)
	if err != nil {
		return Board{}, err
	}
	defer f.Close()
	var b Board
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return Board{}, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := time.LoadLocation(b.Timezone); err != nil {
		return Board{}, fmt.Errorf("%s: %w", path, err)
	}
	for _, body := range b.Bodies {
		if body.Place != "" && !slices.ContainsFunc(b.Places, func(p Place) bool { return p.ID == body.Place }) {
			return Board{}, fmt.Errorf("%s: %s: no place is called %q", path, body.ID, body.Place)
		}
		if body.Rule == "" {
			continue
		}
		if _, err := ParseRule(body.Rule); err != nil {
			return Board{}, fmt.Errorf("%s: %s: %w", path, body.ID, err)
		}
	}
	return b, nil
}

// Body finds the body a line of text names. A line the board ignores, or
// that names none, is not one.
func (b Board) Body(text string) (Body, bool) {
	all := b.Named(text)
	if len(all) == 0 {
		return Body{}, false
	}
	return all[0], true
}

// Named gives every body a line of text names, as that of a joint meeting
// does, in the order of the board file.
func (b Board) Named(text string) []Body {
	text = strings.ToLower(text)
	if slices.ContainsFunc(b.Ignore, func(skip string) bool { return strings.Contains(text, skip) }) {
		return nil
	}
	var all []Body
	for _, body := range b.Bodies {
		if body.Name == "" && len(all) > 0 {
			continue
		}
		if slices.ContainsFunc(body.Match, func(word string) bool { return strings.Contains(text, word) }) {
			all = append(all, body)
		}
	}
	return all
}

// Rule is a day such as the second Monday of a month. N is 0 for the last.
type Rule struct {
	N       int
	Weekday time.Weekday
}

var errRule = errors.New(`a rule is written "1 monday" to "4 friday", or "last friday"`)

func ParseRule(text string) (Rule, error) {
	nth, day, ok := strings.Cut(text, " ")
	if !ok {
		return Rule{}, errRule
	}
	r := Rule{Weekday: -1}
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(d.String(), day) {
			r.Weekday = d
		}
	}
	if nth != "last" {
		r.N, _ = strconv.Atoi(nth)
		if r.N < 1 || r.N > 4 {
			return Rule{}, errRule
		}
	}
	if r.Weekday < 0 {
		return Rule{}, errRule
	}
	return r, nil
}

func (r Rule) In(year int, month time.Month) Date {
	if r.N == 0 {
		last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
		return DateOf(last.AddDate(0, 0, -int(last.Weekday()-r.Weekday+7)%7))
	}
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	return DateOf(first.AddDate(0, 0, int(r.Weekday-first.Weekday()+7)%7+7*(r.N-1)))
}
