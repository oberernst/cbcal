// Package citymap holds the map of the city's 59 community boards: the
// geometry make.py made and the page that draws it.
package citymap

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// Board is a community board as the map knows it. Posts is the kind of
// calendar it keeps.
type Board struct {
	ID            string   `json:"id"`
	CD            int      `json:"cd"`
	Borough       string   `json:"borough"`
	Number        int      `json:"number"`
	Name          string   `json:"name"`
	Neighborhoods []string `json:"neighborhoods"`
	URL           string   `json:"url"`
	Posts         string   `json:"posts"`
}

var (
	// City is the geometry of the districts and the water around them.
	//go:embed city.json
	City json.RawMessage
	//go:embed boards.json
	boards []byte
	//go:embed streets/*.json
	streets embed.FS
	//go:embed page.html
	Page string
	//go:embed page.css
	style string
	//go:embed core.js
	core string
	//go:embed map.js
	draw string
	//go:embed fonts/lettering.woff2
	lettering []byte
	//go:embed fonts/text.woff2
	text []byte
)

func Boards() []Board {
	var out []Board
	if err := json.Unmarshal(boards, &out); err != nil {
		panic(err)
	}
	return out
}

// Streets is a board's street grid, or nil for one not on the map.
func Streets(id string) json.RawMessage {
	b, err := streets.ReadFile("streets/" + id + ".json")
	if err != nil {
		return nil
	}
	return b
}

func Script() string { return core + draw }

func Style() string {
	return strings.NewReplacer(
		"LETTERING", base64.StdEncoding.EncodeToString(lettering),
		"TEXT", base64.StdEncoding.EncodeToString(text),
	).Replace(style)
}
