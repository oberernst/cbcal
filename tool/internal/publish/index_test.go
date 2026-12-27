package publish

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func TestTheIndexIsAMapOfEveryBoard(t *testing.T) {
	b := board(t)
	page := string(Index([]Covered{{Board: b, Meetings: meetings(), Checked: "2026-12-26"}}))
	found := regexp.MustCompile(`(?s)<script id="data" type="application/json">(.*?)</script>`).FindStringSubmatch(page)
	if found == nil {
		t.Fatal("the page has no data")
	}
	var data struct {
		Boards []struct {
			ID      string
			Covered *struct {
				Page, Feed, Phone string
				Streets           struct{ Streets [][]int }
				Meetings          []struct {
					Title, From, Status, Address string
					At                           []float64
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(found[1]), &data); err != nil {
		t.Fatal(err)
	}
	covered := 0
	for _, x := range data.Boards {
		if x.Covered == nil {
			continue
		}
		covered++
		if c := x.Covered; x.ID != "bronx-4" || c.Page != "bronx-4.html" || c.Feed != "bronx-4.ics" || c.Phone != b.Phone || len(c.Streets.Streets) == 0 || len(c.Meetings) != 3 {
			t.Errorf("%s is covered as %+v", x.ID, c)
		}
	}
	if len(data.Boards) != 59 || covered != 1 {
		t.Errorf("%d boards, %d covered", len(data.Boards), covered)
	}
	if !strings.Contains(page, `<noscript>`) || !strings.Contains(page, `<a href="bronx-4.html">Bronx Community Board 4</a>`) {
		t.Error("a reader without scripts has no way to a board")
	}
	if strings.Contains(page, "ZgotmplZ") {
		t.Error("the template refused something")
	}
}

func TestAMeetingIsPutWhereItsPlaceIs(t *testing.T) {
	ms := meetings()[:1]
	ms[0].Location, ms[0].Address = "The Bronx Museum", "1040 Grand Concourse, Bronx, NY 10456"
	page := string(Index([]Covered{{Board: board(t), Meetings: ms, Checked: "2026-12-26"}}))
	if !strings.Contains(page, `"at":[-73.919785,40.83106]`) || !strings.Contains(page, `"from":"2027-01-04T18:30:00-05:00"`) {
		t.Error("the meeting has no point or time")
	}
}

func TestTheIndexLeavesOutMeetingsOverWhenChecked(t *testing.T) {
	page := string(Index([]Covered{{Board: board(t), Meetings: meetings(), Checked: "2027-01-14"}}))
	if strings.Contains(page, "2027-01-04") || !strings.Contains(page, "2027-01-26") {
		t.Error("the wrong meetings are listed")
	}
}
