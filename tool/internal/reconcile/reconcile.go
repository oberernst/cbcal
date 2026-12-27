// Package reconcile adds up what a board's sources say into its meetings.
package reconcile

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"cbcal/internal/meeting"
	"cbcal/internal/parse"
)

type slot struct {
	date meeting.Date
	seen []meeting.Observation
	said []string
}

// Merge gives the board's meetings from what its sources say now and what was
// held before. Observations come in the order their sources are trusted: the
// first to give a day, time or place is believed, and one that gives another
// day is recorded as a problem. A cancellation is believed from any source.
//
// A posted meeting missing from a month still posted is doubted, not
// cancelled. A month no source covers any longer stays as it was.
func Merge(board meeting.Board, held []meeting.Meeting, seen []meeting.Observation, now time.Time) []meeting.Meeting {
	zone, err := time.LoadLocation(board.Timezone)
	if err != nil {
		zone = time.UTC
	}
	today := meeting.DateOf(now.In(zone))
	posted := map[string]bool{}
	for _, o := range seen {
		if o.Source != parse.PatternSource {
			posted[o.Month] = true
		}
	}
	type group struct{ body, month string }
	groups := map[group][]meeting.Observation{}
	for _, o := range seen {
		if o.Source == parse.PatternSource && posted[o.Month] {
			continue
		}
		k := group{o.Body, o.Month}
		groups[k] = append(groups[k], o)
	}
	before := map[group][]meeting.Meeting{}
	for _, m := range held {
		k := group{m.Body, m.Date.Month()}
		before[k] = append(before[k], m)
	}

	var out []meeting.Meeting
	for _, body := range board.Bodies {
		months := map[string]bool{}
		for k := range groups {
			if k.body == body.ID {
				months[k.month] = true
			}
		}
		for k := range before {
			if k.body == body.ID {
				months[k.month] = true
			}
		}
		for month := range months {
			k := group{body.ID, month}
			slots := arrange(body, month, groups[k])
			old := before[k]
			ids := identify(board.ID, k.body, month, slots, old)
			for i, s := range slots {
				m := settle(board, body, s)
				m.ID = ids[i]
				out = append(out, stamp(m, old, now))
			}
			for _, m := range old {
				if m.Projected || slices.Contains(ids, m.ID) {
					continue
				}
				if posted[month] && m.Date >= today && m.Status != meeting.Cancelled {
					m.Status = meeting.Tentative
					m.Problems = []string{"No longer listed by the board, which has not said it is cancelled"}
				}
				out = append(out, stamp(m, old, now))
			}
		}
	}
	slices.SortFunc(out, func(a, b meeting.Meeting) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.Start, b.Start), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// arrange sorts a body's observations of one month into separate meetings.
func arrange(body meeting.Body, month string, seen []meeting.Observation) []slot {
	dates := map[string][]meeting.Date{}
	for _, o := range seen {
		if o.Date != "" {
			dates[o.Source] = append(dates[o.Source], o.Date)
		}
	}
	var slots []slot
	for _, o := range seen {
		if o.Date == "" {
			continue
		}
		at := slices.IndexFunc(slots, func(s slot) bool { return s.date == o.Date && s.seen[0].Title == o.Title })
		if at < 0 && body.Name != "" && len(slots) == 1 && len(dates[o.Source]) == 1 && slots[0].seen[0].Source != o.Source {
			at = 0
			slots[0].said = append(slots[0].said, fmt.Sprintf("Sources disagree on the day: another gives %s", o.Date))
		}
		if at < 0 {
			slots = append(slots, slot{date: o.Date})
			at = len(slots) - 1
		}
		slots[at].seen = append(slots[at].seen, o)
	}
	for _, o := range seen {
		if o.Date != "" {
			continue
		}
		switch len(slots) {
		case 0:
			rule, err := meeting.ParseRule(body.Rule)
			first, bad := time.Parse("2006-01", month)
			if err != nil || bad != nil {
				continue
			}
			slots = append(slots, slot{date: rule.In(first.Year(), first.Month()), seen: []meeting.Observation{o}})
		case 1:
			slots[0].seen = append(slots[0].seen, o)
		default:
			for i := range slots {
				slots[i].said = append(slots[i].said, "One of this month's meetings is cancelled; the board does not say which")
			}
		}
	}
	slices.SortFunc(slots, func(a, b slot) int { return cmp.Compare(a.date, b.date) })
	return slots
}

func settle(board meeting.Board, body meeting.Body, s slot) meeting.Meeting {
	m := meeting.Meeting{Body: body.ID, Title: cmp.Or(body.Name, s.seen[0].Title), Date: s.date, Status: meeting.Confirmed, Projected: true, Problems: s.said}
	for _, o := range s.seen {
		m.Start = cmp.Or(m.Start, o.Start)
		m.End = cmp.Or(m.End, o.End)
		if m.Location == "" {
			m.Location, m.Address = o.Location, o.Address
		}
		m.Note = cmp.Or(m.Note, o.Note)
		if o.Status == meeting.Cancelled || m.Status == meeting.Confirmed {
			m.Status = o.Status
		}
		if o.Source != parse.PatternSource {
			m.Projected = false
		}
		if o.Problem != "" && !slices.Contains(m.Problems, o.Problem) {
			m.Problems = append(m.Problems, o.Problem)
		}
		if o.URL != "" && !slices.Contains(m.Sources, o.URL) {
			m.Sources = append(m.Sources, o.URL)
		}
	}
	var assumed []string
	if m.Start == "" && body.Start != "" {
		m.Start, m.End = body.Start, body.End
		assumed = append(assumed, "time")
	}
	if m.Location != "" {
		if m.Address == "" {
			m.Location, m.Address = board.Locate(m.Location)
		}
	} else if m.Location, m.Address = board.Usual(body); m.Location != "" && !m.Projected {
		assumed = append(assumed, "place")
	}
	if len(assumed) > 0 && m.Status != meeting.Cancelled {
		so := "this is its usual one"
		if len(assumed) > 1 {
			so = "these are the usual ones"
		}
		m.Problems = append(m.Problems, fmt.Sprintf("The board has not posted a %s, so %s", strings.Join(assumed, " or "), so))
	}
	return m
}

// identify gives each slot the ID of the held meeting on its day, then of
// those left over in order of day, then one not used that month. Two meetings
// on one day are told apart by title.
func identify(board, body, month string, slots []slot, old []meeting.Meeting) []string {
	ids := make([]string, len(slots))
	left := slices.Clone(old)
	slices.SortFunc(left, func(a, b meeting.Meeting) int { return cmp.Compare(a.Date, b.Date) })
	keep := func(same func(slot, meeting.Meeting) bool) {
		for i, s := range slots {
			if ids[i] != "" {
				continue
			}
			if at := slices.IndexFunc(left, func(m meeting.Meeting) bool { return same(s, m) }); at >= 0 {
				ids[i] = left[at].ID
				left = slices.Delete(left, at, at+1)
			}
		}
	}
	keep(func(s slot, m meeting.Meeting) bool { return m.Date == s.date && m.Title == s.seen[0].Title })
	keep(func(s slot, m meeting.Meeting) bool { return m.Date == s.date })
	for i := range slots {
		if ids[i] == "" && len(left) > 0 {
			ids[i] = left[0].ID
			left = left[1:]
		}
	}
	for i := range slots {
		for n := 1; ids[i] == ""; n++ {
			id := fmt.Sprintf("%s-%s-%s-%d", board, body, month, n)
			if !slices.Contains(ids, id) && !slices.ContainsFunc(old, func(m meeting.Meeting) bool { return m.ID == id }) {
				ids[i] = id
			}
		}
	}
	return ids
}

func stamp(m meeting.Meeting, old []meeting.Meeting, now time.Time) meeting.Meeting {
	m.Sequence, m.Updated = 0, now.UTC().Truncate(time.Second)
	for _, was := range old {
		if was.ID != m.ID {
			continue
		}
		m.Sequence, m.Updated = was.Sequence, was.Updated
		if !reflect.DeepEqual(m, was) {
			m.Sequence++
			m.Updated = now.UTC().Truncate(time.Second)
		}
	}
	return m
}
