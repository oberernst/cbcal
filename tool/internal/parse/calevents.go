package parse

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

var (
	calEvent = regexp.MustCompile(`(?m)^\s*calEvents\[[^\]]*\]\s*=\s*"((?:[^"\\]|\\.)*)"`)
	timed    = regexp.MustCompile(`(?i)\b(\d{1,2}(?::\d\d)?) ?([ap])\.?m\b`)
)

// CalEvents reads the script some nyc.gov calendars are drawn from, a line
// for each event: calEvents[calEvents.length] = "1/13/2027|<html>|...". An
// entry that is commented out is one the board has taken down.
func CalEvents(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	entries := calEvent.FindAllSubmatch(d.Body, -1)
	if len(entries) == 0 {
		return nil, errors.New("no calEvents in the script")
	}
	var found []meeting.Observation
	for _, m := range entries {
		day, text, _ := strings.Cut(strings.ReplaceAll(string(m[1]), `\"`, `"`), "|")
		date, err := time.Parse("1/2/2006", strings.TrimSpace(day))
		if err != nil {
			continue
		}
		line := strings.Join(Lines([]byte(text)), " ")
		body, ok := board.Body(line)
		if !ok {
			continue
		}
		o := meeting.Observation{URL: d.URL, Body: body.ID, Date: meeting.DateOf(date), Month: meeting.DateOf(date).Month(), Status: meeting.Confirmed}
		if t := timed.FindStringSubmatch(line); t != nil {
			clock := t[1]
			if !strings.Contains(clock, ":") {
				clock += ":00"
			}
			if at, err := time.Parse("3:04PM", clock+strings.ToUpper(t[2])+"M"); err == nil {
				o.Start = at.Format("15:04")
			}
		}
		if cancelled.MatchString(line) {
			o.Status = meeting.Cancelled
		}
		found = append(found, o)
	}
	return found, nil
}
