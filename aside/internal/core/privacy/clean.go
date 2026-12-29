// Package privacy keeps what could say whose work it is out of everything that
// leaves the computer or is saved in the book.
package privacy

import (
	"regexp"
	"strings"
)

const askLimit = 500

var (
	terminalCodes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|(?:\x1b\[|\x{9b})[0-?]*[ -/]*[@-~]|\x1b.?`)

	// Order matters: whole blocks and addresses go before the shapes inside them.
	privateShapes = []*regexp.Regexp{
		regexp.MustCompile("(?s)```.*?(?:```|$)"),
		regexp.MustCompile("`[^`\n]*`"),
		regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://\S+`),
		regexp.MustCompile(`\S+@\S+\.\S+`),
		regexp.MustCompile(`(?i)\bauthorization["']?\s*[:=]\s*["']?(?:\w+\s+)?\S+`),
		regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+[^\s\d]*\d\S*`),
		regexp.MustCompile(`(?i)["']?\b[\w-]*(?:password|passwd|secret|token|api[_-]?key|credential)[\w-]*["']?\s*[:=]\s*\S+`),
		regexp.MustCompile(`\b[A-Z][A-Z0-9_]+=\S+`),
		regexp.MustCompile(`(?i)\b[a-z]:\\\S+`),
		regexp.MustCompile(`(?:^|[\s"'(=])(?:~|\.{1,2})?/[^\s"')]+`),
		regexp.MustCompile(`[\w.@-]+/[\w.@-]+/[^\s"')]*|[\w.@-]+/[\w-]+\.\w+`),
		regexp.MustCompile(`\b[\w-]+(?:\.[\w-]+){2,}\b`),
	}
	longToken = regexp.MustCompile(`[A-Za-z0-9_+=-]{16,}`)
	fileName  = regexp.MustCompile(`\b[\w-]+\.(?:go|tsx?|jsx?|py|rb|rs|java|kt|c|h|cc|cpp|cs|php|swift|sql|sh|ya?ml|toml|json|md|txt|csv|env|html|css|ipynb|pdf|docx?|xlsx?)\b`)
	library   = regexp.MustCompile(`^[A-Z][a-z]+\.js$`)
	hintShape = regexp.MustCompile(`^\.?[a-z0-9][a-z0-9+_-]{0,23}$`)
)

// CleanAsk removes everything from a request that could say whose work it is:
// code, addresses, paths, file names, secrets and host names.
func CleanAsk(ask string) string {
	ask = PlainText(ask)
	for _, shape := range privateShapes {
		ask = shape.ReplaceAllString(ask, " ")
	}
	ask = longToken.ReplaceAllStringFunc(ask, func(word string) string {
		if len(word) >= 32 || strings.ContainsAny(word, "0123456789") || word == strings.ToUpper(word) {
			return " "
		}
		return word
	})
	ask = fileName.ReplaceAllStringFunc(ask, func(word string) string {
		if library.MatchString(word) {
			return word
		}
		return " "
	})
	ask = strings.Join(strings.Fields(ask), " ")
	return Cut(ask, askLimit)
}

// Cut keeps the first characters of a text.
func Cut(text string, limit int) string {
	if letters := []rune(text); len(letters) > limit {
		return string(letters[:limit])
	}
	return text
}

// CleanHints keeps short, plain names of tools, libraries and file types.
func CleanHints(hints []string) []string {
	var kept []string
	seen := map[string]bool{}
	for _, hint := range hints {
		hint = strings.ToLower(hint)
		if hintShape.MatchString(hint) && !seen[hint] {
			seen[hint] = true
			kept = append(kept, hint)
		}
	}
	return kept
}

// PlainText removes terminal codes and characters the eye cannot see. Text from
// a source page or a model passes through here before it can reach a terminal.
func PlainText(text string) string {
	text = terminalCodes.ReplaceAllString(text, "")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t', r == 0xa0:
			return ' '
		case r < 0x20, r >= 0x7f && r < 0xa0, r == 0xad, r == 0xfeff, r == 0xfffd,
			r >= 0x200b && r <= 0x200f, r >= 0x2028 && r <= 0x202e, r >= 0x2060 && r <= 0x206f,
			r >= 0xe0000 && r <= 0xe007f:
			return -1
		}
		return r
	}, text)
}
