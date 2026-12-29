package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"aside/internal/core/card"
	"aside/internal/core/coretest"
	"aside/internal/core/engine"
	"aside/internal/core/maker"
	"aside/internal/setup"
)

type result struct {
	code     int
	out, err string
}

func run(a App, args ...string) result {
	var out, errs bytes.Buffer
	a.Stdout, a.Stderr = &out, &errs
	if a.Stdin == nil {
		a.Stdin = strings.NewReader("")
	}
	code := a.Run(args)
	return result{code, out.String(), errs.String()}
}

// shortFolder is needed because the path of a socket may not be long.
func shortFolder(t *testing.T) string {
	t.Helper()
	folder, err := os.MkdirTemp("", "aside")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(folder) })
	return folder
}

// withEngine runs an engine that already holds two cards of today.
func withEngine(t *testing.T) App {
	t.Helper()
	return withLimits(t, engine.Settings{CardsPerDay: 10, TriesPerDay: 30})
}

func withLimits(t *testing.T, limits engine.Settings) App {
	t.Helper()
	home := shortFolder(t)
	store := coretest.OpenStore(t, home)
	for _, topic := range []string{"ALOHAnet", "Bloom filter"} {
		if _, _, err := store.Claim(coretest.CardOn(topic), time.Now(), 10); err != nil {
			t.Fatal(err)
		}
	}
	noCards := func(context.Context, maker.Task, time.Time) (card.Card, error) {
		return card.Card{}, errors.New("none")
	}
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() {
		ended <- engine.New(store, limits, noCards).Serve(ctx, home, time.Minute)
	}()
	t.Cleanup(func() { stop(); <-ended })
	client := engine.SocketClient(home)
	for range 100 {
		if answer, err := client.Get("http://aside/health"); err == nil {
			answer.Body.Close()
			return App{Home: home, Version: "test"}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the engine did not start")
	return App{}
}

func TestHelpWorksAtEveryLevelWithExamples(t *testing.T) {
	a := App{Home: t.TempDir(), Version: "v1"}
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		got := run(a, args...)
		if got.code != 0 || got.err != "" {
			t.Errorf("%q: %+v", args, got)
		}
		for _, c := range commands {
			if shown := strings.Contains(got.out, "aside "+c.signature()); shown == c.isHidden {
				t.Errorf("%q: command %q shown: %v", args, c.name, shown)
			}
		}
	}
	for _, c := range commands {
		if c.isHidden {
			continue
		}
		long, short := run(a, "help", c.name), run(a, c.name, "--help")
		if long != short || long.code != 0 {
			t.Errorf("%s: help differs: %+v and %+v", c.name, long, short)
		}
		if !strings.Contains(long.out, "Usage: aside "+c.signature()) || !strings.Contains(long.out, "Examples:\n  $ aside") {
			t.Errorf("%s: no usage or examples:\n%s", c.name, long.out)
		}
		for _, f := range c.flags {
			if !strings.Contains(long.out, "--"+f.name) {
				t.Errorf("%s: --%s is not in the help", c.name, f.name)
			}
		}
	}
}

func TestVersion(t *testing.T) {
	if got := run(App{Home: t.TempDir(), Version: "v1.2.3"}, "--version"); got.out != "aside/v1.2.3\n" || got.code != 0 {
		t.Errorf("%+v", got)
	}
}

func TestWrongUseSaysHowAndExitsWithTwo(t *testing.T) {
	a := App{Home: t.TempDir()}
	for _, args := range [][]string{{"nonsense"}, {"open"}, {"open", "1", "2"}, {"today", "--nonsense"}, {"try"}, {"try", " "}, {"help", "nonsense"}} {
		got := run(a, args...)
		if got.code != 2 || got.out != "" || !strings.HasPrefix(got.err, "Error: ") || !strings.Contains(got.err, "Usage: aside") {
			t.Errorf("%q: %+v", args, got)
		}
	}
}

func TestAFailureInJSONHasOneShape(t *testing.T) {
	got := run(App{Home: t.TempDir()}, "open", "--json")
	var shape struct {
		Error struct{ Code, Message, Hint string }
	}
	if err := json.Unmarshal([]byte(got.err), &shape); err != nil {
		t.Fatalf("%v: %+v", err, got)
	}
	if got.code != 2 || got.out != "" || shape.Error.Code != "USAGE" || shape.Error.Message == "" || !strings.Contains(shape.Error.Hint, "aside open") {
		t.Errorf("%+v", got)
	}
}

func TestTodayFitsItsReader(t *testing.T) {
	a := withEngine(t)
	a.OutIsTerminal = true
	if got := run(a, "today"); got.out != "1  ◇ About ALOHAnet\n2  ◇ About Bloom filter\n" {
		t.Errorf("terminal: %+v", got)
	}
	a.OutIsTerminal = false
	lines := strings.Split(strings.TrimSpace(run(a, "today").out), "\n")
	if len(lines) != 2 {
		t.Fatalf("piped: %q", lines)
	}
	if parts := strings.Split(lines[1], "\t"); len(parts) != 4 || parts[0] != "2" || parts[1] != "unopened" || parts[2] == "" || parts[3] != "About Bloom filter" {
		t.Errorf("piped: %q", lines[1])
	}
	var cards []card.Card
	if err := json.Unmarshal([]byte(run(a, "today", "--json").out), &cards); err != nil || len(cards) != 2 {
		t.Errorf("json: %v, %d cards", err, len(cards))
	}
}

func TestOpenTakesARowOrAnIDAndFlagsAnywhere(t *testing.T) {
	a := withEngine(t)
	if got := run(a, "open", "1"); got.code != 0 || !strings.Contains(got.out, "│ About ALOHAnet") || !strings.Contains(got.out, "No.1 │") {
		t.Errorf("%+v", got)
	}
	var c card.Card
	if err := json.Unmarshal([]byte(run(a, "open", "2", "--json").out), &c); err != nil || c.Title != "About Bloom filter" {
		t.Fatalf("%v, %+v", err, c)
	}
	if got := run(a, "open", c.ID); !strings.Contains(got.out, "│ About Bloom filter") {
		t.Errorf("%+v", got)
	}
	if got := run(a, "open", "9"); got.code != 1 || !strings.Contains(got.err, "row 9") {
		t.Errorf("%+v", got)
	}
	if got := run(a, "open", "no-such-id", "--json"); got.code != 1 || !strings.Contains(got.err, `"NOT_FOUND"`) {
		t.Errorf("%+v", got)
	}
}

func TestColourIsOnlyForAPersonWhoWantsIt(t *testing.T) {
	a := withEngine(t)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	a.OutIsTerminal = true
	if got := run(a, "open", "1"); !strings.Contains(got.out, "\x1b[") {
		t.Errorf("no colour in a terminal: %q", got.out)
	}
	t.Setenv("TERM", "dumb")
	if got := run(a, "open", "1"); strings.Contains(got.out, "\x1b[") {
		t.Errorf("colour in a terminal that has none: %q", got.out)
	}
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "1")
	if got := run(a, "open", "1"); strings.Contains(got.out, "\x1b[") {
		t.Errorf("colour with NO_COLOR: %q", got.out)
	}
	t.Setenv("NO_COLOR", "")
	a.OutIsTerminal = false
	if got := run(a, "open", "1"); strings.Contains(got.out, "\x1b[") {
		t.Errorf("colour in a pipe: %q", got.out)
	}
}

func TestLatestIsTheDefault(t *testing.T) {
	a := withEngine(t)
	for _, args := range [][]string{nil, {"latest"}} {
		if got := run(a, args...); !strings.Contains(got.out, "│ About Bloom filter") {
			t.Errorf("%q: %+v", args, got)
		}
	}
	if got := run(a, "--json"); !strings.HasPrefix(got.out, "{") {
		t.Errorf("%+v", got)
	}
	if got := run(a, "more"); !strings.Contains(got.out, "Norman Abramson") {
		t.Errorf("%+v", got)
	}
	if got := run(a, "not-for-me", "1"); got.code != 0 || !strings.HasPrefix(got.out, "✓ ") {
		t.Errorf("%+v", got)
	}
}

func TestAStatusRowNeverShowsAnError(t *testing.T) {
	a := App{Home: shortFolder(t)}
	if got := run(a, "line"); got != (result{}) {
		t.Errorf("%+v", got)
	}
	if got := run(a, "line", "--json"); got.code != 0 || got.err != "" || !strings.HasPrefix(got.out, "{") {
		t.Errorf("%+v", got)
	}
}

func TestStopSaysWhatHappened(t *testing.T) {
	a := withEngine(t)
	if got := run(a, "stop"); got.code != 0 || !strings.Contains(got.out, "stopped") {
		t.Errorf("%+v", got)
	}
	if got := run(App{Home: shortFolder(t)}, "stop"); got.code != 0 || !strings.Contains(got.out, "was not running") {
		t.Errorf("%+v", got)
	}
}

// testAgent stands for a coding agent.
type testAgent struct {
	settings string
	state    setup.State
	isOut    bool
	fails    error
}

func (a *testAgent) ID() string       { return "test-agent" }
func (a *testAgent) Name() string     { return "Test Agent" }
func (a *testAgent) Files() fs.FS     { return fstest.MapFS{"plugin.json": {Data: []byte("{}")}} }
func (a *testAgent) Settings() string { return a.settings }
func (a *testAgent) State(context.Context, string) (setup.State, error) {
	return a.state, nil
}
func (a *testAgent) Install(context.Context, string) error {
	if a.fails == nil {
		a.state = setup.On
	}
	return a.fails
}
func (a *testAgent) Uninstall(context.Context, string) error {
	a.state = setup.Absent
	return nil
}
func (a *testAgent) SignedIn(context.Context) (bool, error) { return !a.isOut, nil }

func withAgent(t *testing.T, a App) (App, *testAgent) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(a.Home, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.Home, "bin", "aside"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	agent := &testAgent{settings: filepath.Join(t.TempDir(), "settings.json")}
	a.Agents, a.Model = []setup.Agent{agent}, agent
	return a, agent
}

func TestSetupAsksFirst(t *testing.T) {
	a, agent := withAgent(t, App{Home: shortFolder(t), InIsTerminal: true})
	a.Stdin = strings.NewReader("n\n")
	got := run(a, "setup")
	if got.code != 0 || agent.state != setup.Absent || !strings.Contains(got.out, agent.settings) || !strings.Contains(got.out, "Nothing was changed") {
		t.Errorf("%v %+v", agent.state, got)
	}
	a.Stdin = strings.NewReader("") // the user closed the input
	if run(a, "setup"); agent.state != setup.Absent {
		t.Error("no answer was taken for yes")
	}
	a.Stdin = strings.NewReader("y\n")
	if got := run(a, "setup"); got.code != 0 || agent.state != setup.On || !strings.Contains(got.out, "doctor") {
		t.Errorf("%v %+v", agent.state, got)
	}
	a.Stdin = nil
	if got := run(a, "setup"); got.code != 0 || !strings.Contains(got.out, "already") {
		t.Errorf("%+v", got)
	}
}

func TestSetupInAScriptNeedsYes(t *testing.T) {
	a, agent := withAgent(t, App{Home: shortFolder(t)})
	if got := run(a, "setup"); got.code != 2 || !strings.Contains(got.err, "--yes") || agent.state != setup.Absent {
		t.Errorf("%+v", got)
	}
	if got := run(a, "setup", "--dry-run"); got.code != 0 || !strings.Contains(got.out, agent.settings) || agent.state != setup.Absent {
		t.Errorf("%+v", got)
	}
	if got := run(a, "setup", "--yes", "--json"); got.code != 0 || agent.state != setup.On || !strings.HasPrefix(got.out, `{"data":{"applied":true,"changes":["`) {
		t.Errorf("%+v", got)
	}
	if got := run(a, "remove"); got.code != 0 || agent.state != setup.Absent || !strings.Contains(got.out, a.Home) {
		t.Errorf("%+v", got)
	}
}

func TestRemoveNamesTheLinkThatStays(t *testing.T) {
	a, _ := withAgent(t, App{Home: shortFolder(t)})
	folder := t.TempDir()
	link := filepath.Join(folder, "aside")
	if err := os.Symlink(filepath.Join(a.Home, "bin", "aside"), link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder)
	if got := run(a, "remove"); !strings.Contains(got.out, link) {
		t.Errorf("%+v", got)
	}
}

func TestSetupWithNoAgentSaysWhatIsNeeded(t *testing.T) {
	a, _ := withAgent(t, App{Home: shortFolder(t)})
	a.Agents, a.Model = nil, nil
	if got := run(a, "setup", "--yes"); got.code != 1 || !strings.Contains(got.err, "Claude Code") {
		t.Errorf("%+v", got)
	}
}

func TestDoctorNamesEachProblemAndItsFix(t *testing.T) {
	a, agent := withAgent(t, withEngine(t))
	if got := run(a, "doctor"); got.code != 1 || !strings.Contains(got.out, "✗ Test Agent") || !strings.Contains(got.out, "aside setup") {
		t.Errorf("before setup: %+v", got)
	}
	run(a, "setup", "--yes")
	if got := run(a, "doctor"); got.code != 0 || strings.Contains(got.out, "✗") {
		t.Errorf("after setup: %+v", got)
	}
	agent.isOut = true
	if got := run(a, "doctor"); got.code != 1 || !strings.Contains(got.out, "✗ Model") {
		t.Errorf("signed out: %+v", got)
	}
	agent.isOut = false
	if err := os.WriteFile(filepath.Join(a.Home, "config.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := run(a, "doctor", "--json")
	var shape struct {
		Data struct {
			Works  bool
			Checks []check
		}
	}
	if err := json.Unmarshal([]byte(got.out), &shape); err != nil || got.code != 1 || shape.Data.Works || len(shape.Data.Checks) < 5 {
		t.Errorf("bad config: %v %+v", err, got)
	}
}

func TestTheDefaultLimits(t *testing.T) {
	c, err := readConfig(t.TempDir())
	if err != nil || c.CardsPerDay != 10 || c.TriesPerDay != 30 {
		t.Errorf("%+v, %v", c, err)
	}
}

func TestDoctorSaysHowMuchOfTheDayIsUsed(t *testing.T) {
	write := func(a App, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(a.Home, "config.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := withAgent(t, withEngine(t))
	run(a, "setup", "--yes")
	if got := run(a, "doctor"); got.code != 0 || !strings.Contains(got.out, "✓ Today        2 of 10 cards shown, 0 of 30 tries used") {
		t.Errorf("a new day: %+v", got)
	}

	a, _ = withAgent(t, withLimits(t, engine.Settings{CardsPerDay: 2, TriesPerDay: 30}))
	run(a, "setup", "--yes")
	write(a, `{"cards_per_day": 2}`)
	got := run(a, "doctor")
	if got.code != 0 || !strings.Contains(got.out, "! Today        2 of 2 cards shown") || !strings.Contains(got.out, "tomorrow") || !strings.Contains(got.out, "cards_per_day") {
		t.Errorf("a full day: %+v", got)
	}
	write(a, `{"cards_per_day": 5}`)
	if got := run(a, "doctor"); !strings.Contains(got.out, "! Today") || !strings.Contains(got.out, " stop") || strings.Contains(got.out, "tomorrow") {
		t.Errorf("new limits that the engine has not read: %+v", got)
	}
}

func TestDoctorWarnsWhenTheTriesAreUsed(t *testing.T) {
	a, _ := withAgent(t, withLimits(t, engine.Settings{CardsPerDay: 10}))
	run(a, "setup", "--yes")
	if err := os.WriteFile(filepath.Join(a.Home, "config.json"), []byte(`{"tries_per_day": 0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := run(a, "doctor"); got.code != 0 || !strings.Contains(got.out, "! Today") || !strings.Contains(got.out, "raise tries_per_day") {
		t.Errorf("%+v", got)
	}
}

func TestDoctorAcceptsAnOlderEngine(t *testing.T) {
	home := shortFolder(t)
	if err := os.MkdirAll(filepath.Join(home, "run"), 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", engine.SocketPath(home))
	if err != nil {
		t.Fatal(err)
	}
	old := http.NewServeMux()
	old.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	old.HandleFunc("/stop", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	server := &http.Server{Handler: old}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	a, agent := withAgent(t, App{Home: home, Version: "test"})
	agent.state = setup.On
	if got := run(a, "doctor"); !strings.Contains(got.out, "! Today") || !strings.Contains(got.out, "older version") {
		t.Errorf("%+v", got)
	}
}

func TestTheViewerOpensTheCardOfItsLine(t *testing.T) {
	if got := cardPath(engine.Line{Text: "x", ID: "topic-1"}); got != "/card/topic-1" {
		t.Error(got)
	}
	if got := cardPath(engine.Line{}); got != "/latest" {
		t.Error(got)
	}
}

func TestDoctorSeesAnOldPlugin(t *testing.T) {
	a, _ := withAgent(t, withEngine(t))
	run(a, "setup", "--yes")
	if err := os.WriteFile(filepath.Join(a.Home, "plugins", "test-agent", "plugin.json"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := run(a, "doctor"); got.code != 1 || !strings.Contains(got.out, "another version") {
		t.Errorf("%+v", got)
	}
}
