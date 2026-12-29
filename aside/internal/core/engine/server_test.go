package engine

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"aside/internal/core/coretest"
	"aside/internal/core/maker"
)

func call(t *testing.T, h http.Handler, method, path, body string) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	raw, _ := io.ReadAll(w.Body)
	return w.Code, string(raw)
}

func TestUsageCountsTheDay(t *testing.T) {
	b := newBench(t)
	b.settings.TriesPerDay = 9
	b.send("work_started", "s")
	b.wait(10 * time.Second)
	b.line("s")
	if _, err := b.Store.CountPick(b.now, 9); err != nil {
		t.Fatal(err)
	}
	if _, raw := call(t, b.Handler(), "GET", "/usage", ""); strings.TrimSpace(raw) != `{"cards":1,"card_limit":4,"tries":1,"try_limit":9}` {
		t.Errorf("got %s", raw)
	}
}

func TestTheSocketTellsTheWholeStory(t *testing.T) {
	b := newBench(t)
	h := b.Handler()
	if code, _ := call(t, h, "GET", "/latest", ""); code != http.StatusNotFound {
		t.Errorf("latest in an empty store: %d", code)
	}
	if code, _ := call(t, h, "POST", "/moment", `{"v":1,"kind":"work_started","agent":"x","session":"s","ask":"add a retry"}`); code != http.StatusNoContent {
		t.Errorf("moment: %d", code)
	}
	b.wait(10 * time.Second)
	_, raw := call(t, h, "GET", "/line?session=s&surface=native", "")
	var line Line
	if err := json.Unmarshal([]byte(raw), &line); err != nil || line.Text != "About topic 1" || line.ID != "topic-1" {
		t.Fatalf("line %s", raw)
	}
	if _, raw = call(t, h, "GET", "/today", ""); !strings.Contains(raw, `"opened":false`) {
		t.Errorf("today %s", raw)
	}
	if _, raw = call(t, h, "GET", "/card/topic-1", ""); !strings.Contains(raw, "Hawaii") || !strings.Contains(raw, "payment call") {
		t.Errorf("card %s", raw)
	}
	if _, raw = call(t, h, "GET", "/today", ""); !strings.Contains(raw, `"opened":true`) {
		t.Errorf("today after opening %s", raw)
	}
	if code, _ := call(t, h, "POST", "/not-for-me/topic-1", ""); code != http.StatusNoContent {
		t.Errorf("not for me: %d", code)
	}
	if fields, _ := b.Store.Avoided(); len(fields) != 1 {
		t.Errorf("avoided %q", fields)
	}
	if code, _ := call(t, h, "GET", "/card/none", ""); code != http.StatusNotFound {
		t.Errorf("unknown card: %d", code)
	}
}

func TestABadMomentGetsTheSameAnswer(t *testing.T) {
	h := newBench(t).Handler()
	for _, body := range []string{"", "{", `{"v":"x"}`, strings.Repeat("a", 1<<20)} {
		if code, _ := call(t, h, "POST", "/moment", body); code != http.StatusNoContent {
			t.Errorf("%.10q: %d", body, code)
		}
	}
}

func TestPrivateDetailsAppearNowhere(t *testing.T) {
	home := t.TempDir()
	store := coretest.OpenStore(t, home)
	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
	mk := &maker.Maker{Model: m, Library: coretest.Library{"ALOHAnet": coretest.Aloha()}, Store: store, PickLimit: 12}
	b := &bench{now: coretest.Noon}
	b.Engine = New(store, Settings{CardsPerDay: 4}, mk.Make)
	b.Engine.now = func() time.Time { return b.now }
	b.Engine.background = func(work func()) { work() }
	h := b.Handler()

	secrets := []string{"sk-live-abcdefghij0123456789", "quillon@corp.example", "/Users/quillon/hidden-project/pay.go"}
	body, _ := json.Marshal(Moment{V: 1, Kind: "work_started", Session: "s", Ask: "add a retry " + strings.Join(secrets, " "), Hints: secrets})
	call(t, h, "POST", "/moment", string(body))
	hints, _ := json.Marshal(Moment{V: 1, Kind: "tool_used", Session: "s", Tool: secrets[2], Hints: secrets})
	call(t, h, "POST", "/moment", string(hints))
	b.wait(10 * time.Second)
	_, seen := call(t, h, "GET", "/line?session=s", "")
	if !strings.Contains(seen, "Why retries") {
		t.Fatalf("no line, so nothing was tested: %s", seen)
	}
	_, card := call(t, h, "GET", "/latest", "")
	seen += card
	for _, prompts := range m.Prompts {
		seen += strings.Join(prompts, "\n")
	}
	store.Close()
	filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			raw, _ := os.ReadFile(path)
			seen += string(raw)
		}
		return nil
	})
	for _, secret := range append(secrets, "quillon", "hidden-project", "sk-live") {
		if strings.Contains(seen, secret) {
			t.Errorf("%q got through", secret)
		}
	}
}

// The engine must work the same for every agent, so it must not know any.
func TestTheEngineNamesNoAgent(t *testing.T) {
	names := regexp.MustCompile(`(?i)claude|anthropic|codex|openai|antigravity|gemini|grok|copilot|opencode`)
	files, err := filepath.Glob("../*/*.go")
	if err != nil || len(files) < 15 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if found := names.FindAllString(string(raw), -1); found != nil {
			t.Errorf("%s names %q", file, found)
		}
	}
}

func TestServeAnswersOnAPrivateSocketAndStopsWhenIdle(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "aside") // a socket path must be short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	b := newBench(t)
	done := make(chan error, 1)
	go func() { done <- b.Serve(context.Background(), home, 300*time.Millisecond) }()

	client := SocketClient(home)
	var answer *http.Response
	for range 50 {
		if answer, err = client.Get("http://aside/health"); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	answer.Body.Close()
	info, err := os.Stat(SocketPath(home))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("socket %v %v", info.Mode(), err)
	}
	if folder, _ := os.Stat(filepath.Dir(SocketPath(home))); folder.Mode().Perm() != 0o700 {
		t.Errorf("folder %v", folder.Mode())
	}
	if err := b.Serve(context.Background(), home, time.Second); err != ErrRunning {
		t.Errorf("a second engine: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the engine did not stop when idle")
	}
}
