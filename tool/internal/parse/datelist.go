package parse

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

var (
	dated     = regexp.MustCompile(`(?i)^(?:(?:mon|tues?|wed(?:nes)?|thu(?:rs)?|fri|sat(?:ur)?|sun)(?:day)?,? )?(january|february|march|april|may|june|july|august|september|october|november|december) (\d{1,2})(?:st|nd|rd|th)?(?:,? (20\d\d))?\b(.*)$`)
	cancelled = regexp.MustCompile(`(?i)\bcancell?ed\b`)
)

// DateList reads a page that names a meeting a line, its date first. A line
// that gives "Cancelled" in place of the date is a meeting of the month the
// other lines name.
func DateList(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	var found []meeting.Observation
	month := ""
	for _, line := range Lines(d.Body) {
		o := meeting.Observation{URL: d.URL, Status: meeting.Confirmed}
		rest := line
		if m := dated.FindStringSubmatch(line); m != nil {
			o.Date = dayNear(d.Fetched, monthNumber(m[1]), number(m[2]), number(m[3]))
			if o.Date == "" {
				continue
			}
			rest = m[4]
			o.Month = o.Date.Month()
		} else if !cancelled.MatchString(line) {
			continue
		}
		body, ok := board.Body(rest)
		if !ok {
			continue
		}
		o.Body = body.ID
		if cancelled.MatchString(line) {
			o.Status = meeting.Cancelled
		}
		if month == "" {
			month = o.Month
		}
		found = append(found, o)
	}
	if month == "" {
		return nil, errors.New("no dated meeting on the page")
	}
	for i := range found {
		if found[i].Month == "" {
			found[i].Month = month
		}
	}
	return found, nil
}

// dayNear is the day a page means by a month and day, in the year that puts
// it closest to when the page was read. A day the month lacks is "".
func dayNear(now time.Time, month time.Month, day, year int) meeting.Date {
	years := []int{year}
	if year == 0 {
		years = []int{now.Year(), now.Year() + 1, now.Year() - 1}
	}
	var best time.Time
	for _, y := range years {
		t := time.Date(y, month, day, 0, 0, 0, 0, time.UTC)
		if t.Month() != month {
			continue
		}
		if best.IsZero() || t.Sub(now).Abs() < best.Sub(now).Abs() {
			best = t
		}
	}
	if best.IsZero() {
		return ""
	}
	return meeting.DateOf(best)
}

func monthNumber(name string) time.Month {
	for m := time.January; m <= time.December; m++ {
		if strings.EqualFold(m.String(), name) {
			return m
		}
	}
	return 0
}

func number(digits string) int {
	n, _ := strconv.Atoi(digits)
	return n
}
