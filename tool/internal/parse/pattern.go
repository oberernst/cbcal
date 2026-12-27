package parse

import (
	"context"
	"slices"
	"time"

	"cbcal/internal/meeting"
)

// PatternSource is the parser whose meetings are projected, not posted.
const PatternSource = "pattern"

// Pattern projects each body's usual day over the months ahead, from the day
// the document is dated.
func Pattern(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	zone, err := time.LoadLocation(board.Timezone)
	if err != nil {
		return nil, err
	}
	local := d.Fetched.In(zone)
	today := meeting.DateOf(local)
	var found []meeting.Observation
	for ahead := range board.ProjectMonths + 1 {
		month := time.Date(local.Year(), local.Month()+time.Month(ahead), 1, 0, 0, 0, 0, time.UTC)
		if slices.Contains(board.Recess, int(month.Month())) {
			continue
		}
		for _, body := range board.Bodies {
			rule, err := meeting.ParseRule(body.Rule)
			if err != nil {
				continue
			}
			date := rule.In(month.Year(), month.Month())
			if date < today {
				continue
			}
			o := meeting.Observation{Body: body.ID, Date: date, Month: date.Month(), Start: body.Start, End: body.End, Status: meeting.Tentative}
			if name := holiday(date); name != "" {
				o.Problem = "The usual day is " + name + ", so expect another day"
			}
			found = append(found, o)
		}
	}
	return found, nil
}

func holiday(date meeting.Date) string {
	t, err := date.Time()
	if err != nil {
		return ""
	}
	switch t.Format("01-02") {
	case "01-01":
		return "New Year's Day"
	case "06-19":
		return "Juneteenth"
	case "07-04":
		return "Independence Day"
	case "11-11":
		return "Veterans Day"
	case "12-24":
		return "Christmas Eve"
	case "12-25":
		return "Christmas Day"
	case "12-31":
		return "New Year's Eve"
	}
	for _, h := range []struct {
		month time.Month
		rule  meeting.Rule
		name  string
	}{
		{time.January, meeting.Rule{N: 3, Weekday: time.Monday}, "Martin Luther King Jr. Day"},
		{time.February, meeting.Rule{N: 3, Weekday: time.Monday}, "Presidents' Day"},
		{time.May, meeting.Rule{Weekday: time.Monday}, "Memorial Day"},
		{time.September, meeting.Rule{N: 1, Weekday: time.Monday}, "Labor Day"},
		{time.October, meeting.Rule{N: 2, Weekday: time.Monday}, "Columbus Day"},
		{time.November, meeting.Rule{N: 4, Weekday: time.Thursday}, "Thanksgiving"},
	} {
		if t.Month() == h.month && h.rule.In(t.Year(), h.month) == date {
			return h.name
		}
	}
	return ""
}
