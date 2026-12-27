package sync

import (
	"context"
	"testing"

	"cbcal/internal/meeting"
	"cbcal/internal/parse"
)

func TestAMeetingLinksToThePageAndNotTheDataBehindIt(t *testing.T) {
	const data, page = "https://www.nyc.gov/assets/x/events.js", "https://www.nyc.gov/site/x/calendar.page"
	b := meeting.Board{ID: "x", Timezone: "America/New_York", Bodies: []meeting.Body{{ID: "g", Name: "General", Match: []string{"general"}}},
		Sources: []meeting.Source{{ID: "events", URL: data, Page: page, Parser: "p"}}}
	read := func(_ context.Context, _ meeting.Board, d parse.Document) ([]meeting.Observation, error) {
		return []meeting.Observation{{URL: d.URL, Body: "g", Date: "2027-01-05", Month: "2027-01", Status: meeting.Confirmed}}, nil
	}
	s := Engine{Web: web{data: "x"}, Parsers: map[string]parse.Func{"p": read}, Log: t.Logf}.Run(context.Background(), b, State{}, at)
	if len(s.Meetings) != 1 || len(s.Meetings[0].Sources) != 1 || s.Meetings[0].Sources[0] != page {
		t.Errorf("got %+v", s.Meetings)
	}
}
