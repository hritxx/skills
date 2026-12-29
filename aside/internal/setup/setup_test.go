package setup

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// testAgent keeps its settings in a real file and changes them the way a real
// agent does: it writes the whole file again, in its own style.
type testAgent struct {
	settings string
	files    fstest.MapFS
	state    State
	fails    error
	calls    []string
	stop     func() // the user presses Ctrl-C during the install
}

func (a *testAgent) ID() string       { return "test-agent" }
func (a *testAgent) Name() string     { return "Test Agent" }
func (a *testAgent) Files() fs.FS     { return a.files }
func (a *testAgent) Settings() string { return a.settings }
func (a *testAgent) State(context.Context, string) (State, error) {
	return a.state, nil
}
func (a *testAgent) Install(_ context.Context, folder string) error {
	a.calls = append(a.calls, "install")
	if err := os.WriteFile(a.settings, []byte(`{"plugins":{"aside":true},"theme":"dark","big":12345678901234567890}`), 0o600); err != nil {
		return err
	}
	if a.stop != nil {
		a.stop()
	}
	if a.fails != nil {
		return a.fails
	}
	a.state = On
	return nil
}
func (a *testAgent) Uninstall(ctx context.Context, _ string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	a.calls = append(a.calls, "uninstall")
	a.state = Absent
	raw, err := os.ReadFile(a.settings)
	if err != nil {
		return err
	}
	return os.WriteFile(a.settings, []byte(strings.Replace(string(raw), `{"aside":true}`, `{}`, 1)), 0o600)
}

const original = "{\n    \"theme\": \"dark\",\n    \"big\": 12345678901234567890\n}\n"

func newSetup(t *testing.T) (Setup, *testAgent) {
	t.Helper()
	home := t.TempDir()
	write(t, filepath.Join(home, "bin", "aside"), "program")
	settings := filepath.Join(t.TempDir(), "settings.json")
	write(t, settings, original)
	agent := &testAgent{settings: settings, files: fstest.MapFS{
		"plugin.json":   {Data: []byte("{}")},
		"hooks/main.ts": {Data: []byte("one")},
	}}
	return Setup{Home: home, Agents: []Agent{agent}}, agent
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func apply(t *testing.T, s Setup) {
	t.Helper()
	plan, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(t.Context(), plan); err != nil {
		t.Fatal(err)
	}
}

func TestPlanChangesNothing(t *testing.T) {
	s, agent := newSetup(t)
	plan, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !plan.TouchesAgents() || len(plan.Changes()) == 0 {
		t.Errorf("a first setup changes the agent, got %q", plan.Changes())
	}
	if !strings.Contains(strings.Join(plan.Changes(), "\n"), agent.settings) {
		t.Errorf("the plan must name the settings file: %q", plan.Changes())
	}
	if read(t, agent.settings) != original || len(agent.calls) > 0 {
		t.Error("planning changed the agent")
	}
	if entries, _ := os.ReadDir(s.Home); len(entries) != 1 {
		t.Errorf("planning wrote files: %v", entries)
	}
}

func TestSetupThenRemovePutsTheSettingsBackByteForByte(t *testing.T) {
	s, agent := newSetup(t)
	write(t, filepath.Join(s.Home, "book", "cards", "one.md"), "a card")
	apply(t, s)
	if got := read(t, filepath.Join(s.Home, "plugins", "test-agent", "hooks", "main.ts")); got != "one" {
		t.Errorf("plugin file holds %q", got)
	}
	if read(t, agent.settings) == original {
		t.Fatal("the test agent did not change its settings")
	}
	if _, err := s.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, agent.settings); got != original {
		t.Errorf("settings are now %q", got)
	}
	if _, err := os.Stat(filepath.Join(s.Home, "plugins")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the plugin files are still there")
	}
	if _, err := os.Stat(filepath.Join(s.Home, "backup")); !errors.Is(err, os.ErrNotExist) {
		t.Error("an empty backup folder is still there")
	}
	if read(t, filepath.Join(s.Home, "book", "cards", "one.md")) != "a card" {
		t.Error("a card was lost")
	}
}

func TestRemoveKeepsWhatTheUserChangedSinceSetup(t *testing.T) {
	s, agent := newSetup(t)
	apply(t, s)
	write(t, agent.settings, `{"plugins":{"aside":true},"theme":"light","big":12345678901234567890}`)
	if _, err := s.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, agent.settings); !strings.Contains(got, "light") {
		t.Errorf("the user's change is gone: %q", got)
	}
}

func TestANumberTooLargeForAFloatIsNotTakenForTheSame(t *testing.T) {
	s, agent := newSetup(t)
	apply(t, s)
	changed := `{"plugins":{"aside":true},"theme":"dark","big":12345678901234567891}`
	write(t, agent.settings, changed)
	if _, err := s.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, agent.settings); !strings.Contains(got, "567891") {
		t.Errorf("the user's change is gone: %q", got)
	}
}

func TestASecondSetupHasNothingToDo(t *testing.T) {
	s, _ := newSetup(t)
	apply(t, s)
	plan, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes()) != 0 {
		t.Errorf("got %q", plan.Changes())
	}
}

func TestAnUpgradeRewritesThePluginAndLeavesTheAgentAlone(t *testing.T) {
	s, agent := newSetup(t)
	apply(t, s)
	delete(agent.files, "plugin.json")
	agent.files["hooks/main.ts"] = &fstest.MapFile{Data: []byte("two")}
	plan, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if plan.TouchesAgents() || len(plan.Changes()) != 1 {
		t.Errorf("an upgrade changes only our own folder, got %q", plan.Changes())
	}
	if err := s.Apply(t.Context(), plan); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(s.Home, "plugins", "test-agent")
	if got := read(t, filepath.Join(folder, "hooks", "main.ts")); got != "two" {
		t.Errorf("plugin file holds %q", got)
	}
	if _, err := os.Stat(filepath.Join(folder, "plugin.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a file of the old version is still there")
	}
	if len(agent.calls) != 1 {
		t.Errorf("calls: %q", agent.calls)
	}
}

func TestTurningAPluginOnAgainKeepsTheFirstCopyOfTheSettings(t *testing.T) {
	s, agent := newSetup(t)
	apply(t, s)
	agent.state = Off
	apply(t, s)
	if _, err := s.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, agent.settings); got != original {
		t.Errorf("settings are now %q", got)
	}
}

func TestAFailedInstallIsUndone(t *testing.T) {
	s, agent := newSetup(t)
	agent.fails = errors.New("no network")
	plan, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(t.Context(), plan); err == nil || !strings.Contains(err.Error(), "no network") {
		t.Errorf("got %v", err)
	}
	if got := read(t, agent.settings); got != original {
		t.Errorf("settings are now %q", got)
	}
}

func TestAnInstallThatTheUserStopsIsUndone(t *testing.T) {
	s, agent := newSetup(t)
	plan, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	agent.stop, agent.fails = stop, context.Canceled
	if err := s.Apply(ctx, plan); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	if got := read(t, agent.settings); got != original {
		t.Errorf("settings are now %q", got)
	}
}

func TestSettingsThatDidNotExistAreRemovedAgain(t *testing.T) {
	s, agent := newSetup(t)
	os.Remove(agent.settings)
	apply(t, s)
	write(t, agent.settings, `{"plugins":{"aside":true}}`)
	if _, err := s.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agent.settings); !errors.Is(err, os.ErrNotExist) {
		t.Error("an empty settings file was left behind")
	}
}

func TestRemoveWithoutSetupChangesNothing(t *testing.T) {
	s, agent := newSetup(t)
	done, err := s.Remove(t.Context())
	if err != nil || len(done) != 0 {
		t.Errorf("got %q, %v", done, err)
	}
	if read(t, agent.settings) != original || len(agent.calls) > 0 {
		t.Error("the agent was changed")
	}
}

func TestSetupNeedsTheProgramInItsPlace(t *testing.T) {
	s, _ := newSetup(t)
	os.Remove(filepath.Join(s.Home, "bin", "aside"))
	if _, err := s.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "install.sh") {
		t.Errorf("the plugin starts that program, so say how to put it there: %v", err)
	}
}

func TestTheCopyOfTheSettingsIsPrivate(t *testing.T) {
	s, _ := newSetup(t)
	apply(t, s)
	info, err := os.Stat(s.backup(s.Agents[0]))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
}
