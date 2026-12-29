// Package maker turns the current task into one made, or into none.
package maker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"aside/internal/core/book"
	"aside/internal/core/card"
	"aside/internal/core/privacy"
	"aside/internal/core/source"
)

// ErrNoCard means that nothing passed the checks. That is a normal day.
var ErrNoCard = errors.New("no card")

// Step names one of the three model calls behind a made.
type Step string

const (
	StepPick  Step = "pick"
	StepWrite Step = "write"
	StepCheck Step = "check"
)

// Request is one model call: text in, JSON text of the given shape out. The
// model gets no tools.
type Request struct {
	Step                  Step
	System, Prompt, Shape string
}

// Model answers a request. Each provider is one Model.
type Model interface {
	Ask(ctx context.Context, r Request) (string, error)
}

// Task is what the engine knows about the current work, already cleaned.
type Task struct {
	Ask          string
	Tools, Hints []string
}

// Maker turns a task into a made, or into ErrNoCard.
type Maker struct {
	Model     Model
	Library   source.Library
	Store     *book.Store
	PickLimit int
}

type topic struct {
	Page, URL, Field, Link string
	WhyNow                 string `json:"why_now"`
}

const (
	pastTopics    = 300
	whyNowLimit   = 80
	writtenTopics = 2 // how many topics of one pick may reach the writing step
)

func noCard(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrNoCard, fmt.Sprintf(format, args...))
}

func (m *Maker) ask(ctx context.Context, r Request, answer any) error {
	start := time.Now()
	raw, err := m.Model.Ask(ctx, r)
	log.Printf("%s took %.1fs", r.Step, time.Since(start).Seconds())
	if err != nil {
		return fmt.Errorf("%s: %w", r.Step, err)
	}
	if err := json.Unmarshal([]byte(raw), answer); err != nil {
		return fmt.Errorf("%s: the answer is not in the agreed shape: %w", r.Step, err)
	}
	return nil
}

// Make picks a topic, finds its source, writes the card and checks it. The card is not claimed yet.
func (m *Maker) Make(ctx context.Context, task Task, now time.Time) (card.Card, error) {
	ok, err := m.Store.CountPick(now, m.PickLimit)
	if err != nil {
		return card.Card{}, err
	}
	if !ok {
		return card.Card{}, noCard("the day's %d tries are used", m.PickLimit)
	}
	topics, err := m.pick(ctx, task)
	if err != nil {
		return card.Card{}, err
	}
	written := 0
	var reasons []string
	for _, t := range topics {
		made, isWritten, err := m.cardOn(ctx, task, t)
		if err == nil {
			return made, nil
		}
		if !errors.Is(err, ErrNoCard) {
			return card.Card{}, err
		}
		reasons = append(reasons, strings.TrimPrefix(err.Error(), ErrNoCard.Error()+": "))
		if isWritten {
			written++
		}
		if written == writtenTopics {
			break
		}
	}
	return card.Card{}, noCard("%s", strings.Join(reasons, "; "))
}

// cardOn makes the card for one topic, if it has a source page and was never
// shown. isWritten tells whether the costly writing step ran.
func (m *Maker) cardOn(ctx context.Context, task Task, t topic) (made card.Card, isWritten bool, err error) {
	if privacy.CarriesName(task.Ask, t.Page, t.URL) {
		return card.Card{}, false, noCard("a topic carried a name from the request")
	}
	page, err := m.Library.Find(ctx, t.Page, t.URL)
	if ctx.Err() != nil {
		return card.Card{}, false, ctx.Err()
	}
	if err != nil {
		return card.Card{}, false, noCard("%q: %v", t.Page+t.URL, err)
	}
	isUsed, err := m.Store.IsUsed(page.Topic)
	if err != nil {
		return card.Card{}, false, err
	}
	if isUsed {
		return card.Card{}, false, noCard("%q was shown before", page.Topic)
	}
	if made, err = m.write(ctx, task, t, page); err != nil {
		return card.Card{}, true, err
	}
	if err = m.check(ctx, made, t, page); err != nil {
		return card.Card{}, true, err
	}
	return made, true, nil
}

func (m *Maker) pick(ctx context.Context, task Task) ([]topic, error) {
	past, err := m.Store.Past(pastTopics)
	if err != nil {
		return nil, err
	}
	avoided, err := m.Store.Avoided()
	if err != nil {
		return nil, err
	}
	var used []string
	for _, c := range past {
		used = append(used, "- "+c.Topic+" ("+c.Title+")")
	}
	prompt := fmt.Sprintf("<request>\n%s\n</request>\n\nTools used so far: %s\nPrograms and file types: %s\n\nPast topics:\n%s\n\nThe person said these areas are not for them, so lean away from them: %s",
		inert(task.Ask), orNone(task.Tools, ", "), orNone(task.Hints, ", "), orNone(used, "\n"), orNone(avoided, ", "))
	var answer struct{ Topics []topic }
	if err := m.ask(ctx, Request{Step: StepPick, System: pickSystem, Prompt: prompt, Shape: pickShape}, &answer); err != nil {
		return nil, err
	}
	if len(answer.Topics) == 0 {
		return nil, noCard("nothing worth telling")
	}
	return answer.Topics[:min(3, len(answer.Topics))], nil
}

func (m *Maker) write(ctx context.Context, task Task, t topic, page source.Page) (card.Card, error) {
	prompt := fmt.Sprintf("Topic: %s\nThe general mechanism: %s\n\n<source>\n%s\n</source>", page.Topic, oneLine(t.Link), inert(page.Text))
	var problems []string
	for try := 0; try < 2; try++ {
		request := Request{Step: StepWrite, System: writeSystem, Prompt: prompt, Shape: writeShape}
		if len(problems) > 0 {
			request.Prompt += "\n\nYour last version broke these limits. Fix all of them:\n- " + strings.Join(problems, "\n- ")
		}
		var draft struct {
			Title, Body, More string
			Picture           []string
		}
		if err := m.ask(ctx, request, &draft); err != nil {
			return card.Card{}, err
		}
		made := card.Card{
			Topic: page.Topic, SourceName: page.Name, SourceURL: page.URL,
			Title: oneLine(draft.Title), Body: oneLine(draft.Body), More: oneLine(draft.More),
			Field:  fieldOf(t.Field, task.Ask, page.Text),
			WhyNow: privacy.Cut(oneLine(t.WhyNow), whyNowLimit),
		}
		for _, row := range draft.Picture {
			for _, line := range strings.Split(privacy.PlainText(row), "\n") {
				made.Picture = append(made.Picture, strings.TrimRight(line, " "))
			}
		}
		problems = made.Problems()
		for _, name := range privacy.Leaks(task.Ask, made.Text(), page.Text) {
			problems = append(problems, fmt.Sprintf("Do not use the name %q.", name))
		}
		if len(problems) == 0 {
			return made, nil
		}
		if try == 0 {
			raw, _ := json.Marshal(draft)
			prompt += "\n\n<last_version>\n" + string(raw) + "\n</last_version>"
		}
	}
	return card.Card{}, noCard("%q broke the limits twice: %s", page.Topic, strings.Join(problems, " "))
}

func (m *Maker) check(ctx context.Context, c card.Card, t topic, page source.Page) error {
	prompt := fmt.Sprintf("The current work: %s\nThe link: %s\n\n<card>\nTitle: %s\nPicture:\n%s\nBody: %s\nLonger version: %s\n</card>\n\n<source>\n%s\n</source>",
		c.WhyNow, oneLine(t.Link), c.Title, strings.Join(c.Picture, "\n"), c.Body, c.More, inert(page.Text))
	var answer struct {
		Supported, Linked bool
		WorthTelling      bool `json:"worth_telling"`
		Problem           string
	}
	if err := m.ask(ctx, Request{Step: StepCheck, System: checkSystem, Prompt: prompt, Shape: checkShape}, &answer); err != nil {
		return err
	}
	if !answer.Supported || !answer.Linked || !answer.WorthTelling {
		return noCard("%q failed the check (supported %v, linked %v, worth telling %v): %s",
			c.Topic, answer.Supported, answer.Linked, answer.WorthTelling, oneLine(answer.Problem))
	}
	return nil
}

var fieldShape = regexp.MustCompile(`^[a-z]+(?: [a-z]+){0,2}$`)

// fieldOf keeps a subject area only if it is one to three plain words. It is
// saved in the book, so a code name must not get through.
func fieldOf(field, ask, source string) string {
	field = strings.ToLower(strings.TrimSpace(field))
	if !fieldShape.MatchString(field) || len(field) > 30 || len(privacy.Leaks(ask, field, source)) > 0 {
		return ""
	}
	return field
}

// oneLine also repairs quotes, which models sometimes escape twice.
func oneLine(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(privacy.PlainText(text), `\"`, `"`)), " ")
}

// inert stops a page or a request from closing the tag that marks it as data.
func inert(text string) string { return strings.ReplaceAll(text, "</", "< /") }

func orNone(list []string, between string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, between)
}
