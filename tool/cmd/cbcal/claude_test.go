package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestClaudeCodeSeesOnlyItsOwnSignIn(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/claude", []byte("#!/bin/sh\n/usr/bin/env\ncat\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "sub")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "secret")
	t.Setenv("GH_TOKEN", "secret")
	out, err := claudeCode()(context.Background(), nil, []byte("question"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); strings.Contains(got, "secret") || !strings.Contains(got, "CLAUDE_CODE_OAUTH_TOKEN=sub") || !strings.Contains(got, "question") {
		t.Errorf("got %s", got)
	}
}

func TestNothingIsInstalledWithNoSignIn(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	if _, err := claudeCode()(context.Background(), nil, nil); err == nil || !strings.Contains(err.Error(), "CLAUDE_CODE_OAUTH_TOKEN") {
		t.Errorf("got %v", err)
	}
}
