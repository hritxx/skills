package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"aside/internal/core/card"
	"aside/internal/core/engine"
)

var errNotRunning = errors.New("the engine is not running")

// remote talks to the engine over its socket.
type remote struct {
	home   string
	client *http.Client
}

func (e remote) call(method, path string, into any) error {
	r, err := http.NewRequest(method, "http://aside"+path, nil)
	if err != nil {
		return err
	}
	answer, err := e.client.Do(r)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
			return errNotRunning
		}
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode == http.StatusNotFound {
		return problem{code: "NOT_FOUND", message: "no such card yet", hint: "See today's cards with: aside today"}
	}
	if answer.StatusCode >= 400 {
		text, _ := io.ReadAll(io.LimitReader(answer.Body, 500))
		return errors.New(strings.TrimSpace(string(text)))
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(answer.Body).Decode(into)
}

// ask starts the engine if it is not running, then calls it.
func (e remote) ask(method, path string, into any) error {
	err := e.call(method, path, into)
	if errors.Is(err, errNotRunning) {
		if err := e.start(); err != nil {
			return err
		}
		err = e.call(method, path, into)
	}
	return err
}

func (e remote) card(path string) (c card.Card, err error) {
	return c, e.ask(http.MethodGet, path, &c)
}

func (e remote) today() (cards []card.Card, err error) {
	return cards, e.ask(http.MethodGet, "/today", &cards)
}

func (e remote) usage() (u engine.Usage, err error) {
	return u, e.call(http.MethodGet, "/usage", &u)
}

func (e remote) line(session, surface string) (l engine.Line, err error) {
	query := url.Values{"session": {session}, "surface": {surface}}
	return l, e.call(http.MethodGet, "/line?"+query.Encode(), &l)
}

func (e remote) idOf(name string) (string, error) {
	row, err := strconv.Atoi(name)
	if err != nil {
		return name, nil
	}
	cards, err := e.today()
	if err != nil {
		return "", err
	}
	if row < 1 || row > len(cards) {
		return "", problem{code: "NOT_FOUND", message: fmt.Sprintf("today's list has no row %d", row), hint: "See the list with: aside today"}
	}
	return cards[row-1].ID, nil
}

func (e remote) isRunning() bool { return e.call(http.MethodGet, "/health", nil) == nil }

// stop says whether there was an engine to stop.
func (e remote) stop() (bool, error) {
	err := e.call(http.MethodPost, "/stop", nil)
	if errors.Is(err, errNotRunning) {
		return false, nil
	}
	return err == nil, err
}

// start runs the engine on its own, so that it outlives the agent that asked.
func (e remote) start() error {
	if e.isRunning() {
		return nil
	}
	if err := os.MkdirAll(e.home, 0o700); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	path := filepath.Join(e.home, "engine.log")
	mode := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		mode |= os.O_TRUNC
	}
	out, err := os.OpenFile(path, mode, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	child := exec.Command(self, "engine")
	child.Dir = e.home
	child.Stdout, child.Stderr = out, out
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := child.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() { ended <- child.Wait() }()
	for range 100 {
		if e.isRunning() {
			return nil
		}
		select {
		case <-ended:
			// Another engine may have won the race, so ask once more.
			if e.isRunning() {
				return nil
			}
			return fmt.Errorf("the engine stopped at once, see %s", path)
		case <-time.After(30 * time.Millisecond):
		}
	}
	return fmt.Errorf("the engine did not answer, see %s", path)
}
