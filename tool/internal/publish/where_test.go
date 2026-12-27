package publish

import (
	"strings"
	"testing"

	"cbcal/internal/meeting"
)

func TestEveryFormGivesTheAddress(t *testing.T) {
	b := board(t)
	ms := []meeting.Meeting{{ID: "x", Body: "general", Title: "General Board Meeting", Date: "2027-01-26", Start: "18:00", End: "21:00",
		Location: "The Bronx Museum", Address: "1040 Grand Concourse, Bronx, NY 10456", Status: meeting.Confirmed, Updated: updated}}
	site := string(Site(b, ms, nil, "2026-12-26"))
	for form, c := range map[string][2]string{
		"ics":       {strings.ReplaceAll(string(ICS(b, ms)), "\r\n ", ""), `LOCATION:The Bronx Museum\, 1040 Grand Concourse\, Bronx\, NY 10456`},
		"json":      {string(JSON(b, ms)), `"address": "1040 Grand Concourse, Bronx, NY 10456"`},
		"atom":      {string(Atom(b, ms)), "The Bronx Museum, 1040 Grand Concourse, Bronx, NY 10456"},
		"google":    {wanted(b, ms)[0].Location, "The Bronx Museum, 1040 Grand Concourse, Bronx, NY 10456"},
		"page":      {site, ">1040 Grand Concourse, Bronx, NY 10456</a>"},
		"map link":  {site, "https://www.google.com/maps/search/?api=1&amp;query=1040&#43;Grand&#43;Concourse"},
		"page data": {site, `"address":"1040 Grand Concourse, Bronx, NY 10456","name":"The Bronx Museum"`},
	} {
		if !strings.Contains(c[0], c[1]) {
			t.Errorf("%s lacks %q", form, c[1])
		}
	}
}

func TestEveryFormSaysAPlaceIsNotPosted(t *testing.T) {
	b := board(t)
	m := meeting.Meeting{ID: "x", Body: "general", Title: "General Board Meeting", Date: "2027-01-26", Status: meeting.Confirmed, Updated: updated}
	if got := Description(b, m); !strings.Contains(got, "Place not posted") {
		t.Errorf("the description is %q", got)
	}
	if got := string(Site(b, []meeting.Meeting{m}, nil, "2026-12-26")); !strings.Contains(got, "Place not posted") {
		t.Error("the page does not say so")
	}
	m.Status = meeting.Cancelled
	if got := Description(b, m); strings.Contains(got, "Place not posted") {
		t.Errorf("a cancelled meeting's description is %q", got)
	}
}

func TestAnEndTheBoardDidNotPostIsNotGivenAsOne(t *testing.T) {
	b := board(t)
	m := meeting.Meeting{ID: "x", Body: "general", Title: "General Board Meeting", Date: "2027-01-26", Start: "18:00", Location: "The Bronx Museum", Status: meeting.Confirmed, Updated: updated}
	site := string(Site(b, []meeting.Meeting{m}, nil, "2026-12-26"))
	index := string(Index([]Covered{{Board: b, Meetings: []meeting.Meeting{m}, Checked: "2026-12-26"}}))
	for form, text := range map[string]string{"page": site, "map": index} {
		if !strings.Contains(text, "6:00 PM") && form == "page" || strings.Contains(text, "7:30 PM") || strings.Contains(text, `"endDate"`) {
			t.Errorf("the %s gives an end", form)
		}
	}
	if !strings.Contains(index, `"until":"unposted"`) {
		t.Error("the map is not told that the end is a guess")
	}
	const says = "End time not posted"
	if got := Description(b, m); !strings.Contains(got, says) {
		t.Errorf("the description is %q", got)
	}
	m.End = "21:00"
	if got := Description(b, m); strings.Contains(got, says) {
		t.Errorf("with an end, the description is %q", got)
	}
}
