package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	gosync "sync"

	"cbcal/internal/identity"
	"cbcal/internal/parse"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// codePackage is what is installed where Claude Code is not.
const codePackage = "@anthropic-ai/claude-code@2.1.358"

// reader is how documents are read: by the Claude API where a federation rule
// or a key is set, and otherwise by Claude Code, which takes a subscription.
func reader() parse.Func {
	if rule := os.Getenv("ANTHROPIC_FEDERATION_RULE_ID"); rule != "" {
		c := anthropic.NewClient(option.WithFederationTokenProvider(
			func(ctx context.Context) (string, error) {
				return identity.FromEnv().IdentityToken(ctx, "https://api.anthropic.com")
			},
			option.FederationOptions{
				FederationRuleID: rule,
				OrganizationID:   os.Getenv("ANTHROPIC_ORGANIZATION_ID"),
				WorkspaceID:      os.Getenv("ANTHROPIC_WORKSPACE_ID"),
			}))
		return parse.Claude(&c)
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		c := anthropic.NewClient()
		return parse.Claude(&c)
	}
	return parse.ClaudeCode(claudeCode())
}

// claudeCode runs Claude Code, installing it the first time a document needs
// it. It is given its own sign-in and none of the job's.
func claudeCode() parse.Command {
	find := gosync.OnceValues(func() (string, error) {
		if path, err := exec.LookPath("claude"); err == nil {
			return path, nil
		}
		if os.Getenv("CLAUDE_CODE_OAUTH_TOKEN") == "" {
			return "", errors.New("no Claude sign-in: set CLAUDE_CODE_OAUTH_TOKEN, ANTHROPIC_API_KEY or a federation rule")
		}
		dir, err := os.MkdirTemp("", "claude-code-")
		if err != nil {
			return "", err
		}
		install := exec.Command("npm", "install", "--prefix", dir, "--no-audit", "--no-fund", "--loglevel=error", codePackage)
		install.Env = environment()
		if out, err := install.CombinedOutput(); err != nil {
			return "", fmt.Errorf("installing Claude Code: %w: %s", err, out)
		}
		return filepath.Join(dir, "node_modules", ".bin", "claude"), nil
	})
	return func(ctx context.Context, args []string, input []byte) ([]byte, error) {
		path, err := find()
		if err != nil {
			return nil, err
		}
		dir, err := os.MkdirTemp("", "reading-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir, cmd.Stdin = dir, bytes.NewReader(input)
		cmd.Env = environment()
		if token := os.Getenv("CLAUDE_CODE_OAUTH_TOKEN"); token != "" {
			cmd.Env = append(cmd.Env, "CLAUDE_CODE_OAUTH_TOKEN="+token)
		}
		return cmd.Output()
	}
}

func environment() []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "DISABLE_AUTOUPDATER=1"}
}
