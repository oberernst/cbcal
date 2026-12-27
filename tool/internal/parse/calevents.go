package parse

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

var (
	calEvent  = regexp.MustCompile(`(?m)^\s*calEvents\[[^\]]*\]\s*=\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')`)
	quotes    = strings.NewReplacer(`\"`, `"`, `\'`, `'`, `\\`, `\`)
	rule      = regexp.MustCompile(`(?i)<hr\b[^>]*>`)
	timed     = regexp.MustCompile(`(?i)\b(\d{1,2}(?::\d\d)?) ?([ap])\.?m\b\.?(?: ?(?:-|–|to) ?(\d{1,2}(?::\d\d)?) ?([ap])\.?m\b)?`)
	timeFirst = regexp.MustCompile(`(?i)^\d{1,2}(?::\d\d)? ?[ap]\.?m\b\.?[\s:–-]*`)
	dayAlone  = regexp.MustCompile(`(?i)^(?:when: ?)?(?:(?:mon|tues|wednes|thurs|fri|satur|sun)day,? )?(january|february|march|april|may|june|july|august|september|october|november|december) (\d{1,2})(?:st|nd|rd|th)?(?:,? 20\d\d)?\b`)
	placed    = regexp.MustCompile(`(?i)\b(?:place|location)\b[ :,]*(.{3,120}?\bNY \d{5})\b`)
)

// CalEvents reads the script some nyc.gov calendars are drawn from, a line
// for each day: calEvents[calEvents.length] = "1/13/2027|<html>||0|na|". A line
// across the page divides two meetings of one day. An entry that is commented
// out is one the board has taken down.
func CalEvents(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	entries := calEvent.FindAllSubmatch(d.Body, -1)
	if len(entries) == 0 {
		return nil, errors.New("no calEvents in the script")
	}
	from, _, err := since(board, d)
	if err != nil {
		return nil, err
	}
	var found []meeting.Observation
	for _, m := range entries {
		day, text, _ := strings.Cut(quotes.Replace(cmp.Or(string(m[1]), string(m[2]))), "|")
		date, err := time.Parse("1/2/2006", strings.TrimSpace(day))
		if err != nil || meeting.DateOf(date) < from {
			continue
		}
		text, _, _ = strings.Cut(text, "||")
		for _, part := range rule.Split(text, -1) {
			if o, ok := onDay(board, date, part, d.URL); ok {
				found = append(found, o)
			}
		}
	}
	return found, nil
}

// onDay reads what a calendar says of one meeting. Its title is the first
// line that is not a date.
func onDay(board meeting.Board, date time.Time, text, url string) (meeting.Observation, bool) {
	p := posting{url: url, about: text, date: meeting.DateOf(date)}
	lines := Lines([]byte(text))
	for _, line := range lines {
		m := dayAlone.FindStringSubmatch(line)
		if m == nil {
			if p.title == "" {
				p.title = timeFirst.ReplaceAllString(line, "")
			}
			continue
		}
		if p.problem == "" && (monthNumber(m[1]) != date.Month() || number(m[2]) != date.Day()) {
			p.problem = "The board lists this on " + date.Format("January 2") + " and writes " + m[1] + " " + m[2]
		}
	}
	all := strings.Join(lines, ", ")
	p.start, p.end = times(all)
	if _, known := board.Find(all); !known {
		if m := placed.FindStringSubmatch(all); m != nil {
			p.location, p.address = printed(board, m[1])
		}
	}
	return p.observe(board)
}

// times gives the first clock times in a text.
func times(text string) (start, end string) {
	m := timed.FindStringSubmatch(text)
	if m == nil {
		return "", ""
	}
	return twelve(m[1], m[2]), twelve(m[3], m[4])
}

func twelve(clock, half string) string {
	if !strings.Contains(clock, ":") {
		clock += ":00"
	}
	t, err := time.Parse("3:04PM", clock+strings.ToUpper(half)+"M")
	if err != nil {
		return ""
	}
	return t.Format("15:04")
}
