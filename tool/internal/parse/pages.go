package parse

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

const (
	weekdayName = `((?:mon|tues|wednes|thurs|fri|satur|sun)day)`
	monthName   = `(january|february|march|april|may|june|july|august|september|october|november|december)`
)

var (
	dayFirst  = regexp.MustCompile(`(?i)^\W*(?:.{0,80}\bwill be (?:on )?)?(?:` + weekdayName + `[.,]? *)?` + monthName + ` (\d{1,2})(?:st|nd|rd|th)?\b(?:,? ?(20\d\d))?(.*)$`)
	dayLast   = regexp.MustCompile(`(?i)^(.{4,120}?),? +(?:on )?(?:` + weekdayName + `, *)?` + monthName + ` (\d{1,2})(?:st|nd|rd|th)?, ?(20\d\d)$`)
	calendar  = regexp.MustCompile(`(?i)\b(calendar|dates|meetings?|schedule)\b`)
	clockSaid = regexp.MustCompile(`(?i)\bmeetings?\b.*\d ?[ap]\.?m\b`)
	venued    = regexp.MustCompile(`(?i)([\p{L}\d][^–—]{2,80}?) [-–—]+ (\d[\w-]* [^(]{2,60}?\b(?:avenue|ave|blvd|boulevard|broadway|parkway|place|plaza|road|st|street)\b)`)
	across    = regexp.MustCompile(`^[-–—_=*]{5,}$`)
	ifNeeded  = regexp.MustCompile(`(?i)^\*\*\W*meetings? will be held if necessary`)
)

// dayLine is a line of a page that gives a day. Rest is what else it says, and
// head the line above the run of days it is in.
type dayLine struct {
	at          int
	date        time.Time
	named, rest string
	head        string
	last        bool
}

type page struct {
	lines []string
	days  []dayLine
}

// open finds the days on a page. One given without its year is in the year of
// the calendar it stands under or, where none is named, the nearest.
func open(d Document) (page, error) {
	p := page{lines: Lines(d.Body)}
	year, head := 0, ""
	for i, line := range p.lines {
		m := dayFirst.FindStringSubmatch(line)
		day := dayLine{at: i, head: head}
		var month, date, given string
		if m != nil {
			day.named, month, date, given, day.rest = m[1], m[2], m[3], m[4], m[5]
		} else if m = dayLast.FindStringSubmatch(line); m != nil {
			day.head, day.named, month, date, given, day.last = m[1], m[2], m[3], m[4], m[5], true
		} else {
			head = line
			if years := yearWord.FindAllString(line, -1); len(years) == 1 && len(line) < 90 && calendar.MatchString(line) {
				year = number(years[0])
			}
			continue
		}
		in := number(given)
		if in == 0 {
			in = year
		}
		t, err := dayNear(d.Fetched, monthNumber(month), number(date), in).Time()
		if err != nil {
			continue
		}
		day.date = t
		p.days = append(p.days, day)
	}
	if len(p.days) == 0 {
		return p, errors.New("no day is named on the page")
	}
	return p, nil
}

// under gives the lines below a day, up to the next one or a line drawn across
// the page.
func (p page) under(day dayLine) []string {
	const most = 12
	end := min(day.at+1+most, len(p.lines))
	for _, next := range p.days {
		if next.at > day.at {
			end = min(end, next.at)
			break
		}
	}
	lines := p.lines[day.at+1 : end]
	if at := slices.IndexFunc(lines, across.MatchString); at >= 0 {
		return lines[:at]
	}
	return lines
}

// usual is the time a page says its meetings are held at, in the nearest
// line above a day or else the first below it.
func (p page) usual(day dayLine) string {
	said := ""
	for i, line := range p.lines {
		if i > day.at && said != "" {
			break
		}
		if clockSaid.MatchString(line) && !dayFirst.MatchString(line) {
			said, _ = times(line)
		}
	}
	return said
}

func (day dayLine) posting(d Document) posting {
	p := posting{url: d.URL, date: meeting.DateOf(day.date)}
	on := day.date.Weekday()
	switch {
	case day.named != "" && !strings.EqualFold(day.named, on.String()):
		p.problem = fmt.Sprintf("Listed as a %s, but %s is a %s", day.named, day.date.Format("January 2"), on)
	case day.named == "" && (on == time.Saturday || on == time.Sunday):
		p.problem = fmt.Sprintf("The board lists %s, a %s", day.date.Format("January 2"), on)
	}
	return p
}

// readPage makes a reader of pages from what one layout says of a day.
func readPage(entry func(meeting.Board, page, dayLine, *posting)) Func {
	return func(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
		from, _, err := since(board, d)
		if err != nil {
			return nil, err
		}
		p, err := open(d)
		if err != nil {
			return nil, err
		}
		var found []meeting.Observation
		for _, day := range p.days {
			if meeting.DateOf(day.date) < from {
				continue
			}
			post := day.posting(d)
			entry(board, p, day, &post)
			o, ok := post.observe(board)
			if ok && !slices.ContainsFunc(found, func(f meeting.Observation) bool {
				return f.Body == o.Body && f.Title == o.Title && f.Date == o.Date
			}) {
				found = append(found, o)
			}
		}
		return found, nil
	}
}

// Headings reads a page that names a meeting and gives its days beneath. An
// agenda listed as "Parks Committee Agenda, December 14, 2026" is read too, and
// has no time. The place is on the line of the day or the one below.
var Headings = readPage(func(board meeting.Board, p page, day dayLine, post *posting) {
	post.title, post.about = day.head, day.rest
	if day.last {
		return
	}
	if post.start, post.end = times(day.rest); post.start == "" {
		post.start = p.usual(day)
	}
	post.cancelled = off.MatchString(day.rest)
	lines := append([]string{day.rest}, p.under(day)...)
	for _, line := range lines[:min(2, len(lines))] {
		if _, known := board.Find(line); known {
			post.about = line
			return
		}
		_, after, dashed := strings.Cut(line, "--")
		if !dashed {
			after = line
		}
		if m := venued.FindStringSubmatch(after); m != nil {
			post.location = strings.TrimSpace(m[1]) + ", " + m[2]
			return
		}
	}
})

// Entries reads a page that gives a day and, beneath it, the meeting.
var Entries = readPage(func(board meeting.Board, p page, day dayLine, post *posting) {
	lines := append([]string{day.rest}, p.under(day)...)
	post.tell(lines)
	for _, line := range lines {
		if _, ok := board.Body(line); ok {
			post.title = line
			break
		}
	}
})

// Dates reads a page that lists the days of the full board alone, the first
// body of the board file.
var Dates = readPage(func(board meeting.Board, p page, day dayLine, post *posting) {
	post.tell(append([]string{day.rest}, p.under(day)...))
	post.title = board.Bodies[0].Name
	if post.start == "" {
		post.start = p.usual(day)
	}
	post.tentative = strings.HasPrefix(p.lines[day.at], "**") && slices.ContainsFunc(p.lines, ifNeeded.MatchString)
})

func (p *posting) tell(lines []string) {
	p.about = strings.Join(lines, " ")
	p.start, p.end = times(p.about)
	p.cancelled = slices.ContainsFunc(lines, offFirst.MatchString)
}
