package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"aside/internal/core/card"
)

const largestMoment = 64 << 10

// ErrRunning means that another engine already serves this folder.
var ErrRunning = errors.New("the engine is already running")

// SocketPath is where the engine listens. It is a file, not a network port, so
// a web page cannot reach it.
func SocketPath(home string) string { return filepath.Join(home, "run", "engine.sock") }

// SocketClient sends every request to the engine of the given folder.
func SocketClient(home string) *http.Client {
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", SocketPath(home))
		},
	}}
}

// Handler is the contract of docs/specs/agent-integration.md, over HTTP.
func (e *Engine) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /moment", func(w http.ResponseWriter, r *http.Request) {
		var m Moment
		if raw, err := io.ReadAll(io.LimitReader(r.Body, largestMoment)); err == nil && json.Unmarshal(raw, &m) == nil {
			e.Take(m)
		}
		// A sensor cannot do anything about a bad moment, so it hears nothing.
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /line", func(w http.ResponseWriter, r *http.Request) {
		line, err := e.Line(r.FormValue("session"), r.FormValue("surface"))
		answer(w, line, true, err)
	})
	mux.HandleFunc("GET /today", func(w http.ResponseWriter, r *http.Request) {
		cards, err := e.Store.Today(e.now())
		if cards == nil {
			cards = []card.Card{}
		}
		answer(w, cards, true, err)
	})
	mux.HandleFunc("GET /usage", func(w http.ResponseWriter, r *http.Request) {
		usage, err := e.Usage()
		answer(w, usage, true, err)
	})
	mux.HandleFunc("GET /latest", func(w http.ResponseWriter, r *http.Request) {
		found, ok, err := e.Store.Latest()
		e.open(w, found, ok, err)
	})
	mux.HandleFunc("GET /card/{id}", func(w http.ResponseWriter, r *http.Request) {
		found, ok, err := e.Store.Card(r.PathValue("id"))
		e.open(w, found, ok, err)
	})
	mux.HandleFunc("POST /not-for-me/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := e.Store.Avoid(r.PathValue("id")); err != nil {
			answer(w, nil, false, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

func (e *Engine) open(w http.ResponseWriter, c card.Card, ok bool, err error) {
	if err == nil && ok {
		err = e.Store.MarkOpened(c.ID)
		c.Opened = true
		e.takeAway(c.ID)
	}
	answer(w, c, ok, err)
}

func answer(w http.ResponseWriter, value any, found bool, err error) {
	switch {
	case err != nil:
		log.Print(err)
		http.Error(w, "the engine could not do this, see engine.log", http.StatusInternalServerError)
	case !found:
		http.Error(w, "no such card", http.StatusNotFound)
	default:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(value)
	}
}

// Serve answers on the folder's socket until the context ends or nothing has
// happened for the given time.
func (e *Engine) Serve(ctx context.Context, home string, idle time.Duration) error {
	path := SocketPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return ErrRunning
	}
	// This engine holds the lock, so a socket that is still here is a leftover.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return err
	}

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var lastRequest atomic.Int64
	lastRequest.Store(time.Now().UnixNano())
	handler := e.Handler()
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastRequest.Store(time.Now().UnixNano())
		if r.Method == http.MethodPost && r.URL.Path == "/stop" {
			w.WriteHeader(http.StatusNoContent)
			stop()
			return
		}
		handler.ServeHTTP(w, r)
	})}
	go func() {
		tick := time.NewTicker(min(time.Second, idle/3))
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				limit, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				server.Shutdown(limit)
				return
			case <-tick.C:
				e.Tick()
				if time.Since(time.Unix(0, lastRequest.Load())) >= idle {
					stop()
				}
			}
		}
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
