package parse

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"cbcal/internal/meeting"
)

func TestClaudeCodeReadsADocumentWithNoTools(t *testing.T) {
	var args []string
	var asked string
	run := func(_ context.Context, a []string, in []byte) ([]byte, error) {
		args, asked = a, string(in)
		return []byte(`{"type":"system","subtype":"init"}` + "\n" + `{"type":"result","is_error":false,"structured_output":` + strings.ReplaceAll(november, "\n", "") + "}\n"), nil
	}
	got, err := ClaudeCode(run)(context.Background(), bronx4(t), load(t, "bronx-4-2026-11.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[1].Body != "parks" || got[1].Status != meeting.Cancelled {
		t.Errorf("got %+v", got)
	}
	if at := slices.Index(args, "--tools"); at < 0 || args[at+1] != "" {
		t.Errorf("a document could reach a tool: %q", args)
	}
	if at := slices.Index(args, "--json-schema"); at < 0 || !strings.Contains(args[at+1], `"cancelled":{"type":"boolean"}`) {
		t.Errorf("asked for no shape: %q", args)
	}
	if !strings.Contains(asked, `"application/pdf"`) || strings.Count(asked, "\n") != 1 {
		t.Error("the document was not sent as one line of input")
	}
}

func TestClaudeCodeRefusesAnAnswerThatIsNotAReading(t *testing.T) {
	for name, c := range map[string]struct {
		out string
		err error
	}{
		"signed out": {`{"type":"result","is_error":true,"result":"Not logged in"}`, errors.New("exit status 1")},
		"no shape":   {`{"type":"result","is_error":false,"result":"Here is the calendar"}`, nil},
		"nothing":    {"", nil},
	} {
		run := func(context.Context, []string, []byte) ([]byte, error) { return []byte(c.out), c.err }
		got, err := ClaudeCode(run)(context.Background(), bronx4(t), load(t, "bronx-4-2026-11.pdf"))
		if err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
		if name == "signed out" && !strings.Contains(err.Error(), "Not logged in") {
			t.Errorf("the reason is lost: %v", err)
		}
	}
}
