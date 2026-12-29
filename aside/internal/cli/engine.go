package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"aside/internal/core/book"
	"aside/internal/core/engine"
	"aside/internal/core/maker"
	"aside/internal/core/privacy"
	"aside/internal/core/source"
	"aside/internal/provider"
	"aside/internal/viewer"
)

const idleLimit = 30 * time.Minute

type config struct {
	CardsPerDay int    `json:"cards_per_day"`
	TriesPerDay int    `json:"tries_per_day"`
	SmallModel  string `json:"small_model"`
	StrongModel string `json:"strong_model"`
}

func readConfig(home string) (config, error) {
	c := config{CardsPerDay: 10, TriesPerDay: 30, SmallModel: "haiku", StrongModel: "sonnet"}
	raw, err := os.ReadFile(filepath.Join(home, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err != nil {
		return c, fmt.Errorf("config.json: %w", err)
	}
	return c, nil
}

func (a App) newMaker(store *book.Store, c config) (*maker.Maker, error) {
	if a.ModelPath == "" {
		return nil, errNoAgent
	}
	return &maker.Maker{
		Model:   provider.Claude{Path: a.ModelPath, Small: c.SmallModel, Strong: c.StrongModel, Folder: filepath.Join(a.Home, "work")},
		Library: source.NewWeb(), Store: store, PickLimit: c.TriesPerDay,
	}, nil
}

// serve is the engine itself. "aside start" runs it in the background.
func serve(a App, _ input) error {
	syscall.Umask(0o077)
	c, err := readConfig(a.Home)
	if err != nil {
		return err
	}
	store, err := book.Open(a.Home)
	if err != nil {
		return err
	}
	defer store.Close()
	cards, err := a.newMaker(store, c)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = engine.New(store, engine.Settings{CardsPerDay: c.CardsPerDay, TriesPerDay: c.TriesPerDay}, cards.Make).Serve(ctx, a.Home, idleLimit)
	if errors.Is(err, engine.ErrRunning) {
		return nil
	}
	return err
}

func start(a App, in input) error {
	if err := a.engine().start(); err != nil {
		return err
	}
	return a.say(in, data(map[string]bool{"running": true}), "✓ The engine is running.\n")
}

func stop(a App, in input) error {
	wasRunning, err := a.engine().stop()
	if err != nil {
		return err
	}
	text := "The engine was not running.\n"
	if wasRunning {
		text = "✓ The engine has stopped.\n"
	}
	return a.say(in, data(map[string]bool{"running": false, "was_running": wasRunning}), text)
}

// try shows what the engine would make of a request. It claims nothing. It
// keeps its own list of past topics, so that a series of tries stays varied.
func try(a App, in input) error {
	request := strings.Join(in.args, " ")
	if strings.TrimSpace(request) == "" {
		return wrongUse(`Usage: aside try "<request>" [options]`, "the request is empty")
	}
	c, err := readConfig(a.Home)
	if err != nil {
		return err
	}
	store, err := book.Open(filepath.Join(a.Home, "tries"))
	if err != nil {
		return err
	}
	defer store.Close()
	c.TriesPerDay = 1000
	cards, err := a.newMaker(store, c)
	if err != nil {
		return err
	}
	if a.OutIsTerminal {
		fmt.Fprintln(a.Stderr, "Making a card. This takes about 20 to 45 seconds.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	shown, err := cards.Make(ctx, maker.Task{Ask: privacy.CleanAsk(request)}, time.Now())
	if err != nil {
		return err
	}
	if _, _, err := store.Claim(shown, time.Now(), 1000); err != nil {
		return err
	}
	return a.say(in, data(shown), viewer.Card(shown, a.look())+"\n"+viewer.More(shown))
}
