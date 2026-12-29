// Package card says what a card is and which limits it must keep.
package card

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"strings"
	"unicode"
)

const (
	titleLimit   = 50
	bodyLimit    = 60
	moreLimit    = 120
	pictureRows  = 6
	pictureWidth = 44
)

// Card is one idea. WhyNow and Opened stay on this computer. Number and Colour
// are worked out when a card is read. The rest is in the book.
type Card struct {
	ID         string   `json:"id"`
	Topic      string   `json:"topic"`
	Title      string   `json:"title"`
	Field      string   `json:"field"`
	Body       string   `json:"body"`
	Picture    []string `json:"picture"`
	More       string   `json:"more"`
	WhyNow     string   `json:"why_now"`
	SourceName string   `json:"source_name"`
	SourceURL  string   `json:"source_url"`
	Date       string   `json:"date"`
	Opened     bool     `json:"opened"`
	Number     int      `json:"number"` // 1 is the first card ever shown, 0 is a card outside the collection
	Colour     int      `json:"colour"` // see ColourOf
}

// Colours is how many colours the subjects share. A surface picks the shades.
const Colours = 5

// ColourOf gives a subject its colour, from 1 to Colours and the same one every
// time, so that a reader comes to know it. No subject has colour 0.
func ColourOf(field string) int {
	field = strings.ToLower(strings.TrimSpace(field))
	if field == "" {
		return 0
	}
	h := fnv.New32a()
	h.Write([]byte(field))
	return int(h.Sum32()%Colours) + 1
}

// Width is how many columns a text takes in a terminal.
func Width(text string) int {
	n := 0
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Mn, r) || r == 0x200d || r == 0xfe0f:
		case isWide(r):
			n += 2
		default:
			n++
		}
	}
	return n
}

var bannedWords = regexp.MustCompile(`(?i)\b(?:delv(?:e|es|ed|ing)|leverag(?:e|es|ed|ing)|crucial(?:ly)?|fascinating(?:ly)?|interesting(?:ly)?|game[- ]changer|in essence|not just)\b`)

// Problems lists every limit the card breaks, in words a writer can act on.
func (c Card) Problems() []string {
	var found []string
	add := func(format string, args ...any) { found = append(found, fmt.Sprintf(format, args...)) }

	if n := len([]rune(c.Title)); n == 0 || n > titleLimit {
		add("The title has %d characters. It needs 1 to %d.", n, titleLimit)
	}
	if n := len(strings.Fields(c.Body)); n == 0 || n > bodyLimit {
		add("The body has %d words. It needs 1 to %d.", n, bodyLimit)
	}
	if n := len(strings.Fields(c.More)); n == 0 || n > moreLimit {
		add("The longer version has %d words. It needs 1 to %d.", n, moreLimit)
	}
	if len(c.Picture) > pictureRows {
		add("The picture has %d lines. The most is %d.", len(c.Picture), pictureRows)
	}
	for _, row := range c.Picture {
		if n := len([]rune(row)); n > pictureWidth {
			add("A picture line has %d characters. The most is %d.", n, pictureWidth)
		}
		if strings.ContainsFunc(row, isWide) {
			add("The picture uses an emoji or a wide character. Use plain letters, arrows and lines.")
		}
	}

	words := c.words()
	for _, word := range bannedWords.FindAllString(words, -1) {
		add("Do not use %q.", strings.ToLower(word))
	}
	if strings.Contains(words, "!") {
		add("Do not use exclamation marks.")
	}
	if strings.Contains(words, "?") {
		add("Do not ask the reader a question.")
	}
	if strings.ContainsAny(words, "—–") {
		add("Do not use a long dash.")
	}
	return found
}

// Text is everything a reader sees that a writer wrote.
func (c Card) Text() string { return c.words() + "\n" + strings.Join(c.Picture, "\n") }

func (c Card) words() string { return c.Title + "\n" + c.Body + "\n" + c.More }

// isWide is true for characters that take two columns in a terminal.
func isWide(r rune) bool {
	return r >= 0x1100 && r <= 0x115f || r >= 0x2600 && r <= 0x26ff || r == 0x2705 || r == 0x274c ||
		r >= 0x2e80 && r <= 0xa4cf || r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff ||
		r == 0xfe0f || r >= 0xfe30 && r <= 0xfe6f || r >= 0xff00 && r <= 0xff60 || r >= 0x1f000
}
