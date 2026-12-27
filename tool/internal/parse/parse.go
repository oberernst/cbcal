// Package parse turns a fetched document into the meetings it names.
package parse

import (
	"cmp"
	"context"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

type Document struct {
	URL     string
	Body    []byte
	Fetched time.Time
}

// Func reads a document. A document it finds no meetings in is an error,
// since a blocked or rebuilt page would otherwise read as an empty calendar.
type Func func(context.Context, meeting.Board, Document) ([]meeting.Observation, error)

var (
	hidden = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)>|<!--.*?-->`)
	breaks = regexp.MustCompile(`(?i)</?(li|p|br|div|tr|h[1-6]|ul|ol|table)\b[^>]*>`)
	tag    = regexp.MustCompile(`<[^>]*>`)
	anchor = regexp.MustCompile(`(?is)<a\b[^>]*\bhref="([^"]+)"[^>]*>(.*?)</a>`)
)

// Lines gives the text of a page a block at a time, with space collapsed.
func Lines(page []byte) []string {
	text := hidden.ReplaceAllString(string(page), "")
	text = strings.Join(strings.Fields(text), " ")
	text = breaks.ReplaceAllString(text, "\n")
	text = html.UnescapeString(tag.ReplaceAllString(text, ""))
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// Links gives the addresses on a page that match a pattern themselves or in
// the words of the link, those naming the latest month first and at most n of
// them. The words go before the file's name, which boards copy from month to
// month.
func Links(d Document, pattern string, n int) ([]string, error) {
	want, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(d.URL)
	if err != nil {
		return nil, err
	}
	var found []string
	months := map[string]string{}
	for _, m := range anchor.FindAllSubmatch(d.Body, -1) {
		href := html.UnescapeString(string(m[1]))
		words := strings.Join(Lines(m[2]), " ")
		if !want.MatchString(href) && !want.MatchString(words) {
			continue
		}
		at, err := base.Parse(href)
		if err != nil || slices.Contains(found, at.String()) {
			continue
		}
		found = append(found, at.String())
		months[at.String()] = cmp.Or(monthNamed(words), monthNamed(href))
	}
	slices.SortStableFunc(found, func(a, b string) int { return cmp.Compare(months[b], months[a]) })
	if n > 0 && len(found) > n {
		found = found[:n]
	}
	return found, nil
}

var (
	monthWord = regexp.MustCompile(`(?i)(january|february|march|april|may|june|july|august|september|october|november|december)`)
	yearWord  = regexp.MustCompile(`20\d\d`)
)

// monthNamed is the YYYY-MM a file's address names, or "" if it names none.
func monthNamed(address string) string {
	file := address[strings.LastIndex(address, "/")+1:]
	year := yearWord.FindString(file)
	if year == "" {
		year = yearWord.FindString(address)
	}
	month := monthNumber(monthWord.FindString(file))
	if year == "" || month == 0 {
		return ""
	}
	return meeting.DateOf(time.Date(number(year), month, 1, 0, 0, 0, 0, time.UTC)).Month()
}

// LinksOnly reads nothing from a page that matters for the documents it links
// to alone.
func LinksOnly(context.Context, meeting.Board, Document) ([]meeting.Observation, error) {
	return nil, nil
}

// AtMost lets n readings run at once.
func AtMost(n int, read Func) Func {
	places := make(chan struct{}, n)
	return func(ctx context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
		places <- struct{}{}
		defer func() { <-places }()
		return read(ctx, board, d)
	}
}
