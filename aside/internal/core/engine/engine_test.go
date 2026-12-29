package engine

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"aside/internal/core/card"
	"aside/internal/core/coretest"
	"aside/internal/core/maker"
)

// bench is an engine whose clock and background work the test controls.
type bench struct {
	*Engine
	now   time.Time
	made  int
	tasks []maker.Task
	next  func() (card.Card, error)
}

func newBench(t *testing.T) *bench {
	b := &bench{now: coretest.Noon}
	b.next = func() (card.Card, error) { return coretest.CardOn(fmt.Sprint("topic ", b.made)), nil }
	b.Engine = New(coretest.OpenStore(t, t.TempDir()), Settings{CardsPerDay: 4}, func(_ context.Context, task maker.Task, _ time.Time) (card.Card, error) {
		b.made++
		b.tasks = append(b.tasks, task)
		return b.next()
	})
	b.Engine.now = func() time.Time { return b.now }
	b.Engine.background = func(work func()) { work() }
	return b
}

func (b *bench) wait(d time.Duration) {
	for range int(d / time.Second) {
		b.now = b.now.Add(time.Second)
		b.Tick()
	}
}

func (b *bench) send(kind, session string) {
	b.Take(Moment{V: 1, Kind: kind, Agent: "any", Session: session, Ask: "add a retry"})
}

func (b *bench) line(session string) string {
	l, err := b.Line(session, "native")
	if err != nil {
		return err.Error()
	}
	return l.Text
}

func TestAShortTurnCostsNothing(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	b.wait(3 * time.Second)
	b.send("work_ended", "s")
	b.wait(20 * time.Second)
	if b.made != 0 || b.line("s") != "" {
		t.Errorf("made %d, line %q", b.made, b.line("s"))
	}
}

func TestTheLineWaitsTenSecondsAndStaysAfterTheWork(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	b.wait(9 * time.Second)
	if got := b.line("s"); got != "" {
		t.Errorf("early line %q", got)
	}
	b.wait(time.Second)
	if got := b.line("s"); got != "About topic 1" {
		t.Errorf("line %q", got)
	}
	b.send("work_ended", "s")
	b.wait(time.Hour)
	if got := b.line("s"); got != "About topic 1" {
		t.Errorf("the line left with the work: %q", got)
	}
	b.send("work_started", "s")
	if got := b.line("s"); got != "" {
		t.Errorf("the line stayed after the next message: %q", got)
	}
}

func TestAnOpenedCardTakesItsLineAway(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	b.wait(10 * time.Second)
	b.line("s")
	call(t, b.Handler(), "GET", "/card/topic-1", "")
	if got := b.line("s"); got != "" {
		t.Errorf("line %q", got)
	}
}

func TestAFailureDoesNotHideTheLineOnceTheReplyIsDone(t *testing.T) {
	for _, kind := range []string{"tool_failed", "needs_user"} {
		b := newBench(t)
		b.send("work_started", "s")
		b.wait(10 * time.Second)
		b.line("s")
		b.send(kind, "s")
		b.send("work_ended", "s")
		if b.line("s") == "" {
			t.Errorf("%s: the line did not come back", kind)
		}
	}
}

func TestWhatHappensAfterTheReplyDoesNotTouchTheLine(t *testing.T) {
	for _, isInterrupted := range []bool{false, true} {
		b := newBench(t)
		b.send("work_started", "s")
		b.wait(10 * time.Second)
		b.line("s")
		b.Take(Moment{V: 1, Kind: "work_ended", Session: "s", Interrupted: isInterrupted})
		for _, kind := range []string{"needs_user", "tool_used"} { // a dialog that the user opened, a late result
			b.send(kind, "s")
			if got := b.line("s"); (got == "") != isInterrupted {
				t.Errorf("interrupted %v, then %s: line %q", isInterrupted, kind, got)
			}
		}
	}
}

func TestAViewerPrefersWorkThatIsGoingOn(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "old")
	b.wait(10 * time.Second)
	viewer := func() string { l, _ := b.Line("", "viewer"); return l.Text }
	if viewer() != "About topic 1" {
		t.Fatal("no line")
	}
	b.send("work_ended", "old")
	b.send("work_started", "new")
	b.wait(5 * time.Second)
	if got := viewer(); got != "About topic 1" {
		t.Errorf("the old line left before there was a new one: %q", got)
	}
	b.wait(5 * time.Second)
	if got := viewer(); got != "About topic 2" {
		t.Errorf("line %q", got)
	}
}

func TestAViewerDoesNotRepeatALineThatAnAgentKeepsOnScreen(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	b.wait(10 * time.Second)
	b.line("s")
	b.send("work_ended", "s")
	b.wait(time.Minute) // the agent has the line and does not ask again
	if l, _ := b.Line("", "viewer"); l.Text != "" {
		t.Errorf("the viewer repeated %q", l.Text)
	}
}

func TestAFullDaySaysSoInTheLog(t *testing.T) {
	var out strings.Builder
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	b := newBench(t)
	for i := range 5 {
		s := fmt.Sprint("s", i)
		b.send("work_started", s)
		b.wait(20 * time.Second)
		b.line(s)
	}
	if n := strings.Count(out.String(), "no card: the day's 4 cards are used"); n != 1 {
		t.Errorf("said %d times:\n%s", n, out.String())
	}
}

func TestATopicIsUsedOnlyWhenItsLineIsAskedFor(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	b.wait(30 * time.Second)
	if today, _ := b.Store.Today(b.now); len(today) != 0 {
		t.Error("claimed before any surface asked")
	}
	b.line("s")
	if today, _ := b.Store.Today(b.now); len(today) != 1 {
		t.Error("not claimed when shown")
	}
}

func TestAFailureOrAQuestionHidesTheLine(t *testing.T) {
	for _, kind := range []string{"tool_failed", "needs_user"} {
		b := newBench(t)
		b.send("work_started", "s")
		b.wait(10 * time.Second)
		b.send(kind, "s")
		if got := b.line("s"); got != "" {
			t.Errorf("%s: line %q", kind, got)
		}
		if today, _ := b.Store.Today(b.now); len(today) != 0 {
			t.Errorf("%s: a hidden line used up its topic", kind)
		}
		b.send("tool_used", "s")
		if b.line("s") == "" {
			t.Errorf("%s: the line did not come back", kind)
		}
	}
}

func TestAnInterruptedTurnShowsNothing(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	b.wait(10 * time.Second)
	b.line("s")
	b.Take(Moment{V: 1, Kind: "work_ended", Session: "s", Interrupted: true})
	if got := b.line("s"); got != "" {
		t.Errorf("line %q", got)
	}
}

func TestALateCardWaitsForTheNextTurnInItsSession(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	b.wait(5 * time.Second)
	b.send("work_ended", "s")
	b.wait(60 * time.Second)
	b.send("work_started", "other")
	b.send("work_started", "s")
	b.wait(10 * time.Second)
	if got := b.line("s"); got != "About topic 1" {
		t.Errorf("line %q", got)
	}
	if got := b.line("other"); got == "About topic 1" {
		t.Error("the card went to another session")
	}
}

func TestOneTurnShowsOneCard(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "s")
	for range 60 {
		b.wait(5 * time.Second)
		if got := b.line("s"); b.now.Sub(coretest.Noon) >= 10*time.Second && got != "About topic 1" {
			t.Fatalf("line %q", got)
		}
	}
	if b.made != 1 {
		t.Errorf("made %d cards", b.made)
	}
}

func TestTheDailyLimitCoversAllSessions(t *testing.T) {
	b := newBench(t)
	shown := 0
	for i := range 7 {
		s := fmt.Sprint("s", i)
		b.send("work_started", s)
		b.wait(10 * time.Second)
		if b.line(s) != "" {
			shown++
		}
	}
	if shown != 4 || b.made != 4 {
		t.Errorf("shown %d, made %d, want 4 and 4", shown, b.made)
	}
}

func TestTwoSessionsWithTheSameTopic(t *testing.T) {
	b := newBench(t)
	b.next = func() (card.Card, error) { return coretest.CardOn("same"), nil }
	b.send("work_started", "a")
	b.send("work_started", "b")
	b.wait(10 * time.Second)
	first, second := b.line("a"), b.line("b")
	if (first == "") == (second == "") {
		t.Errorf("a %q, b %q: want exactly one", first, second)
	}
}

func TestTheSameEventTwiceCountsOnce(t *testing.T) {
	b := newBench(t)
	start := Moment{V: 1, Kind: "work_started", Session: "s", Key: "k1"}
	b.Take(start)
	b.wait(10 * time.Second)
	b.line("s")
	b.Take(start)
	if b.line("s") == "" {
		t.Error("a repeated event started the turn again")
	}
}

func TestTheEnginesOwnSessionsAreIgnored(t *testing.T) {
	b := newBench(t)
	b.Take(Moment{V: 1, Kind: "work_started", Session: "s", Own: true})
	b.wait(20 * time.Second)
	if b.made != 0 {
		t.Error("made a card for its own model call")
	}
}

func TestTheEngineCleansWhatASensorSends(t *testing.T) {
	b := newBench(t)
	b.Take(Moment{V: 1, Kind: "work_started", Session: "s", Ask: "fix /Users/sam/x.go for sam@corp.example"})
	b.Take(Moment{V: 1, Kind: "tool_used", Session: "s", Tool: "shell", Hints: []string{"rg", "/Users/sam/bin/x"}})
	b.wait(5 * time.Second)
	got := b.tasks[0]
	if got.Ask != "fix for" || fmt.Sprint(got.Tools, got.Hints) != "[shell] [rg]" {
		t.Errorf("got %+v", got)
	}
}

func TestAViewerStaysQuietWhereTheAgentDrawsTheLine(t *testing.T) {
	b := newBench(t)
	b.send("work_started", "native")
	b.wait(10 * time.Second)
	b.line("native")
	if l, _ := b.Line("", "viewer"); l.Text != "" {
		t.Errorf("the viewer repeated %q", l.Text)
	}
	b.send("work_started", "plain")
	b.wait(10 * time.Second)
	b.line("native")
	if l, _ := b.Line("", "viewer"); l.Text != "About topic 2" {
		t.Errorf("viewer line %q", l.Text)
	}
}

func TestAnUnknownMomentIsIgnored(t *testing.T) {
	b := newBench(t)
	b.Take(Moment{V: 2, Kind: "work_started", Session: "s"})
	b.Take(Moment{V: 1, Kind: "work_started"})
	b.Take(Moment{V: 1, Kind: "tool_used", Session: "never started"})
	b.wait(20 * time.Second)
	if b.made != 0 {
		t.Error("made a card")
	}
}
