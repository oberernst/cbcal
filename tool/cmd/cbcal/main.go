// Command cbcal reads community boards' calendars and publishes them.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	gosync "sync"
	"time"
	_ "time/tzdata"

	"cbcal/internal/fetch"
	"cbcal/internal/identity"
	"cbcal/internal/meeting"
	"cbcal/internal/parse"
	"cbcal/internal/publish"
	"cbcal/internal/sync"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

func main() {
	boards := flag.String("boards", "boards", "folder of board files")
	data := flag.String("data", "data", "folder the state is kept in")
	site := flag.String("site", "site", "folder to write the site to")
	flag.Parse()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	if err := run(ctx, *boards, *data, *site); err != nil {
		fmt.Fprintf(os.Stderr, "::error::%v\n", err)
		os.Exit(1)
	}
}

type outcome struct {
	board   meeting.Board
	state   sync.State
	message string
	failed  bool
	err     error
}

func run(ctx context.Context, boards, data, site string) error {
	paths, err := filepath.Glob(filepath.Join(boards, "*.json"))
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("no board files in %s", boards)
	}
	engine := sync.Engine{
		Web: fetch.New(),
		Parsers: map[string]parse.Func{
			"html-datelist":     parse.DateList,
			"ics":               parse.ICS,
			"tribe":             parse.Tribe,
			"nyc-calevents":     parse.CalEvents,
			parse.PatternSource: parse.Pattern,
			"claude-document":   parse.Claude(claude()),
		},
		Log: func(format string, args ...any) { fmt.Println(warning(fmt.Sprintf(format, args...))) },
	}
	outcomes := make([]outcome, len(paths))
	var wg gosync.WaitGroup
	for i, path := range paths {
		wg.Go(func() { outcomes[i] = one(ctx, engine, path, data, time.Now()) })
	}
	wg.Wait()

	var messages []string
	failed := false
	files := map[string][]byte{}
	for _, o := range outcomes {
		if o.err != nil {
			return o.err
		}
		if o.message != "" {
			messages = append(messages, o.message)
		}
		failed = failed || o.failed
		if slices.Contains(o.board.Publish, "ics") {
			files[o.board.ID+".ics"] = publish.ICS(o.board, o.state.Meetings)
		}
		if slices.Contains(o.board.Publish, "atom") {
			files[o.board.ID+".atom"] = publish.Atom(o.board, o.state.Meetings)
		}
		if slices.Contains(o.board.Publish, "json") {
			files[o.board.ID+".json"] = publish.JSON(o.board, o.state.Meetings)
		}
		if slices.Contains(o.board.Publish, "site") {
			page := publish.Site(o.board, o.state.Meetings, o.state.Failing, o.state.Checked)
			files[o.board.ID+".html"] = page
			if len(outcomes) == 1 {
				files["index.html"] = page
			}
		}
	}
	if len(outcomes) > 1 {
		files["index.html"] = index(outcomes)
	}
	if err := os.MkdirAll(site, 0o755); err != nil {
		return err
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(site, name), content, 0o644); err != nil {
			return err
		}
	}
	return output(len(messages) > 0, failed, strings.Join(messages, "\n\n"))
}

// one brings a board up to date. It reports a failure only on a run that
// changes the state: the first to meet it, then one a day while it lasts.
func one(ctx context.Context, engine sync.Engine, path, data string, at time.Time) (o outcome) {
	if o.board, o.err = meeting.LoadBoard(path); o.err != nil {
		return o
	}
	file := filepath.Join(data, o.board.ID+".json")
	var held sync.State
	saved, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		o.err = err
		return o
	}
	if err == nil {
		if o.err = json.Unmarshal(saved, &held); o.err != nil {
			o.err = fmt.Errorf("%s: %w", file, o.err)
			return o
		}
	}
	o.state = engine.Run(ctx, o.board, held, at)
	if slices.Contains(o.board.Publish, "google") && o.board.GoogleCalendar != "" {
		if hash := publish.GoogleHash(o.board, o.state.Meetings); hash != held.Google {
			if err := (publish.Google{Token: googleToken}).Publish(ctx, o.board, o.state.Meetings); err != nil {
				engine.Log("%s: google: %v", o.board.ID, err)
				o.state.Unpublished = true
			} else {
				o.state.Google = hash
			}
		}
	}
	now, err := json.MarshalIndent(o.state, "", " ")
	if err != nil {
		o.err = err
		return o
	}
	now = append(now, '\n')
	if bytes.Equal(now, saved) {
		return o
	}
	o.message = message(o.board.ID, held, o.state)
	o.failed = len(o.state.Failing) > 0 || o.state.Unpublished
	if o.err = os.MkdirAll(data, 0o755); o.err == nil {
		o.err = os.WriteFile(file, now, 0o644)
	}
	return o
}

// message says what changed, for the history of the state file.
func message(id string, held, now sync.State) string {
	was := map[string]meeting.Meeting{}
	for _, m := range held.Meetings {
		was[m.ID] = m
	}
	var changes []string
	for _, m := range now.Meetings {
		before, there := was[m.ID]
		delete(was, m.ID)
		is := fmt.Sprintf("%s %s", m.Date, m.Status)
		switch {
		case !there:
			changes = append(changes, fmt.Sprintf("%s: %s", m.Title, is))
		case before.Sequence != m.Sequence:
			changes = append(changes, fmt.Sprintf("%s: %s %s -> %s", m.Title, before.Date, before.Status, is))
		}
	}
	for _, m := range held.Meetings {
		if _, gone := was[m.ID]; gone {
			changes = append(changes, fmt.Sprintf("%s: %s dropped", m.Title, m.Date))
		}
	}
	if len(changes) == 0 {
		return fmt.Sprintf("Check %s on %s", id, now.Checked)
	}
	return fmt.Sprintf("Update %s: %d meetings\n\n%s", id, len(changes), strings.Join(changes, "\n"))
}

func index(outcomes []outcome) []byte {
	var boards []meeting.Board
	for _, o := range outcomes {
		boards = append(boards, o.board)
	}
	return publish.Index(boards)
}

// warning is a line GitHub shows as an annotation. It ends at a newline.
func warning(text string) string { return "::warning::" + strings.Join(strings.Fields(text), " ") }

// output hands the result to the workflow's later steps.
func output(changed, failed bool, message string) error {
	fmt.Printf("changed=%t failed=%t\n%s\n", changed, failed, message)
	path := os.Getenv("GITHUB_OUTPUT")
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "changed=%t\nfailed=%t\n", changed, failed)
	if err == nil && message != "" {
		err = os.WriteFile(filepath.Join(os.Getenv("RUNNER_TEMP"), "message"), []byte(message+"\n"), 0o644)
	}
	return err
}

// claude signs in with the job's own identity where a federation rule is
// set, and otherwise with whatever the environment holds.
func claude() *anthropic.Client {
	var options []option.RequestOption
	if rule := os.Getenv("ANTHROPIC_FEDERATION_RULE_ID"); rule != "" {
		options = append(options, option.WithFederationTokenProvider(
			func(ctx context.Context) (string, error) {
				return identity.FromEnv().IdentityToken(ctx, "https://api.anthropic.com")
			},
			option.FederationOptions{
				FederationRuleID: rule,
				OrganizationID:   os.Getenv("ANTHROPIC_ORGANIZATION_ID"),
				WorkspaceID:      os.Getenv("ANTHROPIC_WORKSPACE_ID"),
			}))
	}
	c := anthropic.NewClient(options...)
	return &c
}

func googleToken(ctx context.Context) (string, error) {
	if token := os.Getenv("GOOGLE_ACCESS_TOKEN"); token != "" {
		return token, nil
	}
	return identity.Google{
		GitHub: identity.FromEnv(), Provider: os.Getenv("GOOGLE_WORKLOAD_PROVIDER"), Account: os.Getenv("GOOGLE_SERVICE_ACCOUNT"),
	}.AccessToken(ctx)
}
