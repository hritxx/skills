package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"aside/internal/setup"
)

var errNoAgent = problem{
	code: "NO_AGENT", message: "no coding agent that Aside works with was found",
	hint: "Today that is Claude Code. Install it and sign in, then run: aside setup",
}

func (a App) setup() setup.Setup { return setup.Setup{Home: a.Home, Agents: a.Agents} }

// onPath finds this program on the PATH, or gives nothing.
func (a App) onPath() string {
	found, err := exec.LookPath("aside")
	if err != nil {
		return ""
	}
	x, errX := os.Stat(found)
	y, errY := os.Stat(a.setup().Program())
	if errX != nil || errY != nil || !os.SameFile(x, y) {
		return ""
	}
	return found
}

// ownName is how the user can call this program from where they are.
func (a App) ownName() string {
	if a.onPath() != "" {
		return "aside"
	}
	return a.setup().Program()
}

func runSetup(a App, in input) error {
	if len(a.Agents) == 0 {
		return errNoAgent
	}
	plan, err := a.setup().Plan(context.Background())
	if err != nil {
		return err
	}
	changes := plan.Changes()
	answer := func(isApplied bool) any {
		return data(map[string]any{"changes": append([]string{}, changes...), "applied": isApplied})
	}
	if len(changes) == 0 {
		return a.say(in, answer(false), "✓ Aside is already set up. Check it with: "+a.ownName()+" doctor\n")
	}
	list := "This will change:\n  - " + strings.Join(changes, "\n  - ") + "\n"
	if in.has("dry-run") {
		return a.say(in, answer(false), list)
	}
	// An upgrade changes only Aside's own folder, so there is nothing to ask.
	if plan.TouchesAgents() && !in.has("yes") {
		if !a.InIsTerminal || in.has("json") {
			return wrongUse("Look first with: aside setup --dry-run. Then run: aside setup --yes", "setup changes your agent's settings and nobody is here to agree, so --yes is needed")
		}
		fmt.Fprint(a.Stdout, list+"\nGo ahead? [y/N] ")
		reply, _ := bufio.NewReader(a.Stdin).ReadString('\n')
		if reply = strings.ToLower(strings.TrimSpace(reply)); reply != "y" && reply != "yes" {
			fmt.Fprintln(a.Stdout, "Nothing was changed.")
			return nil
		}
	}
	// Only from here on: at the question, Ctrl-C must simply end the program.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := a.setup().Apply(ctx, plan); err != nil {
		return err
	}
	var names []string
	for _, agent := range a.Agents {
		names = append(names, agent.Name())
	}
	me := a.ownName()
	return a.say(in, answer(true), fmt.Sprintf(`✓ Aside is set up in %s. A session that is open now needs a restart.

  Work as usual. The first line comes in a turn that takes a while.
  See a card now:       %s try "add a retry to the upload"
  Check that it works:  %s doctor
  Undo this:            %s remove
`, strings.Join(names, " and "), me, me, me))
}

func remove(a App, in input) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done, err := a.setup().Remove(ctx)
	if err != nil {
		return err
	}
	if _, err := a.engine().stop(); err != nil {
		return err
	}
	text := "Aside was not set up in any agent.\n"
	if len(done) > 0 {
		text = "✓ " + strings.Join(done, "\n  ") + "\n"
	}
	text += "Your cards and the program are still in " + a.Home + ". Delete that folder to remove them too.\n"
	if link := a.onPath(); link != "" && link != a.setup().Program() {
		text += "Then also delete the link " + link + "\n"
	}
	return a.say(in, data(map[string]any{"changes": append([]string{}, done...), "kept": a.Home}), text)
}

type check struct {
	Name  string `json:"name"`
	Works bool   `json:"works"`
	Warns bool   `json:"warns,omitempty"` // it works, but the user should read this
	Says  string `json:"says"`
	Fix   string `json:"fix,omitempty"`
}

func doctor(a App, in input) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	checks := a.checks(ctx)
	works := true
	var text strings.Builder
	for _, c := range checks {
		mark := "✓"
		if c.Warns {
			mark = "!"
		}
		if !c.Works {
			mark, works = "✗", false
		}
		fmt.Fprintf(&text, "%s %-12s %s\n", mark, c.Name, c.Says)
		if c.Fix != "" {
			fmt.Fprintf(&text, "  %-12s %s\n", "", c.Fix)
		}
	}
	if err := a.say(in, data(map[string]any{"works": works, "checks": checks}), text.String()); err != nil {
		return err
	}
	if !works {
		return errSaid
	}
	return nil
}

// today says how much of the day is used. A full day is no fault, so it only warns.
func (a App) today(c config, configErr error) check {
	used, err := a.engine().usage()
	if err != nil {
		return check{Name: "Today", Works: true, Warns: true, Says: "the engine does not say. It may be from an older version",
			Fix: "Run: " + a.ownName() + " stop. The next turn starts a new one"}
	}
	today := check{Name: "Today", Works: true,
		Says: fmt.Sprintf("%d of %d cards shown, %d of %d tries used", used.Cards, used.CardLimit, used.Tries, used.TryLimit)}
	full := ""
	switch {
	case used.Cards >= used.CardLimit:
		full = "cards_per_day"
	case used.Tries >= used.TryLimit:
		full = "tries_per_day"
	}
	file := filepath.Join(a.Home, "config.json")
	switch {
	case configErr == nil && (c.CardsPerDay != used.CardLimit || c.TriesPerDay != used.TryLimit):
		today.Warns = true
		today.Fix = "The engine still uses its old limits. To use the new ones, run: " + a.ownName() + " stop"
	case full != "":
		today.Warns = true
		today.Fix = fmt.Sprintf("No more cards until tomorrow. To get more, raise %s in %s and run: %s stop", full, file, a.ownName())
	}
	return today
}

func (a App) checks(ctx context.Context) []check {
	me := a.ownName()
	var all []check
	add := func(name, good string, err error, fix string) {
		if err != nil {
			all = append(all, check{Name: name, Says: err.Error(), Fix: fix})
		} else {
			all = append(all, check{Name: name, Works: true, Says: good})
		}
	}

	program := a.setup().Program()
	_, err := os.Stat(program)
	add("Program", a.Version+", "+program, err, "Install it again with: sh install.sh")

	c, configErr := readConfig(a.Home)
	add("Limits", fmt.Sprintf("%d cards and %d tries a day", c.CardsPerDay, c.TriesPerDay), configErr,
		"Correct or delete "+filepath.Join(a.Home, "config.json"))

	e := a.engine()
	wasRunning := e.isRunning()
	err = e.start()
	add("Engine", "starts and answers", err, "")
	if err == nil {
		all = append(all, a.today(c, configErr))
	}
	if !wasRunning && err == nil {
		e.stop()
	}

	for _, agent := range a.Agents {
		state, isStale, err := a.setup().Look(ctx, agent)
		switch {
		case err != nil:
		case state == setup.Absent:
			err = fmt.Errorf("the plugin is not there")
		case state == setup.Off:
			err = fmt.Errorf("the plugin is turned off, or comes from another folder")
		case isStale:
			err = fmt.Errorf("the plugin is from another version")
		}
		add(agent.Name(), "the plugin is on", err, "Run: "+me+" setup")
	}

	if a.Model == nil {
		add("Model", "", errNoAgent, errNoAgent.hint)
		return all
	}
	isIn, err := a.Model.SignedIn(ctx)
	if err == nil && !isIn {
		err = fmt.Errorf("%s is not signed in, so no card can be made", a.Model.Name())
	}
	add("Model", a.Model.Name()+" is signed in", err, "Open "+a.Model.Name()+" and sign in")
	return all
}
