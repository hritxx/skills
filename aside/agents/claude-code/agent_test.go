package claudecode

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aside/internal/setup"
)

// These tests run the real program with its settings in a temporary folder.
func realAgent(t *testing.T) *Agent {
	t.Helper()
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	a, err := Find(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Skip("Claude Code is not on this computer")
	}
	if a.Settings() != filepath.Join(config, "settings.json") {
		t.Fatalf("this would change the real settings: %s", a.Settings())
	}
	return a
}

func TestThePluginCarriesWhatItNeedsAndNoTests(t *testing.T) {
	var names []string
	fs.WalkDir((&Agent{}).Files(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			names = append(names, path)
		}
		return err
	})
	got := strings.Join(names, " ")
	want := ".claude-plugin/marketplace.json .claude-plugin/plugin.json hooks/clean.ts hooks/hooks.json hooks/register.tsx types/index.d.ts"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// A shared folder such as /tmp can hold settings that another user put there.
func TestTheProgramRunsInAPrivateFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "home", "work")
	program := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(program, []byte("#!/bin/sh\npwd -P\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := (&Agent{Path: program, Folder: folder}).run(t.Context(), "anything")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if want, err := os.Stat(folder); err != nil || !os.SameFile(info, want) || info.Mode().Perm() != 0o700 {
		t.Errorf("it ran in %s, mode %v, %v", raw, info.Mode(), err)
	}
	if _, err := (&Agent{Path: program}).run(t.Context(), "anything"); err == nil {
		t.Error("with no folder it must not run where the user happens to be")
	}
}

func TestSettingsFollowTheConfigFolder(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", "/home/me")
	if got := (&Agent{}).Settings(); got != "/home/me/.claude/settings.json" {
		t.Errorf("got %s", got)
	}
}

func TestInstallTurnOffMoveAndRemove(t *testing.T) {
	a := realAgent(t)
	ctx := t.Context()
	const before = "{\n    \"theme\": \"dark\"\n}\n"
	if err := os.WriteFile(a.Settings(), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "bin", "aside"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	s := setup.Setup{Home: home, Agents: []setup.Agent{a}}
	folder := filepath.Join(home, "plugins", a.ID())
	expect := func(want setup.State, when string) {
		t.Helper()
		if got, err := a.State(ctx, folder); err != nil || got != want {
			t.Fatalf("%s: state %v, %v, want %v", when, got, err, want)
		}
	}
	apply := func() {
		t.Helper()
		plan, err := s.Plan(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Apply(ctx, plan); err != nil {
			t.Fatal(err)
		}
	}

	expect(setup.Absent, "at first")
	apply()
	expect(setup.On, "after setup")
	if _, err := a.run(ctx, "plugin", "disable", pluginID); err != nil {
		t.Fatal(err)
	}
	expect(setup.Off, "after the user turned it off")
	apply()
	expect(setup.On, "after a second setup")
	if got, err := a.State(ctx, t.TempDir()); err != nil || got != setup.Off {
		t.Errorf("a plugin from another folder is not ours: %v, %v", got, err)
	}
	if _, err := s.Remove(ctx); err != nil {
		t.Fatal(err)
	}
	expect(setup.Absent, "after remove")
	if err := a.Uninstall(ctx, folder); err != nil {
		t.Errorf("a second uninstall must be quiet: %v", err)
	}
	if raw, _ := os.ReadFile(a.Settings()); string(raw) != before {
		t.Errorf("settings are now %q", raw)
	}
}

func TestATemporaryConfigIsNotSignedIn(t *testing.T) {
	a := realAgent(t)
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"} {
		t.Setenv(name, "")
	}
	if signedIn, err := a.SignedIn(t.Context()); err != nil || signedIn {
		t.Errorf("got %v, %v", signedIn, err)
	}
}
