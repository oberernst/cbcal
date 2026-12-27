package citymap

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEveryBoardIsOnTheMap(t *testing.T) {
	var city struct {
		Districts []struct{ CD int }
	}
	if err := json.Unmarshal(City, &city); err != nil {
		t.Fatal(err)
	}
	drawn := map[int]bool{}
	for _, d := range city.Districts {
		drawn[d.CD] = true
	}
	count, ids := map[string]int{}, map[string]bool{}
	for _, b := range Boards() {
		count[b.Borough]++
		ids[b.ID] = true
		if !drawn[b.CD] || b.Name == "" || len(b.Neighborhoods) == 0 || !strings.HasPrefix(b.URL, "http") || b.Posts == "" {
			t.Errorf("%s is not whole: %+v", b.ID, b)
		}
		var roads struct{ Streets, Highways [][]int }
		if err := json.Unmarshal(Streets(b.ID), &roads); err != nil || len(roads.Streets) < 20 {
			t.Errorf("%s has %d streets: %v", b.ID, len(roads.Streets), err)
		}
	}
	for borough, want := range map[string]int{"Manhattan": 12, "Bronx": 12, "Brooklyn": 18, "Queens": 14, "Staten Island": 3} {
		if count[borough] != want {
			t.Errorf("%s has %d boards, want %d", borough, count[borough], want)
		}
	}
	if len(ids) != 59 {
		t.Errorf("%d IDs, want 59", len(ids))
	}
}

func TestABoardNotOnTheMapHasNoStreets(t *testing.T) {
	if got := Streets("../city"); got != nil {
		t.Errorf("got %.40s", got)
	}
}
