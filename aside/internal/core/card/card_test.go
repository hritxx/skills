package card_test

import (
	"strings"
	"testing"

	"aside/internal/core/card"
	"aside/internal/core/coretest"
)

func TestLimitsPassForAGoodCard(t *testing.T) {
	if got := coretest.GoodCard().Problems(); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestLimitsFindEachProblem(t *testing.T) {
	cases := map[string]struct {
		change func(*card.Card)
		want   string
	}{
		"long title":    {func(c *card.Card) { c.Title = strings.Repeat("a", 51) }, "title"},
		"no title":      {func(c *card.Card) { c.Title = "" }, "title"},
		"long body":     {func(c *card.Card) { c.Body = strings.Repeat("word ", 61) }, "body"},
		"no body":       {func(c *card.Card) { c.Body = " " }, "body"},
		"long more":     {func(c *card.Card) { c.More = strings.Repeat("word ", 121) }, "longer version"},
		"tall picture":  {func(c *card.Card) { c.Picture = make([]string, 7) }, "picture"},
		"wide picture":  {func(c *card.Card) { c.Picture = []string{strings.Repeat("─", 45)} }, "picture"},
		"emoji picture": {func(c *card.Card) { c.Picture = []string{"🐜 → 🌾"} }, "picture"},
		"banned word":   {func(c *card.Card) { c.Body = "This Leverages a trick." }, "leverage"},
		"banned phrase": {func(c *card.Card) { c.More = "In essence, it waits." }, "in essence"},
		"not just":      {func(c *card.Card) { c.Body = "It's not just a radio, it's a network." }, "not just"},
		"exclamation":   {func(c *card.Card) { c.Title = "Ants did it!" }, "exclamation"},
		"question":      {func(c *card.Card) { c.Body = "Why wait? Because of clashes." }, "question"},
		"long dash":     {func(c *card.Card) { c.Body = "They waited — then sent." }, "dash"},
		"says it's fun": {func(c *card.Card) { c.Body = "Interestingly, they waited." }, "interesting"},
	}
	for name, tc := range cases {
		c := coretest.GoodCard()
		tc.change(&c)
		if got := strings.ToLower(strings.Join(c.Problems(), "; ")); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q does not mention %q", name, got, tc.want)
		}
	}
}

func TestASubjectAlwaysHasTheSameColour(t *testing.T) {
	seen := map[int]bool{}
	for _, field := range []string{"biology", "networks", "computing", "history", "physics", "mathematics", "chemistry", "economics", "music", "medicine"} {
		n := card.ColourOf(field)
		if n < 1 || n > card.Colours || n != card.ColourOf(field) || n != card.ColourOf(" "+strings.ToUpper(field)) {
			t.Errorf("%s has colour %d", field, n)
		}
		seen[n] = true
	}
	if len(seen) < 4 {
		t.Errorf("ten subjects share %d colours", len(seen))
	}
	if card.ColourOf("") != 0 {
		t.Error("no subject means no colour")
	}
}

func TestWidthCountsColumnsAndNotLetters(t *testing.T) {
	for text, want := range map[string]int{"abc": 3, "→ ─": 3, "日本": 4, "e\u0301": 1, "": 0} {
		if got := card.Width(text); got != want {
			t.Errorf("%q is %d columns, want %d", text, got, want)
		}
	}
}
