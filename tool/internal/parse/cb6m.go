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
	boxTitle  = regexp.MustCompile(`(?s)class="meetings_calendar_box_title">(.*?)</h2>`)
	boxText   = regexp.MustCompile(`(?s)class="meetings_calendar_box_text">(.*?)</div>`)
	boxLater  = regexp.MustCompile(`(?s)class="meetings_calendar_upcomming_text">(.*?)</div>`)
	boxNext   = regexp.MustCompile(`^\w+, (\w+ \d{1,2}, 20\d\d) at `)
	boxAgenda = regexp.MustCompile(`(?s)<div class="agenda_hideable.*?</div>`)
)

// CB6M reads the meetings page of Manhattan's Community Board 6, a box for
// each committee: its next meeting in full, and the days of those after it.
func CB6M(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	from, _, err := since(board, d)
	if err != nil {
		return nil, err
	}
	var found []meeting.Observation
	add := func(p posting) {
		if o, ok := p.observe(board); ok && p.date >= from {
			found = append(found, o)
		}
	}
	for _, box := range strings.Split(string(d.Body), "meetings_calendar_wrapper")[1:] {
		title := boxTitle.FindStringSubmatch(box)
		if title == nil {
			return nil, errors.New("a box on the page has no committee")
		}
		about := ""
		var next string
		for _, m := range boxText.FindAllStringSubmatch(boxAgenda.ReplaceAllString(box, ""), -1) {
			text := plain(m[1])
			if when := boxNext.FindStringSubmatch(text); when != nil && next == "" {
				next = when[1]
				p := posting{url: d.URL, title: title[1], about: about}
				p.start, p.end = times(text)
				if day, err := time.Parse("January 2, 2006", next); err == nil {
					p.date = meeting.DateOf(day)
					add(p)
				}
			}
			about = cmp.Or(about, text)
		}
		later := boxLater.FindStringSubmatch(box)
		if later == nil {
			continue
		}
		for _, line := range Lines([]byte(later[1])) {
			if m := dayFirst.FindStringSubmatch(line); m != nil {
				p := posting{url: d.URL, title: title[1], date: dayNear(d.Fetched, monthNumber(m[2]), number(m[3]), number(m[4]))}
				p.start, p.end = times(m[5])
				p.cancelled = off.MatchString(m[5])
				add(p)
			}
		}
	}
	if len(found) == 0 {
		return nil, errors.New("no meeting on the page")
	}
	return found, nil
}
