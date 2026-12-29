// Package viewer draws lines and cards as plain text, for a spare terminal pane
// or a connection over SSH.
package viewer

import (
	"fmt"
	"strings"

	"aside/internal/core/card"
)

const (
	widest    = 54 // columns, frame included
	narrowest = 24
	keyWidth  = 12 // "Why now ... "
)

// Look says what the terminal can show.
type Look struct {
	Columns   int // 0 means unknown
	HasColour bool
}

// One code for each colour of a subject: blue, green, yellow, magenta, cyan.
// They are the terminal's own colours, so they fit a light and a dark one.
var codes = [card.Colours + 1]string{"", "34", "32", "33", "35", "36"}

func (l Look) paint(code, text string) string {
	if !l.HasColour || code == "" || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// Card draws one card like the label of a specimen: subject and number, title,
// picture, words, why now, source. The address is below the frame, where a
// terminal can still open it.
func Card(c card.Card, look Look) string {
	columns := widest
	if look.Columns > 0 {
		columns = max(narrowest, min(widest, look.Columns))
	}
	inner := columns - 4
	colour := codes[card.ColourOf(c.Field)]
	var b strings.Builder
	edge := func(left, right string) {
		b.WriteString(look.paint(colour, left+strings.Repeat("─", columns-2)+right) + "\n")
	}
	side := look.paint(colour, "│")
	row := func(code, text string) {
		b.WriteString(side + " " + look.paint(code, text) + strings.Repeat(" ", inner-card.Width(text)) + " " + side + "\n")
	}

	edge("╭", "╮")
	number := ""
	if c.Number > 0 {
		number = fmt.Sprintf(" No.%d", c.Number)
	}
	subject := "ASIDE"
	if c.Field != "" {
		subject += " · " + strings.ToUpper(c.Field)
	}
	subject = cut(subject, inner-len(number))
	row(colour, subject+strings.Repeat(" ", inner-card.Width(subject)-len(number))+number)
	edge("├", "┤")
	for _, line := range wrap(c.Title, inner) {
		row("1", line)
	}
	row("", "")
	if len(c.Picture) > 0 {
		indent := 3
		for _, line := range c.Picture {
			indent = max(0, min(indent, inner-card.Width(line)))
		}
		for _, line := range c.Picture {
			row(colour, strings.Repeat(" ", indent)+cut(line, inner-indent))
		}
		row("", "")
	}
	for _, line := range wrap(c.Body, inner) {
		row("", line)
	}
	if c.WhyNow != "" || c.SourceName != "" {
		row("", "")
	}
	for _, entry := range [][2]string{{"Why now ... ", c.WhyNow}, {"Source .... ", c.SourceName}} {
		if entry[1] == "" {
			continue
		}
		key := entry[0]
		for _, line := range wrap(entry[1], inner-keyWidth) {
			row("2", key+line)
			key = strings.Repeat(" ", keyWidth)
		}
	}
	edge("╰", "╯")
	if c.SourceURL != "" {
		b.WriteString("  " + c.SourceURL + "\n")
	}
	return b.String()
}

// More draws the longer version.
func More(c card.Card) string {
	return "  " + strings.Join(wrap(c.More, widest-4), "\n  ") + "\n"
}

// Today lists the day's cards. A hollow mark means nobody opened the card yet.
func Today(cards []card.Card) string {
	if len(cards) == 0 {
		return "Nothing yet. Cards appear while your agent works.\n"
	}
	var b strings.Builder
	for i, c := range cards {
		mark := "◇"
		if c.Opened {
			mark = "◆"
		}
		fmt.Fprintf(&b, "%d  %s %s\n", i+1, mark, c.Title)
	}
	return b.String()
}

// Rows is the day's list for a program: one card a line, tabs between the parts.
func Rows(cards []card.Card) string {
	var b strings.Builder
	for i, c := range cards {
		state := "unopened"
		if c.Opened {
			state = "opened"
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\n", i+1, state, c.ID, c.Title)
	}
	return b.String()
}

// cut shortens a text to the given columns.
func cut(text string, columns int) string {
	if card.Width(text) <= columns {
		return text
	}
	short := ""
	for _, r := range text {
		if card.Width(short+string(r)) > columns-1 {
			break
		}
		short += string(r)
	}
	return short + "…"
}

// wrap breaks a text into lines. A word that is longer than a line is broken too.
func wrap(text string, columns int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && card.Width(line)+1+card.Width(word) <= columns {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		line = ""
		for _, r := range word {
			if card.Width(line+string(r)) > columns {
				lines = append(lines, line)
				line = ""
			}
			line += string(r)
		}
	}
	return append(lines, line)
}
