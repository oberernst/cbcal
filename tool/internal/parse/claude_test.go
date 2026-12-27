package parse

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cbcal/internal/meeting"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

func answering(t *testing.T, stop, answer string) (*anthropic.Client, *string) {
	t.Helper()
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked = string(b)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-6", "stop_reason": stop,
			"content": []any{map[string]any{"type": "text", "text": answer}}, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	t.Cleanup(srv.Close)
	c := anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0))
	return &c, &asked
}

const november = `{"entries":[
{"date":"2026-11-02","weekday":"Monday","title":"HOUSING & LAND USE COMMITTEE MEETING","start":"18:30","end":"20:00","location":"BronxCare, 1650 Grand Concourse, Murray Cohen Auditorium","note":"","cancelled":false},
{"date":"2026-11-11","weekday":"Wednesday","title":"PARKS COMMITTEE MEETING","start":"19:00","end":"20:30","location":"BronxCare","note":"","cancelled":true},
{"date":"2026-11-11","weekday":"Wednesday","title":"VETERANS DAY OFFICE CLOSED","start":"","end":"","location":"","note":"","cancelled":false},
{"date":"2026-11-18","weekday":"Wednesday","title":"DISTRICT SERVICE CABINET MEETING","start":"10:00","end":"","location":"","note":"Invite only","cancelled":false},
{"date":"2026-11-24","weekday":"Monday","title":"GENERAL BOARD MEETING","start":"18:00","end":"9pm","location":"The Bronx Museum","note":"","cancelled":false}]}`

func TestClaudeReadsADocument(t *testing.T) {
	c, asked := answering(t, "end_turn", november)
	got, err := Claude(c)(context.Background(), bronx4(t), load(t, "bronx-4-2026-11.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d meetings, want 3: %+v", len(got), got)
	}
	if got[0].Date != "2026-11-02" || got[0].Start != "18:30" || got[0].Body != "housing" || got[0].Problem != "" {
		t.Errorf("housing: %+v", got[0])
	}
	if got[1].Status != meeting.Cancelled || got[1].Date != "2026-11-11" {
		t.Errorf("parks: %+v", got[1])
	}
	if !strings.Contains(got[2].Problem, "Monday") || got[2].End != "" {
		t.Errorf("a wrong weekday and an unreadable time passed: %+v", got[2])
	}
	for _, want := range []string{`"application/pdf"`, `"json_schema"`, `"claude-opus-5-6"`} {
		if !strings.Contains(*asked, want) {
			t.Errorf("the request lacks %s", want)
		}
	}
}

func TestClaudeRefusesAnAnswerThatIsNotAReading(t *testing.T) {
	for name, c := range map[string]struct{ stop, answer string }{
		"refusal":        {"refusal", ""},
		"cut off":        {"max_tokens", november},
		"schema failure": {"schema_enforcement_failed", november},
		"no meetings":    {"end_turn", `{"entries":[]}`},
		"wrong year":     {"end_turn", strings.ReplaceAll(november, "2026", "2016")},
	} {
		client, _ := answering(t, c.stop, c.answer)
		if got, err := Claude(client)(context.Background(), bronx4(t), load(t, "bronx-4-2026-11.pdf")); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

func TestClaudeIsNotAskedAboutAPageThatIsNotADocument(t *testing.T) {
	c, asked := answering(t, "end_turn", november)
	d := Document{Body: []byte("<html>Access Denied</html>"), Fetched: fetched}
	if _, err := Claude(c)(context.Background(), bronx4(t), d); err == nil || *asked != "" {
		t.Errorf("err %v, asked %q", err, *asked)
	}
}

func TestADocumentIsReadByTheRulesOfAnyPosting(t *testing.T) {
	c, _ := answering(t, "end_turn", `{"entries":[
{"date":"2026-12-17","weekday":"Thursday","title":"Public Hearing: Aqueduct Walk","start":"17:00","end":"","location":"TBA","note":"","cancelled":false},
{"date":"2026-12-16","weekday":"Wednesday","title":"Youth Committee","start":"18:00","end":"","location":"St. Mary's Church, 347 Davis Avenue, Staten Island, NY 10310","note":"A guest (Click here)","cancelled":false},
{"date":"2026-12-10","weekday":"Thursday","title":"Budget Committee","start":"18:00","end":"","location":"Zoom","note":"Committee Meeting.","cancelled":false}]}`)
	got, err := Claude(c)(context.Background(), boardFile(t, "bronx-5"), load(t, "bronx-4-2026-11.pdf"))
	if err != nil || len(got) != 3 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Title != "Public Hearing: Aqueduct Walk" || got[0].Location != "" {
		t.Errorf("hearing: %+v", got[0])
	}
	if got[1].Address != "347 Davis Avenue, Staten Island, NY 10310" || got[1].Location != "St. Mary's Church" || got[1].Note != "A guest" || got[1].Title != "" {
		t.Errorf("youth: %+v", got[1])
	}
	if got[2].Location != online || got[2].Note != "" {
		t.Errorf("budget: %+v", got[2])
	}
}

func TestOnlySoManyDocumentsAreReadAtOnce(t *testing.T) {
	var now, most atomic.Int32
	read := AtMost(2, func(context.Context, meeting.Board, Document) ([]meeting.Observation, error) {
		most.Store(max(most.Load(), now.Add(1)))
		time.Sleep(5 * time.Millisecond)
		now.Add(-1)
		return nil, nil
	})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { read(context.Background(), meeting.Board{}, Document{}) })
	}
	wg.Wait()
	if most.Load() != 2 {
		t.Errorf("%d at once", most.Load())
	}
}
