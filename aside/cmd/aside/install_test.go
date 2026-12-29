package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// bench is a temporary home and a folder that stands for the download page.
type bench struct{ home, downloads, tools string }

const standIn = "#!/bin/sh\necho \"program ran: $*\"\n"

func newBench(t *testing.T) bench {
	t.Helper()
	b := bench{home: t.TempDir(), downloads: t.TempDir(), tools: t.TempDir()}
	b.publish(t, standIn, sum(standIn))
	return b
}

func sum(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func (b bench) publish(t *testing.T, program, sum string) {
	t.Helper()
	name := "aside-" + runtime.GOOS + "-" + runtime.GOARCH
	put(t, filepath.Join(b.downloads, name), program)
	put(t, filepath.Join(b.downloads, "checksums.txt"), "0000  aside-other-system\n"+sum+"  "+name+"\n")
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// install runs a copy of the script outside the clone, with no terminal.
func (b bench) install(t *testing.T, more ...string) (string, error) {
	t.Helper()
	script, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	run := exec.Command("sh")
	run.Stdin = strings.NewReader(string(script))
	run.Dir = b.home
	run.Env = append([]string{"HOME=" + b.home, "PATH=" + b.tools + ":/usr/bin:/bin:/usr/sbin:/sbin", "ASIDE_DOWNLOADS=file://" + b.downloads}, more...)
	run.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := run.CombinedOutput()
	return string(out), err
}

func (b bench) program() string { return filepath.Join(b.home, ".aside", "bin", "aside") }

func holds(t *testing.T, path, want string) {
	t.Helper()
	if raw, err := os.ReadFile(path); err != nil || string(raw) != want {
		t.Errorf("%s holds %q, %v", path, raw, err)
	}
}

func TestInstallPutsTheProgramInPlace(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	out, err := b.install(t)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	holds(t, b.program(), standIn)
	if info, _ := os.Stat(b.program()); info.Mode()&0o100 == 0 {
		t.Error("the program cannot be run")
	}
	if !strings.Contains(out, b.program()+" setup") {
		t.Errorf("with no terminal, say how to go on:\n%s", out)
	}
	if strings.Contains(out, "program ran: setup") {
		t.Error("setup ran with nobody there to answer")
	}
	if entries, _ := os.ReadDir(filepath.Dir(b.program())); len(entries) != 1 {
		t.Errorf("files left behind: %v", entries)
	}
}

func TestInstallLinksOnlyWhereThePathLooks(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	link := filepath.Join(b.home, ".local", "bin", "aside")
	if out, err := b.install(t); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Lstat(link); err == nil {
		t.Error("a link in a folder that is not on the PATH")
	}
	path := "PATH=" + filepath.Dir(link) + ":/usr/bin:/bin"
	for range 2 { // the second run finds its own link
		if out, err := b.install(t, path); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if to, _ := os.Readlink(link); to != b.program() {
			t.Errorf("the link points to %q", to)
		}
	}
}

func TestInstallLeavesAnotherProgramOfThatNameAlone(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	other := filepath.Join(b.home, ".local", "bin", "aside")
	put(t, other, "someone else's")
	out, err := b.install(t, "PATH="+filepath.Dir(other)+":/usr/bin:/bin")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	holds(t, other, "someone else's")
	if !strings.Contains(out, other) {
		t.Errorf("say so:\n%s", out)
	}
}

func TestInstallReplacesABrokenLink(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	link := filepath.Join(b.home, ".local", "bin", "aside")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b.home, "gone"), link); err != nil {
		t.Fatal(err)
	}
	if out, err := b.install(t, "PATH="+filepath.Dir(link)+":/usr/bin:/bin"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if to, _ := os.Readlink(link); to != b.program() {
		t.Errorf("the link points to %q", to)
	}
}

func TestInstallRefusesAWrongChecksum(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	if out, err := b.install(t); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for name, sum := range map[string]string{"wrong": sum("something else"), "missing": ""} {
		b.publish(t, "#!/bin/sh\necho changed\n", sum)
		if out, err := b.install(t); err == nil || !strings.Contains(out, "checksum") {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
		holds(t, b.program(), standIn)
	}
}

func TestAnUpgradeStopsTheOldEngine(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	log := filepath.Join(b.home, "calls")
	program := "#!/bin/sh\necho \"$*\" >> " + log + "\n"
	b.publish(t, program, sum(program))
	if out, err := b.install(t); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	holds(t, log, "stop\n")
}

func TestInstallSaysWhenItCannotHelp(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	if out, err := b.install(t, "ASIDE_DOWNLOADS="); err == nil || !strings.Contains(out, "ASIDE_DOWNLOADS") {
		t.Errorf("no address: %v\n%s", err, out)
	}
	if out, err := b.install(t, "ASIDE_DOWNLOADS=file:///nowhere"); err == nil || !strings.Contains(out, "download") {
		t.Errorf("wrong address: %v\n%s", err, out)
	}
	put(t, filepath.Join(b.tools, "uname"), "#!/bin/sh\necho Plan9\n")
	if out, err := b.install(t); err == nil || !strings.Contains(out, "Plan9") {
		t.Errorf("unknown system: %v\n%s", err, out)
	}
	if _, err := os.Stat(b.program()); err == nil {
		t.Error("a failed install left a program")
	}
}
