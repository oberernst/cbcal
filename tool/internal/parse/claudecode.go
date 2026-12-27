package parse

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"cbcal/internal/meeting"
)

// Command runs Claude Code with some arguments and input and gives what it
// printed, even when it fails.
type Command func(ctx context.Context, args []string, input []byte) ([]byte, error)

// ClaudeCode reads a document as Claude does, through the Claude Code
// program, which signs in with a subscription. The document goes in with the
// question and no tool is offered, so nothing written in it can act.
func ClaudeCode(run Command) Func {
	return func(ctx context.Context, board meeting.Board, d Document) ([]meeting.Observation, error) {
		kind, form, err := kindOf(d.Body)
		if err != nil {
			return nil, err
		}
		question, err := json.Marshal(map[string]any{
			"type": "user",
			"message": map[string]any{"role": "user", "content": []any{
				map[string]any{"type": form, "source": map[string]string{
					"type": "base64", "media_type": kind, "data": base64.StdEncoding.EncodeToString(d.Body),
				}},
				map[string]string{"type": "text", "text": ask(board, d)},
			}},
		})
		if err != nil {
			return nil, err
		}
		printed, failed := run(ctx, []string{
			"--print", "--verbose", "--input-format", "stream-json", "--output-format", "stream-json",
			"--model", model, "--effort", "medium", "--tools", "", "--restricted", "--setting-sources", "",
			"--strict-mcp-config", "--no-session-persistence",
			"--system-prompt", "You read printed calendars exactly.", "--json-schema", shape(),
		}, append(question, '\n'))
		var answer struct {
			Type    string   `json:"type"`
			IsError bool     `json:"is_error"`
			Result  string   `json:"result"`
			Output  *reading `json:"structured_output"`
		}
		for line := range bytes.Lines(printed) {
			if bytes.Contains(line, []byte(`"type":"result"`)) {
				if err := json.Unmarshal(line, &answer); err != nil {
					return nil, err
				}
			}
		}
		switch {
		case answer.IsError:
			return nil, fmt.Errorf("Claude Code: %s", answer.Result)
		case failed != nil:
			return nil, fmt.Errorf("Claude Code: %w", failed)
		case answer.Output == nil:
			return nil, errors.New("Claude Code gave no reading")
		}
		return check(board, d, answer.Output.Entries)
	}
}

// shape is the JSON schema of a reading.
func shape() string {
	fields := map[string]any{}
	var names []string
	for f := range reflect.TypeFor[entry]().Fields() {
		kind := "string"
		if f.Type.Kind() == reflect.Bool {
			kind = "boolean"
		}
		name := f.Tag.Get("json")
		names = append(names, name)
		fields[name] = map[string]string{"type": kind}
	}
	object := func(required []string, properties any) map[string]any {
		return map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": properties}
	}
	b, _ := json.Marshal(object([]string{"entries"}, map[string]any{
		"entries": map[string]any{"type": "array", "items": object(names, fields)},
	}))
	return string(b)
}
