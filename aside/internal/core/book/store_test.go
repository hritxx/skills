package book_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aside/internal/core/book"
	"aside/internal/core/card"
	"aside/internal/core/coretest"
)

func claim(t *testing.T, s *book.Store, topic string, now time.Time, limit int) bool {
	t.Helper()
	_, ok, err := s.Claim(coretest.CardOn(topic), now, limit)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestATopicIsClaimedOnce(t *testing.T) {
	s := coretest.OpenStore(t, t.TempDir())
	if !claim(t, s, "ALOHAnet", coretest.Noon, 4) {
		t.Fatal("first claim refused")
	}
	if claim(t, s, "ALOHAnet", coretest.Noon.AddDate(1, 0, 0), 4) {
		t.Error("claimed again a year later")
	}
	if claim(t, s, "alohanet", coretest.Noon, 4) {
		t.Error("claimed again with other capitals")
	}
}

func TestDailyLimitStartsAgainNextDay(t *testing.T) {
	s := coretest.OpenStore(t, t.TempDir())
	for i := range 2 {
		if !claim(t, s, fmt.Sprint("t", i), coretest.Noon, 2) {
			t.Fatal("refused below the limit")
		}
	}
	if claim(t, s, "t2", coretest.Noon, 2) {
		t.Error("went past the limit")
	}
	if !claim(t, s, "t2", coretest.Noon.AddDate(0, 0, 1), 2) {
		t.Error("refused the next day, or a refusal used up the topic")
	}
}

func TestEightProgramsCompeting(t *testing.T) {
	dir := t.TempDir()
	coretest.OpenStore(t, dir)
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, err := book.Open(dir)
			if err != nil {
				t.Error(err)
				return
			}
			defer s.Close()
			for i := range 6 {
				_, ok, err := s.Claim(coretest.CardOn(fmt.Sprint("t", i)), coretest.Noon, 4)
				if err != nil {
					t.Error(err)
				}
				if ok {
					won.Add(1)
				}
			}
		})
	}
	wg.Wait()
	if won.Load() != 4 {
		t.Errorf("%d claims, want 4", won.Load())
	}
}

func TestPickCallsStopAtTheDailyLimit(t *testing.T) {
	s := coretest.OpenStore(t, t.TempDir())
	for i := range 4 {
		ok, err := s.CountPick(coretest.Noon, 3)
		if err != nil {
			t.Fatal(err)
		}
		if ok != (i < 3) {
			t.Errorf("pick %d: %v", i, ok)
		}
	}
	if ok, _ := s.CountPick(coretest.Noon.AddDate(0, 0, 1), 3); !ok {
		t.Error("refused the next day")
	}
}

func TestClaimsComeBackFromTheBook(t *testing.T) {
	dir := t.TempDir()
	s := coretest.OpenStore(t, dir)
	claim(t, s, "ALOHAnet", coretest.Noon, 4)
	s.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "state.db*"))
	for _, f := range files {
		os.Remove(f)
	}
	s = coretest.OpenStore(t, dir)
	if claim(t, s, "ALOHAnet", coretest.Noon, 4) {
		t.Error("claimed again after the database was lost")
	}
	today, _ := s.Today(coretest.Noon)
	if len(today) != 1 || today[0].Title != "About ALOHAnet" || today[0].Body != coretest.GoodCard().Body {
		t.Errorf("got %+v", today)
	}
}

func TestTheBookHoldsTheCardWithoutWhyNow(t *testing.T) {
	dir := t.TempDir()
	s := coretest.OpenStore(t, dir)
	shown, _, err := s.Claim(coretest.GoodCard(), coretest.Noon, 4)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "book", "cards", "alohanet.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"title: Why retries wait a random moment\n", "topic: ALOHAnet\n", "field: networks\n", "source: https://en.wikipedia.org/wiki/ALOHAnet\n", "date: 2026-12-24\n", shown.Body, "random wait   A ──✕   A ──✓"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "payment call") {
		t.Error("why now is in the book")
	}
	back, err := book.ReadCards(filepath.Join(dir, "book"))
	if err != nil || len(back) != 1 {
		t.Fatal(back, err)
	}
	want := shown
	want.WhyNow = ""
	if fmt.Sprintf("%+v", back[0]) != fmt.Sprintf("%+v", want) {
		t.Errorf("got  %+v\nwant %+v", back[0], want)
	}
}

func TestTwoTopicsWithOneFileName(t *testing.T) {
	dir := t.TempDir()
	s := coretest.OpenStore(t, dir)
	claim(t, s, "C++", coretest.Noon, 4)
	claim(t, s, "C", coretest.Noon, 4)
	back, _ := book.ReadCards(filepath.Join(dir, "book"))
	if len(back) != 2 {
		t.Errorf("%d cards in the book, want 2", len(back))
	}
}

func TestTitlesWithYamlSignsSurvive(t *testing.T) {
	dir := t.TempDir()
	s := coretest.OpenStore(t, dir)
	c := coretest.GoodCard()
	c.Title = `"Lazy": the # rule`
	s.Claim(c, coretest.Noon, 4)
	back, _ := book.ReadCards(filepath.Join(dir, "book"))
	if len(back) != 1 || back[0].Title != c.Title {
		t.Errorf("got %+v", back)
	}
}

func TestOpenedLatestAndAvoided(t *testing.T) {
	s := coretest.OpenStore(t, t.TempDir())
	if _, ok, _ := s.Latest(); ok {
		t.Error("a latest card in an empty store")
	}
	first, _, _ := s.Claim(coretest.CardOn("one"), coretest.Noon, 4)
	s.Claim(coretest.CardOn("two"), coretest.Noon.Add(time.Minute), 4)
	latest, ok, err := s.Latest()
	if err != nil || !ok || latest.Topic != "two" {
		t.Errorf("latest %+v %v", latest, err)
	}
	if err := s.MarkOpened(first.ID); err != nil {
		t.Fatal(err)
	}
	today, _ := s.Today(coretest.Noon)
	if len(today) != 2 || !today[0].Opened || today[1].Opened || today[0].WhyNow == "" {
		t.Errorf("today %+v", today)
	}
	if err := s.Avoid(first.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Avoided(); strings.Join(got, ",") != "networks" {
		t.Errorf("avoided %q", got)
	}
}

func TestATopicIsNotUsedUpWhenTheBookCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	s := coretest.OpenStore(t, dir)
	blocked := filepath.Join(dir, "book")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Claim(coretest.CardOn("one"), coretest.Noon, 1); ok || err == nil {
		t.Fatalf("claimed %v, %v", ok, err)
	}
	os.Remove(blocked)
	if !claim(t, s, "one", coretest.Noon, 1) {
		t.Error("the failed try used up the topic or the day")
	}
}

func TestAnEscapedTerminalCodeInACardFileIsRemoved(t *testing.T) {
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "cards"), 0o700); err != nil {
		t.Fatal(err)
	}
	text := "---\ntitle: \"Ants \\u001b]0;owned\\u0007\\u001b[31mred\\nnext\"\ntopic: Ants\nsource_name: \"a\\u009b2Jb\"\n---\n\nBody.\n"
	if err := os.WriteFile(filepath.Join(folder, "cards", "ants.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cards, err := book.ReadCards(folder)
	if err != nil || len(cards) != 1 {
		t.Fatal(cards, err)
	}
	if cards[0].Title != "Ants red next" || cards[0].SourceName != "ab" {
		t.Errorf("title %q, source %q", cards[0].Title, cards[0].SourceName)
	}
}

func TestCardsAreNumberedInTheOrderTheyWereShown(t *testing.T) {
	home := t.TempDir()
	s := coretest.OpenStore(t, home)
	for i, topic := range []string{"A", "B", "C"} {
		// A and B are shown at the same moment.
		if _, ok, err := s.Claim(coretest.CardOn(topic), coretest.Noon.Add(time.Duration(i/2)*time.Hour), 10); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	cards, err := s.Today(coretest.Noon)
	if err != nil || len(cards) != 3 {
		t.Fatal(err, len(cards))
	}
	for i, c := range cards {
		if c.Number != i+1 || c.Colour != card.ColourOf(c.Field) || c.Colour == 0 {
			t.Errorf("card %s has number %d and colour %d", c.Topic, c.Number, c.Colour)
		}
	}
	if last, _, _ := s.Latest(); last.Number != 3 {
		t.Errorf("the latest card has number %d", last.Number)
	}
	raw, err := os.ReadFile(filepath.Join(home, "book", "cards", cards[0].ID+".md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "number") || strings.Contains(string(raw), "colour") {
		t.Errorf("the book holds what can be counted again:\n%s", raw)
	}
}
