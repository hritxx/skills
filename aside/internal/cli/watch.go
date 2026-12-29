package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"aside/internal/core/engine"
	"aside/internal/viewer"
)

// cardPath is the card of the line on screen, or the latest one.
func cardPath(on engine.Line) string {
	if on.ID == "" {
		return "/latest"
	}
	return "/card/" + url.PathEscape(on.ID)
}

func watch(a App, in input) error {
	surface := "viewer"
	if in.has("all") {
		surface = "all"
	}
	e := a.engine()
	if err := e.start(); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	enter := make(chan struct{})
	go func() {
		for keys := bufio.NewScanner(a.Stdin); keys.Scan(); {
			enter <- struct{}{}
		}
	}()
	const clear = "\x1b[H\x1b[2J"
	const waiting = clear + "◇ aside\n"
	fmt.Fprint(a.Stdout, waiting)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var on engine.Line
	isOpen := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-enter:
			if isOpen {
				isOpen, on = false, engine.Line{}
				fmt.Fprint(a.Stdout, waiting)
			} else if shown, err := e.card(cardPath(on)); err == nil {
				isOpen = true
				fmt.Fprint(a.Stdout, clear+viewer.Card(shown, a.look())+"\n  Enter: close\n")
			}
		case <-tick.C:
			if isOpen {
				continue // asking would use up a topic that nobody sees
			}
			line, err := e.line("", surface)
			if errors.Is(err, errNotRunning) {
				e.start()
			}
			if err != nil || line == on {
				continue
			}
			on = line
			if line.Text == "" {
				fmt.Fprint(a.Stdout, waiting)
			} else {
				fmt.Fprint(a.Stdout, clear+"◆ "+line.Text+"  Enter: open\n")
			}
		}
	}
}
