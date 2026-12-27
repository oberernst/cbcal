package parse

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"slices"
	"time"

	"cbcal/internal/meeting"
)

// CSV reads the table some nyc.gov calendars are drawn from, whose columns
// are date, start, end, name, about and location.
func CSV(_ context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
	from, _, err := since(board, d)
	if err != nil {
		return nil, err
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(d.Body, []byte("\ufeff"))))
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	columns := []string{"date", "start", "end", "name", "about", "location"}
	if len(rows) == 0 || !slices.Equal(rows[0], columns) {
		return nil, errors.New("not the table of a calendar")
	}
	var found []meeting.Observation
	for _, row := range rows[1:] {
		if len(row) != len(columns) {
			continue
		}
		date, err := time.Parse("1/2/2006", plain(row[0]))
		if err != nil || meeting.DateOf(date) < from {
			continue
		}
		p := posting{url: d.URL, title: row[3], about: row[4], date: meeting.DateOf(date)}
		p.start, _ = times(row[1])
		p.end, _ = times(row[2])
		p.location, p.address = printed(board, plain(row[5]))
		if o, ok := p.observe(board); ok {
			found = append(found, o)
		}
	}
	return found, nil
}
