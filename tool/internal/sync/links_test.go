package sync

import (
	"context"
	"slices"
	"testing"

	"cbcal/internal/parse"
)

func TestAPageThatNoLongerLinksItsDocumentsIsFailing(t *testing.T) {
	b, w, _, e := setup(t)
	e.Parsers["links"] = parse.LinksOnly
	b.Sources = b.Sources[:2]
	b.Sources[0].Parser = "links"
	held := e.Run(context.Background(), b, State{}, at)
	if len(held.Failing) != 0 || len(held.Meetings) != 2 {
		t.Fatalf("failing %v, meetings %+v", held.Failing, held.Meetings)
	}
	w[page] = "<html>A new design</html>"
	s := e.Run(context.Background(), b, held, at)
	if !slices.Equal(s.Failing, []string{page}) || len(s.Meetings) != 2 {
		t.Errorf("failing %v, meetings %+v", s.Failing, s.Meetings)
	}
}
