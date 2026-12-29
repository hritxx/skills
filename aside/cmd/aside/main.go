// Command aside runs the engine and is the way to it from a terminal.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/mattn/go-isatty"
	"golang.org/x/sys/unix"

	claudecode "aside/agents/claude-code"
	"aside/internal/cli"
	"aside/internal/setup"
)

// version is set by the build, from git.
var version = "unknown"

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	home, err := homeFolder()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	app := cli.App{
		Home: home, Version: version,
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		InIsTerminal: isatty.IsTerminal(os.Stdin.Fd()), OutIsTerminal: isatty.IsTerminal(os.Stdout.Fd()),
		Columns: columns,
	}
	if agent, err := claudecode.Find(filepath.Join(home, "work")); err == nil {
		app.Agents, app.Model, app.ModelPath = []setup.Agent{agent}, agent, agent.Path
	}
	os.Exit(app.Run(os.Args[1:]))
}

func columns() int {
	size, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0
	}
	return int(size.Col)
}

func homeFolder() (string, error) {
	if home := os.Getenv("ASIDE_HOME"); home != "" {
		return filepath.Abs(home)
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".aside"), err
}
