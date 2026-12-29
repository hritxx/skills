package maker_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"aside/internal/core/coretest"
	"aside/internal/core/maker"
	"aside/internal/core/source"
)

func newMaker(t *testing.T, m maker.Model) *maker.Maker {
	return &maker.Maker{Model: m, Library: coretest.Library{"ALOHAnet": coretest.Aloha(), "Pure ALOHA": coretest.Aloha()}, Store: coretest.OpenStore(t, t.TempDir()), PickLimit: 12}
}

var retryTask = maker.Task{Ask: "add a retry to acme_pay", Tools: []string{"edit"}, Hints: []string{".ts"}}

func TestAGoodCardComesOut(t *testing.T) {
	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
	made, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon)
	if err != nil {
		t.Fatal(err)
	}
	if made.Topic != "ALOHAnet" || made.Title != coretest.GoodCard().Title || made.Field != "networks" || made.WhyNow != "Your agent is adding a retry" || made.SourceURL != coretest.Aloha().URL {
		t.Errorf("got %+v", made)
	}
}

func TestOnlyThePickingStepSeesTheRequest(t *testing.T) {
	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
	if _, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Prompts[maker.StepPick][0], "acme_pay") {
		t.Error("the picking step did not get the request")
	}
	if strings.Contains(m.Prompts[maker.StepWrite][0], "acme_pay") {
		t.Error("the writing step saw the request")
	}
}

func TestAUsedTopicUnderAnotherNameIsSkipped(t *testing.T) {
	m := &coretest.Model{Picks: []string{coretest.PickOf("Pure ALOHA")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
	mk := newMaker(t, m)
	mk.Store.Claim(coretest.GoodCard(), coretest.Noon, 4)
	if made, err := mk.Make(context.Background(), retryTask, coretest.Noon); !errors.Is(err, maker.ErrNoCard) {
		t.Errorf("got %+v, %v", made, err)
	}
	if len(m.Prompts[maker.StepWrite]) != 0 {
		t.Error("a used topic was written")
	}
	if !strings.Contains(m.Prompts[maker.StepPick][0], "ALOHAnet") {
		t.Error("the picking step was not told about past topics")
	}
}

func TestTheFirstTopicWithASourceWins(t *testing.T) {
	m := &coretest.Model{Picks: []string{coretest.PickOf("No such page", "ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
	if _, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon); err != nil {
		t.Error(err)
	}
}

func TestOneRewriteIsAllowed(t *testing.T) {
	bad := coretest.GoodCard()
	bad.Title = "Delve into it!"
	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(bad), coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
	if _, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Prompts[maker.StepWrite][1], `Do not use "delve"`) {
		t.Error("the writer was not told what to fix")
	}

	m = &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(bad)}, Checks: []string{coretest.AllGood}}
	if _, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon); !errors.Is(err, maker.ErrNoCard) {
		t.Errorf("got %v", err)
	}
	if n := len(m.Prompts[maker.StepWrite]); n != 2 {
		t.Errorf("%d writes, want 2", n)
	}
}

func TestAPrivateNameInTheCardIsRefused(t *testing.T) {
	leak := coretest.GoodCard()
	leak.Body = "Your acme_pay code waits a random moment."
	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(leak)}, Checks: []string{coretest.AllGood}}
	if made, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon); !errors.Is(err, maker.ErrNoCard) {
		t.Errorf("got %+v, %v", made, err)
	}
}

func TestNoCardWhenACheckFailsOrNothingFits(t *testing.T) {
	cases := map[string]*coretest.Model{
		"unsupported": {Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{`{"supported":false,"linked":true,"worth_telling":true,"problem":"wrong year"}`}},
		"not linked":  {Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{`{"supported":true,"linked":false,"worth_telling":true,"problem":""}`}},
		"dull":        {Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{`{"supported":true,"linked":true,"worth_telling":false,"problem":""}`}},
		"empty check": {Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{`{}`}},
		"none":        {Picks: []string{coretest.PickOf()}},
		"no source":   {Picks: []string{coretest.PickOf("No such page")}},
	}
	for name, m := range cases {
		if made, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon); !errors.Is(err, maker.ErrNoCard) {
			t.Errorf("%s: %+v, %v", name, made, err)
		}
	}
}

func TestPickCallsAreCounted(t *testing.T) {
	m := &coretest.Model{Picks: []string{coretest.PickOf()}}
	mk := newMaker(t, m)
	mk.PickLimit = 2
	for range 4 {
		mk.Make(context.Background(), retryTask, coretest.Noon)
	}
	if n := len(m.Prompts[maker.StepPick]); n != 2 {
		t.Errorf("%d pick calls, want 2", n)
	}
}

func TestTerminalCodesNeverReachTheCard(t *testing.T) {
	dirty := coretest.GoodCard()
	dirty.Title = "Why \x1b[31mretries wait"
	dirty.Picture = []string{"a\x1b]0;x\x07b"}
	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(dirty)}, Checks: []string{coretest.AllGood}}
	made, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon)
	if err != nil {
		t.Fatal(err)
	}
	if made.Title != "Why retries wait" || made.Picture[0] != "ab" {
		t.Errorf("got %q %q", made.Title, made.Picture)
	}
}

func TestTheNextTopicIsTriedWhenOneFailsTheCheck(t *testing.T) {
	const wrong = `{"supported":false,"linked":true,"worth_telling":true,"problem":"wrong year"}`
	other := coretest.Aloha()
	other.Topic = "Ethernet"
	third := coretest.Aloha()
	third.Topic = "Token Ring"
	library := coretest.Library{"ALOHAnet": coretest.Aloha(), "Ethernet": other, "Token Ring": third}

	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet", "Ethernet")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{wrong, coretest.AllGood}}
	mk := newMaker(t, m)
	mk.Library = library
	made, err := mk.Make(context.Background(), retryTask, coretest.Noon)
	if err != nil || made.Topic != "Ethernet" {
		t.Errorf("got %+v, %v", made, err)
	}

	m = &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet", "Ethernet", "Token Ring")}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{wrong}}
	mk = newMaker(t, m)
	mk.Library = library
	if _, err := mk.Make(context.Background(), retryTask, coretest.Noon); !errors.Is(err, maker.ErrNoCard) {
		t.Errorf("got %v", err)
	}
	if n := len(m.Prompts[maker.StepWrite]); n != 2 {
		t.Errorf("%d topics were written, want at most 2", n)
	}
}

func TestQuotesEscapedTwiceAreRepaired(t *testing.T) {
	c := coretest.GoodCard()
	c.More = `Short for \"half-versed sine\".`
	m := &coretest.Model{Picks: []string{coretest.PickOf("ALOHAnet")}, Writes: []string{coretest.DraftOf(c)}, Checks: []string{coretest.AllGood}}
	made, err := newMaker(t, m).Make(context.Background(), retryTask, coretest.Noon)
	if err != nil || made.More != `Short for "half-versed sine".` {
		t.Errorf("got %q, %v", made.More, err)
	}
}

// listeningLibrary keeps what would have been sent to a website.
type listeningLibrary struct {
	coretest.Library
	asked []string
}

func (l *listeningLibrary) Find(ctx context.Context, name, address string) (source.Page, error) {
	l.asked = append(l.asked, name+" "+address)
	return l.Library.Find(ctx, name, address)
}

func TestANameFromTheRequestIsNeverLookedUp(t *testing.T) {
	pick := `{"topics":[{"page":"acme_pay","url":""},{"page":"","url":"https://example.com/acme%5Fpay"},{"page":"UTF-16","url":""},{"page":"ALOHAnet","url":"","field":"networks"}]}`
	m := &coretest.Model{Picks: []string{pick}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
	mk := newMaker(t, m)
	library := &listeningLibrary{}
	mk.Library = library
	mk.Make(context.Background(), maker.Task{Ask: "add a UTF-16 retry to acme_pay"}, coretest.Noon)
	if got := strings.Join(library.asked, ","); got != "UTF-16 " {
		t.Errorf("looked up %q", got)
	}
}

func TestTheFieldCannotCarryAName(t *testing.T) {
	for _, field := range []string{"acme_pay", "my-shop", "Networks\nsecret: x", "work for quillon99", "my shop"} {
		pick, _ := json.Marshal(map[string]any{"topics": []map[string]string{{"page": "ALOHAnet", "field": field}}})
		m := &coretest.Model{Picks: []string{string(pick)}, Writes: []string{coretest.DraftOf(coretest.GoodCard())}, Checks: []string{coretest.AllGood}}
		made, err := newMaker(t, m).Make(context.Background(), maker.Task{Ask: "fix acme_pay in my-shop for quillon99"}, coretest.Noon)
		if err != nil || made.Field != "" {
			t.Errorf("%q gave %q, %v", field, made.Field, err)
		}
	}
}
