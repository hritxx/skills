// Package book keeps every card that was shown. The Markdown files are the
// lasting record. The database adds what must stay on this computer.
package book

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"aside/internal/core/card"
	"aside/internal/core/privacy"
)

var (
	notSlug   = regexp.MustCompile(`[^a-z0-9]+`)
	plainYAML = regexp.MustCompile(`^[A-Za-z0-9][^#\\"\x60]*$`)
)

const moreHeading = "## More"

// slug makes a file name from a topic, or from the title when the topic is a
// web address.
func slug(c card.Card) string {
	name := c.Topic
	if strings.Contains(name, "://") {
		name = c.Title
	}
	name = strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(name) > 60 {
		name = strings.Trim(name[:60], "-")
	}
	if name == "" {
		return "card"
	}
	return name
}

// writeCard saves the card as one Markdown file. WhyNow describes the user's
// work, so it is left out.
func writeCard(book string, c card.Card) error {
	var b strings.Builder
	b.WriteString("---\n")
	for _, line := range [][2]string{{"title", c.Title}, {"topic", c.Topic}, {"field", c.Field}, {"source", c.SourceURL}, {"source_name", c.SourceName}, {"date", c.Date}} {
		fmt.Fprintf(&b, "%s: %s\n", line[0], yamlValue(line[1]))
	}
	b.WriteString("---\n\n")
	if len(c.Picture) > 0 {
		fmt.Fprintf(&b, "```text\n%s\n```\n\n", strings.Join(c.Picture, "\n"))
	}
	fmt.Fprintf(&b, "%s\n\n%s\n\n%s\n", c.Body, moreHeading, c.More)

	folder := filepath.Join(book, "cards")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	path := filepath.Join(folder, c.ID+".md")
	if err := os.WriteFile(path+".new", []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// ReadCards reads every card in the book. A file that is not a card is skipped.
func ReadCards(book string) ([]card.Card, error) {
	files, err := os.ReadDir(filepath.Join(book, "cards"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cards []card.Card
	for _, file := range files {
		id, isCard := strings.CutSuffix(file.Name(), ".md")
		if !isCard {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(book, "cards", file.Name()))
		if err != nil {
			return nil, err
		}
		if c, ok := parseCard(id, privacy.PlainText(string(raw))); ok {
			cards = append(cards, c)
		}
	}
	return cards, nil
}

func parseCard(id, text string) (card.Card, bool) {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return card.Card{}, false
	}
	head, rest, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return card.Card{}, false
	}
	values := map[string]string{}
	for _, line := range strings.Split(head, "\n") {
		if key, value, ok := strings.Cut(line, ":"); ok {
			values[key] = readYAML(strings.TrimSpace(value))
		}
	}
	c := card.Card{ID: id, Title: values["title"], Topic: values["topic"], Field: values["field"], SourceURL: values["source"], SourceName: values["source_name"], Date: values["date"]}
	rest = strings.TrimSpace(rest)
	if picture, ok := strings.CutPrefix(rest, "```text\n"); ok {
		if picture, after, ok := strings.Cut(picture, "\n```"); ok {
			c.Picture = strings.Split(picture, "\n")
			rest = after
		}
	}
	body, more, _ := strings.Cut(rest, "\n"+moreHeading+"\n")
	c.Body, c.More = strings.TrimSpace(body), strings.TrimSpace(more)
	return c, c.Topic != "" && c.Title != ""
}

func yamlValue(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if plainYAML.MatchString(value) && !strings.Contains(value, ": ") && !strings.HasSuffix(value, ":") {
		return value
	}
	quoted, _ := json.Marshal(value)
	return string(quoted)
}

func readYAML(value string) string {
	var text string
	if strings.HasPrefix(value, `"`) && json.Unmarshal([]byte(value), &text) == nil {
		// Decoding can bring back a terminal code that was written as \u001b.
		return strings.Join(strings.Fields(privacy.PlainText(text)), " ")
	}
	return value
}
