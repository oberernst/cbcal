package meeting

import (
	"regexp"
	"slices"
	"strings"
)

// Place is somewhere a board meets. Match lists what names it in a source,
// in lower case. At is its longitude and latitude.
type Place struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Address string     `json:"address"`
	At      [2]float64 `json:"at"`
	Match   []string   `json:"match"`
}

var (
	words  = regexp.MustCompile(`[\p{L}\p{N}]+`)
	number = regexp.MustCompile(`^\d{3,}`)
)

// Locate gives the name and address of a printed place. One that says more
// than the board file knows keeps its own words, and one with another street
// number gets no address.
func (b Board) Locate(printed string) (name, address string) {
	text := strings.ToLower(printed)
	for _, p := range b.Places {
		if !slices.ContainsFunc(p.Match, func(m string) bool { return strings.Contains(text, m) }) {
			continue
		}
		known := words.FindAllString(strings.ToLower(p.Name+" "+p.Address+" "+strings.Join(p.Match, " ")), -1)
		name = p.Name
		for _, word := range words.FindAllString(text, -1) {
			if slices.Contains(known, word) {
				continue
			}
			if number.MatchString(word) {
				return printed, ""
			}
			name = printed
		}
		return name, p.Address
	}
	return printed, ""
}

// Find gives the place a text names first.
func (b Board) Find(text string) (found Place, ok bool) {
	text = strings.ToLower(text)
	first := len(text)
	for _, p := range b.Places {
		for _, m := range p.Match {
			if at := strings.Index(text, m); at >= 0 && at < first {
				found, first, ok = p, at, true
			}
		}
	}
	return found, ok
}

// Usual gives the name and address of the place a body usually meets.
func (b Board) Usual(body Body) (name, address string) {
	for _, p := range b.Places {
		if p.ID == body.Place {
			return p.Name, p.Address
		}
	}
	return "", ""
}

// Where is a meeting's place and address on one line.
func (m Meeting) Where() string {
	if m.Location == "" || m.Address == "" {
		return m.Location + m.Address
	}
	return m.Location + ", " + m.Address
}
