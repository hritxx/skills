// Package cli is the aside command. A command reads its input, calls the engine
// or the setup code, and prints the answer. It holds no rules about cards.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"aside/internal/core/engine"
	"aside/internal/setup"
	"aside/internal/viewer"
)

const (
	exitFailed = 1
	exitUsage  = 2
)

// App is one run of the command.
type App struct {
	Home    string // the folder that holds everything
	Version string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer

	InIsTerminal  bool       // a person can answer a question
	OutIsTerminal bool       // a person reads the answer
	Columns       func() int // the width of the terminal now, 0 if unknown

	Agents    []setup.Agent // the coding agents on this computer
	Model     SignIn        // nil when there is no model program
	ModelPath string
}

// SignIn is a model program that the user signs in to.
type SignIn interface {
	Name() string
	SignedIn(ctx context.Context) (bool, error)
}

type option struct {
	name, value, about string // no value name means an on-off flag
}

type command struct {
	name, args, about string
	details           string
	flags             []option
	examples          []string
	least, most       int // how many arguments
	isHidden          bool
	run               func(App, input) error
}

type input struct {
	args  []string
	texts map[string]*string
	isOn  map[string]*bool
}

func (in input) has(name string) bool    { return in.isOn[name] != nil && *in.isOn[name] }
func (in input) text(name string) string { return *in.texts[name] }

var asJSON = option{name: "json", about: "print JSON for a program to read"}

var commands []command

func init() {
	commands = []command{
		{
			name: "latest", about: "Open the latest card. Plain \"aside\" does the same.",
			flags: []option{asJSON}, examples: []string{"aside", "aside latest --json"}, run: latest,
		},
		{
			name: "today", about: "List today's cards.",
			details: "◆ marks a card you have opened, ◇ one you have not. When a program reads\nthe list, each line has the row, opened or unopened, the id and the title,\nwith tabs between them.",
			flags:   []option{asJSON}, examples: []string{"aside today", "aside today | cut -f4"}, run: today,
		},
		{
			name: "open", args: "<row or id>", about: "Open a card by its row in today's list, or its id.",
			flags: []option{asJSON}, examples: []string{"aside open 1", "aside open alohanet --json"}, least: 1, most: 1, run: open,
		},
		{
			name: "more", about: "Read the longer version of the latest card.",
			flags: []option{asJSON}, examples: []string{"aside more"}, run: more,
		},
		{
			name: "not-for-me", args: "<row or id>", about: "Lean away from this card's subject.",
			flags: []option{asJSON}, examples: []string{"aside not-for-me 1"}, least: 1, most: 1, run: notForMe,
		},
		{
			name: "watch", about: "Show lines in this terminal as they come.",
			flags:    []option{{name: "all", about: "add lines that an agent already shows itself"}},
			examples: []string{"aside watch", "aside watch --all"}, run: watch,
		},
		{
			name: "try", args: "\"<request>\"", about: "Make one card for a request, without adding it to your cards.",
			details: "It takes about 20 to 45 seconds and makes about three model calls.",
			flags:   []option{asJSON}, examples: []string{`aside try "add a retry to the upload"`}, least: 1, most: 1000, run: try,
		},
		{
			name: "setup", about: "Add Aside to your coding agent.",
			details: "It shows what will change and asks first. It keeps a copy of your agent's\nsettings. Run it again at any time.",
			flags: []option{
				{name: "yes", about: "do not ask"},
				{name: "dry-run", about: "show what would change, then stop"},
				asJSON,
			},
			examples: []string{"aside setup", "aside setup --dry-run", "aside setup --yes"}, run: runSetup,
		},
		{
			name: "doctor", about: "Say what works, what does not, and how to fix it.",
			details: "It exits with 1 when something does not work.",
			flags:   []option{asJSON}, examples: []string{"aside doctor", "aside doctor --json"}, run: doctor,
		},
		{
			name: "remove", about: "Take Aside out of your coding agent. Your cards stay.",
			flags: []option{asJSON}, examples: []string{"aside remove"}, run: remove,
		},
		{
			name: "start", about: "Start the engine. It starts by itself, so you rarely need this.",
			flags: []option{asJSON}, examples: []string{"aside start"}, run: start,
		},
		{
			name: "stop", about: "Stop the engine. The next event of an agent starts it again.",
			flags: []option{asJSON}, examples: []string{"aside stop"}, run: stop,
		},
		{
			name: "line", about: "Print the line to show now, or nothing. For status rows.",
			flags:    []option{{name: "session", value: "id", about: "the agent's session that asks"}, asJSON},
			examples: []string{"aside line", "aside line --session 4f1c --json"}, run: line,
		},
		{name: "engine", isHidden: true, run: serve},
	}
}

func (c command) signature() string {
	return strings.TrimSpace(c.name + " " + c.args)
}

func (c command) usage() string {
	return "Usage: aside " + c.signature() + " [options]"
}

const rootUsage = "Usage: aside [command] [options]"

func rootHelp() string {
	var b strings.Builder
	b.WriteString(rootUsage + "\n\nOne new idea at a time, tied to what your coding agent is working on.\n\nCommands:\n")
	for _, c := range commands {
		if !c.isHidden {
			fmt.Fprintf(&b, "  aside %-24s %s\n", c.signature(), c.about)
		}
	}
	b.WriteString(`
Options:
  -h, --help   show help, also for one command: aside open --help
  --version    show which build this is

Everything is kept in ~/.aside, or in the folder that ASIDE_HOME names.
Set NO_COLOR to any value to print cards without colour.

Examples:
  $ aside
  $ aside today
  $ aside doctor
`)
	return b.String()
}

func (c command) help() string {
	var b strings.Builder
	b.WriteString(c.usage() + "\n\n" + c.about + "\n")
	if c.details != "" {
		b.WriteString("\n" + c.details + "\n")
	}
	b.WriteString("\nOptions:\n")
	for _, o := range append(slices.Clone(c.flags), option{name: "help", about: "show this help"}) {
		name := "--" + o.name
		if o.value != "" {
			name += " <" + o.value + ">"
		}
		fmt.Fprintf(&b, "  %-16s %s\n", name, o.about)
	}
	b.WriteString("\nExamples:\n")
	for _, example := range c.examples {
		b.WriteString("  $ " + example + "\n")
	}
	return b.String()
}

// problem is an error that a script can tell apart by its code.
type problem struct{ code, message, hint string }

func (p problem) Error() string { return p.message }

func wrongUse(usage, format string, args ...any) error {
	return problem{code: "USAGE", message: fmt.Sprintf(format, args...), hint: usage}
}

// errSaid ends a command that has already printed what is wrong.
var errSaid = errors.New("already said")

// Run does one command and returns the exit code: 0, 1 when it failed, 2 when
// it was called in a wrong way.
func (a App) Run(args []string) int {
	err := a.run(args)
	if err == nil {
		return 0
	}
	if errors.Is(err, errSaid) {
		return exitFailed
	}
	p := problem{code: "FAILED", message: err.Error()}
	errors.As(err, &p)
	if slices.Contains(args, "--json") {
		type shape struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Hint    string `json:"hint"`
		}
		printJSON(a.Stderr, map[string]shape{"error": {p.code, p.message, p.hint}})
	} else {
		fmt.Fprintln(a.Stderr, "Error: "+p.message)
		if p.hint != "" {
			fmt.Fprintln(a.Stderr, "  "+p.hint)
		}
	}
	if p.code == "USAGE" {
		return exitUsage
	}
	return exitFailed
}

func find(name string) (command, error) {
	for _, c := range commands {
		if c.name == name {
			return c, nil
		}
	}
	return command{}, wrongUse(rootUsage+". See: aside --help", "there is no command %q", name)
}

func (a App) run(args []string) error {
	name := "latest"
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			if len(args) == 1 {
				fmt.Fprint(a.Stdout, rootHelp())
				return nil
			}
			c, err := find(args[1])
			if err == nil {
				fmt.Fprint(a.Stdout, c.help())
			}
			return err
		case "--version":
			fmt.Fprintln(a.Stdout, "aside/"+a.Version)
			return nil
		}
		if !strings.HasPrefix(args[0], "-") {
			name, args = args[0], args[1:]
		}
	}
	c, err := find(name)
	if err != nil {
		return err
	}
	in, err := c.parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(a.Stdout, c.help())
		return nil
	}
	if err != nil {
		return err
	}
	return c.run(a, in)
}

// parse takes flags before, between and after the arguments. After "--"
// everything is an argument.
func (c command) parse(args []string) (input, error) {
	in := input{texts: map[string]*string{}, isOn: map[string]*bool{}}
	flags := flag.NewFlagSet(c.name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, o := range c.flags {
		if o.value == "" {
			in.isOn[o.name] = flags.Bool(o.name, false, "")
		} else {
			in.texts[o.name] = flags.String(o.name, "", "")
		}
	}
	var rest []string
	if at := slices.Index(args, "--"); at >= 0 {
		args, rest = args[:at], args[at+1:]
	}
	for {
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return in, err
			}
			return in, wrongUse(c.usage(), "%s", err)
		}
		if flags.NArg() == 0 {
			break
		}
		in.args = append(in.args, flags.Arg(0))
		args = flags.Args()[1:]
	}
	in.args = append(in.args, rest...)
	switch {
	case len(in.args) < c.least:
		return in, wrongUse(c.usage(), "%s is missing", c.args)
	case len(in.args) > c.most:
		return in, wrongUse(c.usage(), "%q is one argument too many", in.args[c.most])
	}
	return in, nil
}

func (a App) engine() remote {
	return remote{home: a.Home, client: engine.SocketClient(a.Home)}
}

func printJSON(to io.Writer, value any) error {
	e := json.NewEncoder(to)
	e.SetEscapeHTML(false)
	return e.Encode(value)
}

// say prints a result: JSON for a program, text for a person.
func (a App) say(in input, value any, text string) error {
	if in.has("json") {
		return printJSON(a.Stdout, value)
	}
	_, err := fmt.Fprint(a.Stdout, text)
	return err
}

// look says how to draw a card for whoever reads the answer.
func (a App) look() viewer.Look {
	if !a.OutIsTerminal {
		return viewer.Look{}
	}
	l := viewer.Look{HasColour: os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"}
	if a.Columns != nil {
		l.Columns = a.Columns()
	}
	return l
}

// data is the shape of every JSON answer that does not come from the engine.
func data(value any) map[string]any { return map[string]any{"data": value} }
