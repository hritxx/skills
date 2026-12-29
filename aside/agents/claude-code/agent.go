// Package claudecode is the plugin for Claude Code, and how to put it there.
package claudecode

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"aside/internal/setup"
)

const (
	marketplace = "aside"
	pluginID    = "aside@" + marketplace
	timeLimit   = time.Minute
)

//go:embed .claude-plugin/marketplace.json .claude-plugin/plugin.json
//go:embed hooks/clean.ts hooks/hooks.json hooks/register.tsx types/index.d.ts
var files embed.FS

// Agent is the Claude Code of this user.
type Agent struct {
	Path   string
	Folder string // a private folder to run in, so that no project is read
}

// ErrNotFound means that there is no Claude Code on this computer.
var ErrNotFound = errors.New("Claude Code is not on this computer")

// Find looks on the PATH, then where Claude Code installs itself.
func Find(folder string) (*Agent, error) {
	if path, err := exec.LookPath("claude"); err == nil {
		return &Agent{Path: path, Folder: folder}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(home, ".local", "bin", "claude")
	if _, err := os.Stat(path); err != nil {
		return nil, ErrNotFound
	}
	return &Agent{Path: path, Folder: folder}, nil
}

func (a *Agent) ID() string   { return "claude-code" }
func (a *Agent) Name() string { return "Claude Code" }
func (a *Agent) Files() fs.FS { return files }

func (a *Agent) Settings() string {
	folder := os.Getenv("CLAUDE_CONFIG_DIR")
	if folder == "" {
		home, _ := os.UserHomeDir()
		folder = filepath.Join(home, ".claude")
	}
	return filepath.Join(folder, "settings.json")
}

func (a *Agent) State(ctx context.Context, folder string) (setup.State, error) {
	raw, err := a.run(ctx, "plugin", "list", "--json")
	if err != nil {
		return setup.Absent, err
	}
	var plugins []struct {
		ID      string `json:"id"`
		Scope   string `json:"scope"`
		Enabled bool   `json:"enabled"`
		Folder  string `json:"readFromFolder"`
	}
	if err := json.Unmarshal(raw, &plugins); err != nil {
		return setup.Absent, fmt.Errorf("the list of plugins is not in the expected form: %w", err)
	}
	for _, p := range plugins {
		if p.ID != pluginID || p.Scope != "user" {
			continue
		}
		if p.Enabled && isSameFolder(p.Folder, folder) {
			return setup.On, nil
		}
		return setup.Off, nil
	}
	return setup.Absent, nil
}

func isSameFolder(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

func (a *Agent) Install(ctx context.Context, folder string) error {
	if _, err := a.run(ctx, "plugin", "marketplace", "add", folder); err != nil {
		return err
	}
	_, err := a.run(ctx, "plugin", "install", pluginID, "--scope", "user")
	return err
}

func (a *Agent) Uninstall(ctx context.Context, folder string) error {
	state, err := a.State(ctx, folder)
	if err != nil {
		return err
	}
	if state != setup.Absent {
		if _, err := a.run(ctx, "plugin", "uninstall", pluginID, "--scope", "user"); err != nil {
			return err
		}
	}
	raw, err := a.run(ctx, "plugin", "marketplace", "list", "--json")
	if err != nil {
		return err
	}
	var known []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &known); err != nil {
		return fmt.Errorf("the list of marketplaces is not in the expected form: %w", err)
	}
	for _, m := range known {
		if m.Name == marketplace {
			_, err := a.run(ctx, "plugin", "marketplace", "remove", marketplace)
			return err
		}
	}
	return nil
}

// Version is the version that the program reports.
func (a *Agent) Version(ctx context.Context) (string, error) {
	raw, err := a.run(ctx, "--version")
	version, _, _ := strings.Cut(strings.TrimSpace(string(raw)), " ")
	return version, err
}

// SignedIn reads that one answer and nothing else: the same output can hold
// the user's email address.
func (a *Agent) SignedIn(ctx context.Context) (bool, error) {
	raw, err := a.run(ctx, "auth", "status", "--json")
	var status struct {
		LoggedIn *bool `json:"loggedIn"`
	}
	// The program exits with an error when nobody is signed in.
	if json.Unmarshal(raw, &status) == nil && status.LoggedIn != nil {
		return *status.LoggedIn, nil
	}
	if err == nil {
		err = errors.New("the sign-in status is not in the expected form")
	}
	return false, err
}

func (a *Agent) run(ctx context.Context, args ...string) ([]byte, error) {
	if a.Folder == "" {
		return nil, errors.New("no private folder to run Claude Code in")
	}
	if err := os.MkdirAll(a.Folder, 0o700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	run := exec.CommandContext(ctx, a.Path, args...)
	// Settings in the current folder can change the answer or start a program,
	// so this must be neither a project nor a folder that others can write to.
	run.Dir = a.Folder
	run.WaitDelay = time.Second
	var out, errs bytes.Buffer
	run.Stdout, run.Stderr = &out, &errs
	if err := run.Run(); err != nil {
		said := strings.TrimSpace(errs.String())
		if said == "" {
			said = strings.TrimSpace(out.String())
		}
		return out.Bytes(), fmt.Errorf("claude %s: %w: %.300s", strings.Join(args, " "), err, said)
	}
	return out.Bytes(), nil
}
