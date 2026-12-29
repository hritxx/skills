package viewer

import (
	"regexp"
	"strings"
	"testing"

	"aside/internal/core/card"
)

func sample() card.Card {
	return card.Card{
		Number: 12, Field: "computing", Title: "A puzzle can tell you which tape to erase",
		Picture:    []string{"Day   1  2  3  4  5  6  7", "Tape  A  B  A  C  A  B  A"},
		Body:       "The Tower of Hanoi puzzle moves disks between pegs in a set, repeating order. Some backup plans copy it. Tape A gets every second day, B every fourth, C every eighth. So a few tapes keep some old copies and many fresh ones.",
		WhyNow:     "Your agent is choosing how many nightly backups to keep.",
		SourceName: "Wikipedia, Backup rotation scheme", SourceURL: "https://en.wikipedia.org/wiki/Backup_rotation_scheme",
	}
}

const label = `╭────────────────────────────────────────────────────╮
│ ASIDE · COMPUTING                            No.12 │
├────────────────────────────────────────────────────┤
│ A puzzle can tell you which tape to erase          │
│                                                    │
│    Day   1  2  3  4  5  6  7                       │
│    Tape  A  B  A  C  A  B  A                       │
│                                                    │
│ The Tower of Hanoi puzzle moves disks between pegs │
│ in a set, repeating order. Some backup plans copy  │
│ it. Tape A gets every second day, B every fourth,  │
│ C every eighth. So a few tapes keep some old       │
│ copies and many fresh ones.                        │
│                                                    │
│ Why now ... Your agent is choosing how many        │
│             nightly backups to keep.               │
│ Source .... Wikipedia, Backup rotation scheme      │
╰────────────────────────────────────────────────────╯
  https://en.wikipedia.org/wiki/Backup_rotation_scheme
`

func TestCardIsDrawnAsASpecimenLabel(t *testing.T) {
	if got := Card(sample(), Look{}); got != label {
		t.Errorf("got\n%s\nwant\n%s", got, label)
	}
}

func TestPartsThatAreMissingLeaveNoGap(t *testing.T) {
	c := sample()
	c.Number, c.Field, c.Picture, c.WhyNow, c.SourceURL = 0, "", nil, "", ""
	got := Card(c, Look{})
	for _, part := range []string{"No.", "·", "Why now", "https"} {
		if strings.Contains(got, part) {
			t.Errorf("%q is in\n%s", part, got)
		}
	}
	if strings.Count(got, "│"+strings.Repeat(" ", 52)+"│") != 2 {
		t.Errorf("wrong gaps:\n%s", got)
	}
}

// frame checks that every row between the corners has the same width.
func frame(t *testing.T, got string, want int) {
	t.Helper()
	inFrame, _, ok := strings.Cut(got, "╯")
	if !ok {
		t.Fatalf("no frame:\n%s", got)
	}
	for _, row := range strings.Split(inFrame+"╯", "\n") {
		if card.Width(row) != want {
			t.Errorf("%d columns instead of %d: %q", card.Width(row), want, row)
		}
	}
}

func TestTheFrameStaysStraight(t *testing.T) {
	c := sample()
	c.Title = "日本の辞書 says é in two ways"
	c.Field = strings.Repeat("abcdefghi ", 3)
	c.Number = 123456
	c.Body = "One word is " + strings.Repeat("long", 40) + " here."
	c.SourceName = strings.Repeat("x", 90)
	c.Picture = []string{strings.Repeat("═", 44), "日本"}
	for columns, want := range map[int]int{0: 54, 200: 54, 54: 54, 40: 40, 24: 24, 5: 24} {
		frame(t, Card(c, Look{Columns: columns}), want)
	}
}

func TestColourFollowsTheSubjectAndChangesNoText(t *testing.T) {
	biology, music := sample(), sample()
	biology.Field, music.Field = "biology", "music"
	if card.ColourOf("biology") == card.ColourOf("music") {
		t.Fatal("pick two subjects with different colours")
	}
	a, b := Card(biology, Look{HasColour: true}), Card(music, Look{HasColour: true})
	first := func(text string) string { return text[:strings.Index(text, "╭")] }
	if first(a) == first(b) || !strings.HasPrefix(a, "\x1b[") {
		t.Errorf("%q and %q", first(a), first(b))
	}
	if strings.Contains(Card(biology, Look{}), "\x1b") {
		t.Error("colour without being asked")
	}
	if ansi.ReplaceAllString(a, "") != Card(biology, Look{}) {
		t.Errorf("colour changed the text:\n%s", a)
	}
	for _, row := range strings.Split(strings.TrimSpace(a), "\n") {
		if strings.Contains(row, "\x1b[") && !strings.HasSuffix(row, "\x1b[0m") {
			t.Errorf("colour runs on after %q", row)
		}
	}
}

func TestTodayMarksMissedCardsAndNumbersRows(t *testing.T) {
	got := Today([]card.Card{{Title: "One", Opened: true}, {Title: "Two"}})
	if got != "1  ◆ One\n2  ◇ Two\n" {
		t.Errorf("got %q", got)
	}
	if got := Today(nil); !strings.Contains(got, "Nothing yet") {
		t.Errorf("got %q", got)
	}
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)
