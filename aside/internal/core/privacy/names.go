package privacy

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file finds names in a request that may belong to the user's own code,
// such as acme_pay, PayQueue, my-shop or ACME-1234. Every check that keeps such
// a name out of a web request or out of the book uses it.

var (
	// Numbered standards. A ticket such as ACME-1234 has the same shape, so the
	// known ones are listed.
	standard   = regexp.MustCompile(`^(?i:utf|sha|md|aes|rsa|iso|rfc|ipv|http|tls|crc|base|ieee|es|ecma)-?\d+$`)
	partOfName = regexp.MustCompile(`[^_./-]+`)
	escaped    = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
)

// Common names that would look like code names.
var publicNames = strings.Fields(`
	ai api ascii aws cdn ci cli cors cpu crud css csv dns dom ftp gcp gpu gui html http https id ide io ip ipc jit
	json jwt llm ml mvc nosql oauth orm os pdf png ram rest rpc sdk smtp spa sql ssd ssh ssl sso tcp tls udp ui url usb
	utc utf uuid ux vm vpn xml xss yaml
	bigquery clickhouse devops dynamodb eslint fastapi ffmpeg github gitlab graphql grpc ios javascript jquery latex
	macos mongodb mysql nextjs nginx nodejs numpy openssl postgresql pytorch rabbitmq redis sqlite tensorflow typescript webassembly
	webgl vuejs webpack websocket websockets wordpress`)

const longestName = 6 // parts. It keeps a long dashed text cheap

// namesIn lists the words of a request that look like code names, also when
// they stand inside code, as in retry(acme_pay). The request is short, see
// CleanAsk, so trying every run of parts is cheap.
func namesIn(ask string) []string {
	var names []string
	add := func(word string) {
		if looksLikeAName(word) && !slices.Contains(publicNames, lettersOnly(word)) && !slices.Contains(names, word) {
			names = append(names, word)
		}
	}
	for _, whole := range strings.FieldsFunc(ask, isBreak("_-./")) {
		if standard.MatchString(strings.Trim(whole, "_-./")) {
			continue
		}
		// The name may be any run of neighbouring parts: in my-shop-service it
		// is my-shop.
		parts := partOfName.FindAllStringIndex(whole, -1)
		for from := range parts {
			for to := from; to < min(len(parts), from+longestName); to++ {
				add(whole[parts[from][0]:parts[to][1]])
			}
		}
	}
	return names
}

// isBreak splits at every sign except those given.
func isBreak(kept string) func(rune) bool {
	return func(r rune) bool {
		return !strings.ContainsRune(kept, r) && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}
}

// mentions tells whether the text holds the name in any spelling, so that
// acme_pay, Acme-Pay and "acme pay" are equal. The letters of a very short name
// turn up in ordinary words, so it must stand on its own.
func mentions(text, name string) bool {
	letters := lettersOnly(name)
	if len([]rune(letters)) >= 4 {
		return strings.Contains(lettersOnly(text), letters)
	}
	runs := runsOf(text)
	for i := range runs {
		joined := ""
		for _, run := range runs[i:] {
			if joined += run; len(joined) >= len(letters) {
				break
			}
		}
		if joined == letters {
			return true
		}
	}
	return false
}

// holds tells whether the text has exactly this name as a word of its own,
// apart from capitals. It decides that a name is public, so it is strict.
func holds(text, name string) bool {
	text, name = strings.ToLower(text), strings.ToLower(name)
	isInside := func(r rune) bool { return !isBreak("_-")(r) }
	for from := 0; ; {
		at := strings.Index(text[from:], name)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(name)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !isInside(before) && !isInside(after) {
			return true
		}
		from = end
	}
}

// runsOf splits a text into runs of letters and runs of digits, so that AB-7,
// AB7 and "ab 7" are equal.
func runsOf(text string) []string {
	var runs []string
	kind := 0
	for _, r := range strings.ToLower(text) {
		now := 0
		if unicode.IsLetter(r) {
			now = 1
		} else if unicode.IsDigit(r) {
			now = 2
		}
		if now != 0 && now == kind {
			runs[len(runs)-1] += string(r)
		} else if now != 0 {
			runs = append(runs, string(r))
		}
		kind = now
	}
	return runs
}

func lettersOnly(text string) string { return strings.Join(runsOf(text), "") }

// CarriesName tells whether the page or address about to be looked up holds a
// code name from the request. Looking it up would tell a website about the
// user's code. Anything that cannot be read plainly is refused too. A refusal
// costs a topic and nothing else.
func CarriesName(ask, page, address string) bool {
	address, ok := unescape(address)
	if !ok || escaped.MatchString(page) {
		return true
	}
	return slices.ContainsFunc(namesIn(ask), func(name string) bool {
		return mentions(page, name) || mentions(address, name)
	})
}

// Leaks lists the code names that a text took from the request. A name that the
// source page holds too is public.
func Leaks(ask, text, source string) []string {
	var found []string
	for _, name := range namesIn(ask) {
		if mentions(text, name) && !holds(source, name) {
			found = append(found, name)
		}
	}
	return found
}

// looksLikeAName is true for words such as acme_billing, my-app or PayQueue.
func looksLikeAName(word string) bool {
	hasLetter, hasOther := false, false
	for i, r := range word {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if strings.ContainsRune("_-./", r) || unicode.IsDigit(r) || i > 0 && unicode.IsUpper(r) {
			hasOther = true
		}
	}
	return hasLetter && hasOther
}

// unescape reads an address until nothing in it is escaped. It fails on an
// address that is broken or escaped more often than any honest one.
func unescape(address string) (string, bool) {
	if _, err := url.Parse(address); err != nil {
		return "", false
	}
	for range 3 {
		plain, err := url.PathUnescape(address)
		if err != nil {
			return "", false
		}
		if plain == address {
			return plain, true
		}
		address = plain
	}
	return "", false
}
