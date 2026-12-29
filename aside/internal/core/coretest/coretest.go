// Package coretest holds the sample cards and the temporary store that the
// tests of several modules share.
package coretest

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"aside/internal/core/book"
	"aside/internal/core/card"
	"aside/internal/core/maker"
	"aside/internal/core/source"
)

// Noon is the moment most tests start at.
var Noon = time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)

// LongText repeats to a page that is long enough to be a source.
const LongText = "ALOHAnet was a computer network at the University of Hawaii. "

// GoodCard passes every check.
func GoodCard() card.Card {
	return card.Card{
		Topic:      "ALOHAnet",
		Title:      "Why retries wait a random moment",
		Field:      "networks",
		Body:       "In 1971 the University of Hawaii began linking its islands by radio. When two computers sent at once, both messages were lost. So each one waited a random moment and tried again.",
		Picture:    []string{"same wait     A ──✕   A ──✕", "random wait   A ──✕   A ──✓"},
		More:       "Norman Abramson led the project. Every island shared one radio channel and nobody took turns.",
		WhyNow:     "Your agent is adding a retry to a payment call",
		SourceName: "Wikipedia, ALOHAnet",
		SourceURL:  "https://en.wikipedia.org/wiki/ALOHAnet",
	}
}

// CardOn is a good card on another topic.
func CardOn(topic string) card.Card {
	c := GoodCard()
	c.Topic = topic
	c.Title = "About " + topic
	return c
}

// OpenStore opens a store that closes when the test ends.
func OpenStore(t *testing.T, folder string) *book.Store {
	t.Helper()
	s, err := book.Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// Model answers each step from a list and keeps the prompts it was given.
type Model struct {
	Picks, Writes, Checks []string
	Prompts               map[maker.Step][]string
}

func (m *Model) Ask(_ context.Context, r maker.Request) (string, error) {
	if m.Prompts == nil {
		m.Prompts = map[maker.Step][]string{}
	}
	m.Prompts[r.Step] = append(m.Prompts[r.Step], r.System+"\n"+r.Prompt)
	list := map[maker.Step]*[]string{maker.StepPick: &m.Picks, maker.StepWrite: &m.Writes, maker.StepCheck: &m.Checks}[r.Step]
	if len(*list) == 0 {
		return "", errors.New("no answer left")
	}
	answer := (*list)[0]
	if len(*list) > 1 {
		*list = (*list)[1:]
	}
	return answer, nil
}

// Library holds pages by name.
type Library map[string]source.Page

func (l Library) Find(_ context.Context, name, _ string) (source.Page, error) {
	if page, ok := l[name]; ok {
		return page, nil
	}
	return source.Page{}, source.ErrNone
}

// Aloha is a source page for GoodCard.
func Aloha() source.Page {
	return source.Page{Topic: "ALOHAnet", Name: "Wikipedia, ALOHAnet", URL: "https://en.wikipedia.org/wiki/ALOHAnet", Text: strings.Repeat(LongText, 20)}
}

// PickOf is an answer to the picking step.
func PickOf(pages ...string) string {
	var topics []map[string]string
	for _, page := range pages {
		topics = append(topics, map[string]string{"page": page, "url": "", "field": "Networks", "link": "Senders wait a random time after a clash", "why_now": "Your agent is adding a retry"})
	}
	raw, _ := json.Marshal(map[string]any{"topics": topics})
	return string(raw)
}

// DraftOf is an answer to the writing step.
func DraftOf(c card.Card) string {
	raw, _ := json.Marshal(map[string]any{"title": c.Title, "picture": c.Picture, "body": c.Body, "more": c.More})
	return string(raw)
}

// AllGood is an answer to the checking step that lets the card pass.
const AllGood = `{"supported":true,"linked":true,"worth_telling":true,"problem":""}`
