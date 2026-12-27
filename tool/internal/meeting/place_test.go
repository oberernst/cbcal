package meeting

import (
	"os"
	"strings"
	"testing"
)

func TestAPrintedPlaceIsGivenItsAddress(t *testing.T) {
	b, err := LoadBoard("../../../boards/bronx-4.json")
	if err != nil {
		t.Fatal(err)
	}
	const care, museum = "1650 Grand Concourse, Bronx, NY 10457", "1040 Grand Concourse, Bronx, NY 10456"
	for printed, want := range map[string][2]string{
		"BronxCare- 1650 Grand Concourse Murray Cohen Auditorium":  {"BronxCare, Murray Cohen Auditorium", care},
		"BronxCare- 1650 Grand Concourse, Murray Cohen Auditorium": {"BronxCare, Murray Cohen Auditorium", care},
		"The Bronx Museum –1040 Grand Concourse & E. 165 Street":   {"The Bronx Museum", museum},
		"The Bronx Museum":                                         {"The Bronx Museum", museum},
		"The Bronx Museum and on Zoom":                             {"The Bronx Museum and on Zoom", museum},
		"BronxCare, 1650 Grand Concourse, Cafeteria":               {"BronxCare, 1650 Grand Concourse, Cafeteria", care},
		"The Bronx Museum annex, 1100 Grand Concourse":             {"The Bronx Museum annex, 1100 Grand Concourse", ""},
		"Bronx Supreme Court, 851 Grand Concourse":                 {"Bronx Supreme Court, 851 Grand Concourse", ""},
		"The Bronx Museum, 1040 Grand Conc., Bronx, NY 10456, USA": {"The Bronx Museum, 1040 Grand Conc., Bronx, NY 10456, USA", museum},
		"": {"", ""},
	} {
		if name, address := b.Locate(printed); name != want[0] || address != want[1] {
			t.Errorf("%q is %q at %q, want %q", printed, name, address, want)
		}
	}
}

func TestABodyMeetsAtAPlaceTheBoardFileHas(t *testing.T) {
	path := t.TempDir() + "/x.json"
	if err := os.WriteFile(path, []byte(`{"id":"x","timezone":"America/New_York","bodies":[{"id":"g","place":"nowhere"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBoard(path); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Errorf("got %v", err)
	}
}

func TestWhereIsAnAddressAMapFinds(t *testing.T) {
	for want, m := range map[string]Meeting{
		"The Bronx Museum, 1040 Grand Concourse, Bronx, NY 10456": {Location: "The Bronx Museum", Address: "1040 Grand Concourse, Bronx, NY 10456"},
		"On Zoom": {Location: "On Zoom"},
		"":        {},
	} {
		if got := m.Where(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestAShortenedStreetSaysNothingMore(t *testing.T) {
	b := Board{Places: []Place{{Name: "Bronx CB1 Office", Address: "3024 Third Avenue, Bronx, NY 10455", Match: []string{"3024 third"}},
		{Name: "Library", Address: "234 East 149th Street, Bronx, NY 10451", Match: []string{"234 e"}}}}
	for printed, want := range map[string]string{"CB1 Office, 3024 Third Ave, Bronx, NY 10455": "Bronx CB1 Office", "234 E. 149 St.": "Library"} {
		if name, address := b.Locate(printed); name != want || address == "" {
			t.Errorf("%q is %q at %q", printed, name, address)
		}
	}
}
