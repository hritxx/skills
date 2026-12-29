// Package setup puts one plugin into each coding agent on this computer, and
// takes it out again. What differs between agents is behind the Agent interface.
package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
)

// State says whether an agent has the plugin.
type State int

const (
	Absent State = iota
	Off          // there, but turned off or loaded from another folder
	On
)

// Agent is one coding agent on this computer.
type Agent interface {
	ID() string       // a folder name
	Name() string     // for people
	Files() fs.FS     // the plugin
	Settings() string // the file that Install changes
	State(ctx context.Context, folder string) (State, error)
	// Install and Uninstall may run again after they have run before.
	Install(ctx context.Context, folder string) error
	Uninstall(ctx context.Context, folder string) error
}

// Setup works on one Aside folder.
type Setup struct {
	Home   string
	Agents []Agent
}

// Plan is what Apply will do. Making a plan changes nothing.
type Plan struct{ steps []step }

type step struct {
	agent         Agent
	folder        string
	state         State
	filesAreStale bool
	changes       []string
}

// Changes says in plain words what will change.
func (p Plan) Changes() []string {
	var all []string
	for _, s := range p.steps {
		all = append(all, s.changes...)
	}
	return all
}

// TouchesAgents is false when only Aside's own folder changes.
func (p Plan) TouchesAgents() bool {
	for _, s := range p.steps {
		if s.state != On {
			return true
		}
	}
	return false
}

// Program is where every plugin looks for Aside.
func (s Setup) Program() string { return filepath.Join(s.Home, "bin", "aside") }

func (s Setup) folder(a Agent) string { return filepath.Join(s.Home, "plugins", a.ID()) }
func (s Setup) backup(a Agent) string {
	return filepath.Join(s.Home, "backup", a.ID()+"-"+filepath.Base(a.Settings()))
}

// Look says whether an agent has the plugin, and whether the files on disk
// differ from the ones in this program.
func (s Setup) Look(ctx context.Context, a Agent) (State, bool, error) {
	state, err := a.State(ctx, s.folder(a))
	if err != nil {
		return state, false, err
	}
	stale, err := isStale(s.folder(a), a.Files())
	return state, stale, err
}

// Plan looks at each agent and says what is missing.
func (s Setup) Plan(ctx context.Context) (Plan, error) {
	var p Plan
	if _, err := os.Stat(s.Program()); err != nil {
		return p, fmt.Errorf("the program is not at %s yet. Put it there with: sh install.sh", s.Program())
	}
	for _, a := range s.Agents {
		state, stale, err := s.Look(ctx, a)
		if err != nil {
			return p, fmt.Errorf("%s: %w", a.Name(), err)
		}
		next := step{agent: a, folder: s.folder(a), state: state, filesAreStale: stale}
		if next.filesAreStale {
			next.changes = append(next.changes, "Write the plugin for "+a.Name()+" to "+next.folder)
		}
		if next.state == Absent {
			if _, err := os.Stat(a.Settings()); err == nil {
				next.changes = append(next.changes, "Keep a copy of "+a.Settings()+" at "+s.backup(a))
			}
			next.changes = append(next.changes, "Add the plugin to "+a.Name()+", which changes "+a.Settings())
		}
		if next.state == Off {
			next.changes = append(next.changes, "Turn the plugin on in "+a.Name()+", which changes "+a.Settings())
		}
		if len(next.changes) > 0 {
			p.steps = append(p.steps, next)
		}
	}
	return p, nil
}

// Apply does what the plan says. An agent that fails is put back as it was.
func (s Setup) Apply(ctx context.Context, p Plan) error {
	for _, next := range p.steps {
		if next.filesAreStale {
			if err := writePlugin(next.folder, next.agent.Files()); err != nil {
				return err
			}
		}
		if next.state == On {
			continue
		}
		if next.state == Absent {
			if err := s.keepCopy(next.agent); err != nil {
				return err
			}
		}
		if err := next.agent.Install(ctx, next.folder); err != nil {
			err = fmt.Errorf("%s: %w", next.agent.Name(), err)
			if next.state == Absent {
				err = errors.Join(err, s.takeOut(context.WithoutCancel(ctx), next.agent)) // also after Ctrl-C
			}
			return err
		}
	}
	return nil
}

// Remove takes the plugins out and says what it did. The cards stay.
func (s Setup) Remove(ctx context.Context) ([]string, error) {
	var done []string
	for _, a := range s.Agents {
		state, err := a.State(ctx, s.folder(a))
		if err != nil {
			return done, fmt.Errorf("%s: %w", a.Name(), err)
		}
		if state == Absent {
			continue
		}
		if err := s.takeOut(ctx, a); err != nil {
			return done, err
		}
		done = append(done, "Removed the plugin from "+a.Name())
		if _, err := os.Stat(s.backup(a)); err == nil {
			done = append(done, a.Settings()+" has other changes since setup, so it was not put back. The copy from before setup is at "+s.backup(a))
		}
	}
	return done, os.RemoveAll(filepath.Join(s.Home, "plugins"))
}

func (s Setup) takeOut(ctx context.Context, a Agent) error {
	if err := a.Uninstall(ctx, s.folder(a)); err != nil {
		return fmt.Errorf("%s: %w", a.Name(), err)
	}
	return s.putBack(a)
}

func (s Setup) keepCopy(a Agent) error {
	raw, err := os.ReadFile(a.Settings())
	if errors.Is(err, os.ErrNotExist) {
		err = os.Remove(s.backup(a)) // a copy from an earlier setup says nothing now
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.backup(a)), 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.backup(a), raw, 0o600)
}

// putBack restores the exact old file when nothing in it has changed except
// what we added. An agent may write the whole file again in another style and
// leave empty parts behind. If the user changed something, their file stays.
func (s Setup) putBack(a Agent) error {
	now, err := os.ReadFile(a.Settings())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	before, err := os.ReadFile(s.backup(a))
	if errors.Is(err, os.ErrNotExist) {
		if isSame(now, []byte("{}")) {
			return os.Remove(a.Settings())
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !isSame(now, before) {
		return nil
	}
	// Written in place, because the file may be a link into the user's own repo.
	if err := os.WriteFile(a.Settings(), before, 0o600); err != nil {
		return err
	}
	if err := os.Remove(s.backup(a)); err != nil {
		return err
	}
	os.Remove(filepath.Dir(s.backup(a))) // fails when another copy is still in it, which is right
	return nil
}

func isSame(a, b []byte) bool {
	x, okX := withoutEmptyParts(a)
	y, okY := withoutEmptyParts(b)
	return okX && okY && reflect.DeepEqual(x, y)
}

func withoutEmptyParts(raw []byte) (map[string]any, bool) {
	var all map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&all) != nil {
		return nil, false
	}
	for name, value := range all {
		if part, ok := value.(map[string]any); ok && len(part) == 0 {
			delete(all, name)
		}
	}
	return all, true
}

// isStale compares the files on disk with the ones in this program.
func isStale(folder string, files fs.FS) (bool, error) {
	isDifferent := false
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		want, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		have, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(path)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err != nil || !bytes.Equal(have, want) {
			isDifferent = true
			return fs.SkipAll
		}
		return nil
	})
	return isDifferent, err
}

// writePlugin replaces the whole folder at once, so that no session loads half
// of an old version.
func writePlugin(folder string, files fs.FS) error {
	if err := os.MkdirAll(filepath.Dir(folder), 0o700); err != nil {
		return err
	}
	fresh, old := folder+".new", folder+".old"
	if err := errors.Join(os.RemoveAll(fresh), os.RemoveAll(old)); err != nil {
		return err
	}
	if err := os.CopyFS(fresh, files); err != nil {
		return err
	}
	if err := os.Rename(folder, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(fresh, folder); err != nil {
		return errors.Join(err, os.Rename(old, folder))
	}
	return os.RemoveAll(old)
}
