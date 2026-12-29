package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aside/internal/core/maker"
)

func fakeProgram(t *testing.T, script string) (Claude, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return Claude{Path: path, Small: "small-one", Strong: "strong-one", Folder: filepath.Join(dir, "work")}, dir
}

func TestClaudeGetsNoToolsAndIsMarkedAsOurs(t *testing.T) {
	t.Setenv("CLAUDE_CODE_PLUGIN_DIRS", "/some/mod")
	c, dir := fakeProgram(t, `printf '%s\n' "$@" > ../args; env > ../env; pwd > ../cwd; cat > ../stdin; echo '{"is_error":false,"structured_output":{"topics":[]}}'`)
	got, err := c.Ask(context.Background(), maker.Request{Step: maker.StepWrite, System: "be brief", Prompt: "the prompt", Shape: `{"type":"object"}`})
	if err != nil || got != `{"topics":[]}` {
		t.Fatalf("%q %v", got, err)
	}
	read := func(name string) string {
		raw, _ := os.ReadFile(filepath.Join(dir, name))
		return string(raw)
	}
	args := read("args")
	for _, want := range []string{"--tools\n\n", "--setting-sources\n\n", "--strict-mcp-config\n", "--no-session-persistence\n", "--model\nstrong-one\n", "--system-prompt\nbe brief\n"} {
		if !strings.Contains(args, want) {
			t.Errorf("no %q in %q", want, args)
		}
	}
	if strings.Contains(args, "the prompt") || read("stdin") != "the prompt" {
		t.Error("the prompt must go through stdin, where other programs cannot list it")
	}
	if env := read("env"); !strings.Contains(env, "ASIDE_CHILD=1\n") || strings.Contains(env, "PLUGIN_DIRS") {
		t.Error("the loop guard is missing, or the mod would load again")
	}
	if !strings.HasSuffix(strings.TrimSpace(read("cwd")), "/work") {
		t.Errorf("ran in %q", read("cwd"))
	}
}

func TestClaudeUsesTheSmallModelForPickingAndChecking(t *testing.T) {
	c, dir := fakeProgram(t, `printf '%s\n' "$@" > ../args; echo '{"structured_output":{}}'`)
	c.Ask(context.Background(), maker.Request{Step: maker.StepPick})
	if raw, _ := os.ReadFile(filepath.Join(dir, "args")); !strings.Contains(string(raw), "small-one") {
		t.Errorf("args %q", raw)
	}
}

func TestClaudeFailuresAreErrors(t *testing.T) {
	for name, script := range map[string]string{
		"exit code": `echo '{"structured_output":{}}'; exit 1`,
		"is_error":  `echo '{"is_error":true,"result":"limit reached","structured_output":{}}'`,
		"no answer": `echo '{"result":"hello"}'`,
		"not json":  `echo hello`,
	} {
		c, _ := fakeProgram(t, script)
		if got, err := c.Ask(context.Background(), maker.Request{}); err == nil {
			t.Errorf("%s gave %q", name, got)
		}
	}
}

func TestClaudeStopsWhenTimeIsUp(t *testing.T) {
	c, _ := fakeProgram(t, `exec sleep 30`)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.Ask(ctx, maker.Request{}); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}
