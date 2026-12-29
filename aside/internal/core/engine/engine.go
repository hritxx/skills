// Package engine decides when a line may show, and answers sensors and surfaces
// over a local socket. Like everything under core, it knows nothing about any
// one agent.
package engine

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"aside/internal/core/book"
	"aside/internal/core/card"
	"aside/internal/core/maker"
	"aside/internal/core/privacy"
)

const (
	makeAfter    = 4 * time.Second  // very short turns cost no model call
	showAfter    = 10 * time.Second // short turns show nothing
	nativeFor    = 5 * time.Second  // how long one question marks a session as drawn by its agent
	forgetAfter  = 12 * time.Hour
	makeLimit    = 3 * time.Minute
	rememberKeys = 2000
	hintLimit    = 20
)

// Moment is what a sensor sends. See docs/specs/agent-integration.md.
type Moment struct {
	V           int      `json:"v"`
	Kind        string   `json:"kind"`
	Agent       string   `json:"agent"`
	Session     string   `json:"session"`
	Key         string   `json:"key"`
	Ask         string   `json:"ask"`
	Tool        string   `json:"tool"`
	Hints       []string `json:"hints"`
	Interrupted bool     `json:"interrupted"` // work_ended: the user stopped it
	Own         bool     `json:"own"`         // the session runs in the engine's own work folder
}

// Line is what a surface draws above or beside the work.
type Line struct {
	Text string `json:"line"`
	ID   string `json:"id"`
}

// Settings are the user's choices.
type Settings struct {
	CardsPerDay int
	TriesPerDay int // MakeCard keeps this limit. The engine only reports it
}

// Usage is how much of the day is used, against the limits of this engine.
type Usage struct {
	Cards     int `json:"cards"`
	CardLimit int `json:"card_limit"`
	Tries     int `json:"tries"`
	TryLimit  int `json:"try_limit"`
}

// MakeCard makes one card for a task, or fails with maker.ErrNoCard.
type MakeCard func(ctx context.Context, task maker.Task, now time.Time) (card.Card, error)

type session struct {
	task      maker.Task
	startedAt time.Time
	lastSeen  time.Time
	nativeAt  time.Time
	isWorking bool
	isHeld    bool // a question or a failed command: the line must stay away
	isTried   bool // this turn already had its one try
	ready     *card.Card
	shown     *card.Card
	shownAt   time.Time
}

// Engine decides when a line may show. It is safe for use by many surfaces.
type Engine struct {
	Store *book.Store

	settings   Settings
	make       MakeCard
	now        func() time.Time
	background func(func())

	mu       sync.Mutex
	sessions map[string]*session
	keys     []string
	isMaking bool
}

// New makes an engine. Call Tick about once a second.
func New(store *book.Store, settings Settings, make MakeCard) *Engine {
	return &Engine{
		Store: store, settings: settings, make: make, sessions: map[string]*session{},
		now: time.Now, background: func(work func()) { go work() },
	}
}

// Take records one moment. Moments it cannot use are ignored.
func (e *Engine) Take(m Moment) {
	if m.V != 1 || m.Session == "" || m.Own {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if m.Key != "" {
		if key := m.Session + "\x00" + m.Key; slices.Contains(e.keys, key) {
			return
		} else if e.keys = append(e.keys, key); len(e.keys) > rememberKeys {
			e.keys = slices.Clone(e.keys[rememberKeys/2:])
		}
	}
	s := e.sessions[m.Session]
	if m.Kind == "work_started" {
		if s == nil {
			s = &session{}
			e.sessions[m.Session] = s
		}
		*s = session{ready: s.ready, nativeAt: s.nativeAt, isWorking: true, startedAt: e.now(), task: maker.Task{Ask: privacy.CleanAsk(m.Ask)}}
	}
	if s == nil {
		return
	}
	s.lastSeen = e.now()
	if !s.isWorking {
		return // such as a dialog that the user opened, or a late result
	}
	switch m.Kind {
	case "tool_used", "tool_failed":
		s.isHeld = m.Kind == "tool_failed"
		s.task.Tools = addNew(s.task.Tools, privacy.CleanHints([]string{m.Tool}))
		s.task.Hints = addNew(s.task.Hints, privacy.CleanHints(m.Hints))
	case "needs_user":
		s.isHeld = true
	case "work_ended":
		s.isWorking = false
		s.isHeld = m.Interrupted
	}
}

func addNew(list, more []string) []string {
	for _, item := range more {
		if len(list) < hintLimit && !slices.Contains(list, item) {
			list = append(list, item)
		}
	}
	return list
}

// Tick starts work on a card when a turn is long enough to need one.
func (e *Engine) Tick() {
	e.mu.Lock()
	now := e.now()
	waiting := 0
	var next *session
	for id, s := range e.sessions {
		if now.Sub(s.lastSeen) > forgetAfter {
			delete(e.sessions, id)
			continue
		}
		if s.ready != nil {
			waiting++
		} else if s.isWorking && !s.isTried && now.Sub(s.startedAt) >= makeAfter && (next == nil || s.startedAt.Before(next.startedAt)) {
			next = s
		}
	}
	if next == nil || e.isMaking {
		e.mu.Unlock()
		return
	}
	next.isTried = true
	today, err := e.Store.Today(now)
	if err != nil || len(today)+waiting >= e.settings.CardsPerDay {
		e.mu.Unlock()
		switch {
		case err != nil:
			log.Print("store: ", err)
		case waiting > 0:
			log.Printf("no card: the day's %d cards are made, and %d wait to be shown", e.settings.CardsPerDay, waiting)
		default:
			log.Printf("no card: the day's %d cards are used", e.settings.CardsPerDay)
		}
		return
	}
	e.isMaking = true
	task := next.task
	task.Tools, task.Hints = slices.Clone(task.Tools), slices.Clone(task.Hints)
	e.mu.Unlock()

	e.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), makeLimit)
		defer cancel()
		made, err := e.make(ctx, task, now)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.isMaking = false
		if err != nil {
			log.Print(err)
			return
		}
		log.Printf("a card on %q is ready", made.Topic)
		next.ready = &made
	})
}

// Line answers a surface. A native surface names its session. A viewer names
// none and gets the line of any session whose agent does not draw it, work that
// is going on first. The surface "all" gets the others too.
// The first answer uses up the topic.
func (e *Engine) Line(id, surface string) (Line, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	if surface != "viewer" && surface != "all" {
		s := e.sessions[id]
		if s == nil {
			return Line{}, nil
		}
		s.nativeAt = now
		return e.lineOf(s, now)
	}
	var open []*session
	for name, s := range e.sessions {
		if (id == "" || id == name) && (surface == "all" || !s.isDrawnByAgent(now)) {
			open = append(open, s)
		}
	}
	slices.SortFunc(open, func(a, b *session) int {
		return cmp.Or(cmp.Compare(a.rank(), b.rank()), b.startedAt.Compare(a.startedAt))
	})
	for _, s := range open {
		if line, err := e.lineOf(s, now); err != nil || line.Text != "" {
			return line, err
		}
	}
	return Line{}, nil
}

// isDrawnByAgent tells whether the agent has this session's line on its own
// screen. After the work it keeps the line there and stops asking.
func (s *session) isDrawnByAgent(now time.Time) bool {
	return now.Sub(s.nativeAt) < nativeFor || !s.isWorking && s.shown != nil && !s.nativeAt.Before(s.shownAt)
}

// rank orders the sessions for a viewer: working with a line, working, finished.
func (s *session) rank() int {
	switch {
	case !s.isWorking:
		return 2
	case s.shown == nil:
		return 1
	}
	return 0
}

// takeAway removes the line of a card that the user has opened.
func (e *Engine) takeAway(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range e.sessions {
		if s.shown != nil && s.shown.ID == id {
			s.shown = nil
		}
	}
}

// Usage counts the day.
func (e *Engine) Usage() (Usage, error) {
	now := e.now()
	cards, err := e.Store.Today(now)
	if err != nil {
		return Usage{}, err
	}
	tries, err := e.Store.Picks(now)
	return Usage{Cards: len(cards), CardLimit: e.settings.CardsPerDay, Tries: tries, TryLimit: e.settings.TriesPerDay}, err
}

// lineOf gives the line of one session. A line stays after the work, until the
// next turn starts or its card is opened.
func (e *Engine) lineOf(s *session, now time.Time) (Line, error) {
	if s.isHeld {
		return Line{}, nil
	}
	if s.shown == nil && s.ready != nil && s.isWorking && now.Sub(s.startedAt) >= showAfter {
		claimed, ok, err := e.Store.Claim(*s.ready, now, e.settings.CardsPerDay)
		s.ready = nil
		if err != nil {
			return Line{}, errors.Join(errors.New("the card was not saved, so it is not shown"), err)
		}
		if ok {
			s.shown, s.shownAt = &claimed, now
		}
	}
	if s.shown == nil {
		return Line{}, nil
	}
	return Line{Text: s.shown.Title, ID: s.shown.ID}, nil
}
