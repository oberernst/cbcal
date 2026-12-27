// Package meeting holds a board's configuration and the meetings read for it.
package meeting

import (
	"time"
)

// MonthsAhead is how far past the current month a calendar that never ends is
// read.
const MonthsAhead = 6

type Status string

const (
	Tentative Status = "tentative"
	Confirmed Status = "confirmed"
	Cancelled Status = "cancelled"
)

// Date is a calendar day as YYYY-MM-DD, which sorts as text.
type Date string

func DateOf(t time.Time) Date { return Date(t.Format(time.DateOnly)) }

func (d Date) Time() (time.Time, error) { return time.Parse(time.DateOnly, string(d)) }

// Month is the YYYY-MM a date falls in, or "" for a date never given.
func (d Date) Month() string {
	if len(d) < 7 {
		return ""
	}
	return string(d[:7])
}

// Observation is one meeting as one source gives it. Date is empty where the
// source names a meeting without its day, as a cancellation often does. Title
// is given only for a body with no name of its own, and Address only where the
// source has one apart from Location.
type Observation struct {
	Source   string `json:"source"`
	URL      string `json:"url,omitempty"`
	Body     string `json:"body"`
	Month    string `json:"month"`
	Date     Date   `json:"date,omitempty"`
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`
	Title    string `json:"title,omitempty"`
	Location string `json:"location,omitempty"`
	Address  string `json:"address,omitempty"`
	Note     string `json:"note,omitempty"`
	Status   Status `json:"status"`
	Problem  string `json:"problem,omitempty"`
}

// Meeting is what the sources add up to. ID holds from one reading to the
// next, a projection becoming a posted meeting included. Projected marks one
// no source has posted. Sequence counts its changes, the last at Updated.
type Meeting struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	Title     string    `json:"title"`
	Date      Date      `json:"date"`
	Start     string    `json:"start,omitempty"`
	End       string    `json:"end,omitempty"`
	Location  string    `json:"location,omitempty"`
	Address   string    `json:"address,omitempty"`
	Note      string    `json:"note,omitempty"`
	Status    Status    `json:"status"`
	Projected bool      `json:"projected,omitempty"`
	Problems  []string  `json:"problems,omitempty"`
	Sources   []string  `json:"sources,omitempty"`
	Sequence  int       `json:"sequence"`
	Updated   time.Time `json:"updated"`
}
