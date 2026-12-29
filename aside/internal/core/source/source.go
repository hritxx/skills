// Package source finds the page that a card is written from and checked against.
package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/html"

	"aside/internal/core/privacy"
)

const (
	shortestSource = 600
	longestSource  = 24_000
	largestPage    = 2 << 20
)

// ErrNone means that there is no page a card could be checked against.
var ErrNone = errors.New("no usable source page")

// Page is a source. Topic is its identity: two names for one thing must end at
// the same Topic.
type Page struct {
	Topic, Name, URL, Text string
}

// Library finds a source page by its Wikipedia name or, failing that, by its
// web address.
type Library interface {
	Find(ctx context.Context, name, address string) (Page, error)
}

// Web reads Wikipedia and public web pages. Only the page name or the
// address leaves the computer.
type Web struct {
	Client    *http.Client
	Wikipedia string
	Sites     []string // the only hosts, besides Wikipedia, that may be asked
}

// A model chooses the address, and text in a request could steer that choice.
// So it may only point to sites that are known to hold good sources.
var knownSites = []string{
	"github.com", "raw.githubusercontent.com", "www.rfc-editor.org", "datatracker.ietf.org",
	"developer.mozilla.org", "docs.python.org", "go.dev", "doc.rust-lang.org", "www.postgresql.org",
	"www.sqlite.org", "sqlite.org", "git-scm.com", "www.kernel.org", "arxiv.org", "www.nist.gov",
	"plato.stanford.edu", "www.ncbi.nlm.nih.gov", "pmc.ncbi.nlm.nih.gov", "journals.plos.org",
}

func (l *Web) isKnown(u *url.URL) bool {
	_, isArticle := articleName(u)
	return isArticle || slices.Contains(l.Sites, strings.ToLower(u.Host))
}

// NewWeb makes a library that refuses addresses inside a home or office
// network, because a model chose the address.
func NewWeb() *Web {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		ip := at.Addr().Unmap()
		shared := netip.MustParsePrefix("100.64.0.0/10")
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || shared.Contains(ip) {
			return fmt.Errorf("%s is a private address", ip)
		}
		return nil
	}}
	l := &Web{Wikipedia: "https://en.wikipedia.org/w/api.php", Sites: knownSites}
	l.Client = &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) > 5 || !l.isKnown(r.URL) {
				return errors.New("redirect refused")
			}
			return nil
		},
	}
	return l
}

func (l *Web) Find(ctx context.Context, name, address string) (Page, error) {
	if name = strings.TrimSpace(name); name != "" {
		page, err := l.article(ctx, name)
		if !errors.Is(err, ErrNone) {
			return page, err
		}
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return Page{}, ErrNone
	}
	// A Wikipedia address must go through the lookup, or a second name for a
	// used topic would pass as new.
	if title, ok := articleName(u); ok {
		return l.article(ctx, title)
	}
	if !l.isKnown(u) {
		return Page{}, fmt.Errorf("%w: the site is not on the list", ErrNone)
	}
	u.RawQuery, u.Fragment = "", ""
	return l.webPage(ctx, u)
}

func articleName(u *url.URL) (string, bool) {
	title, ok := strings.CutPrefix(u.Path, "/wiki/")
	return strings.ReplaceAll(title, "_", " "), ok && (u.Host == "wikipedia.org" || strings.HasSuffix(u.Host, ".wikipedia.org"))
}

func (l *Web) get(ctx context.Context, address string) (*http.Response, []byte, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	r.Header.Set("User-Agent", "aside/0.1 (personal reading tool)")
	answer, err := l.Client.Do(r)
	if err != nil {
		return nil, nil, err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("%w: status %d", ErrNone, answer.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(answer.Body, largestPage))
	return answer, body, err
}

func (l *Web) article(ctx context.Context, name string) (Page, error) {
	// Leave out exintro completely. Even exintro=0 returns only the first lines.
	query := url.Values{
		"action": {"query"}, "format": {"json"}, "formatversion": {"2"}, "redirects": {"1"},
		"prop": {"info|extracts|pageprops"}, "inprop": {"url"}, "explaintext": {"1"}, "titles": {name},
	}
	_, body, err := l.get(ctx, l.Wikipedia+"?"+query.Encode())
	if err != nil {
		return Page{}, err
	}
	var found struct {
		Query struct {
			Redirects []struct{ To, Tofragment string }
			Pages     []struct {
				Title, Extract, Fullurl string
				Missing, Invalid        bool
				Pageprops               map[string]any
			}
		}
	}
	if err := json.Unmarshal(body, &found); err != nil {
		return Page{}, err
	}
	if len(found.Query.Pages) != 1 {
		return Page{}, ErrNone
	}
	page := found.Query.Pages[0]
	for _, r := range found.Query.Redirects {
		if r.Tofragment != "" && !shareAWord(name, r.To) {
			return Page{}, fmt.Errorf("%w: it is only a part of %q", ErrNone, r.To)
		}
	}
	_, listsMeanings := page.Pageprops["disambiguation"]
	if page.Missing || page.Invalid || listsMeanings {
		return Page{}, ErrNone
	}
	return usable(Page{Topic: page.Title, Name: "Wikipedia, " + page.Title, URL: page.Fullurl, Text: page.Extract})
}

// shareAWord tells whether two page names look like names for one thing. An idea
// that redirects into a section of its author's biography does not.
func shareAWord(a, b string) bool {
	for _, word := range strings.Fields(strings.ToLower(a)) {
		if len(word) > 3 && strings.Contains(strings.ToLower(b), word) {
			return true
		}
	}
	return false
}

func (l *Web) webPage(ctx context.Context, u *url.URL) (Page, error) {
	answer, body, err := l.get(ctx, u.String())
	if err != nil {
		return Page{}, err
	}
	final := *answer.Request.URL
	if title, ok := articleName(&final); ok {
		return l.article(ctx, title)
	}
	final.RawQuery, final.Fragment = "", ""
	final.Host = strings.ToLower(final.Host)
	topic := strings.TrimSuffix(final.String(), "/")
	page := Page{Topic: topic, Name: final.Hostname(), URL: final.String()}
	switch kind := answer.Header.Get("Content-Type"); {
	case strings.HasPrefix(kind, "text/html"):
		title, text := readHTML(body)
		if title != "" {
			page.Name = title
		}
		page.Text = text
	case strings.HasPrefix(kind, "text/plain"), strings.HasPrefix(kind, "text/markdown"):
		page.Text = string(body)
	default:
		return Page{}, fmt.Errorf("%w: it is %q", ErrNone, kind)
	}
	return usable(page)
}

func usable(page Page) (Page, error) {
	page.Name = privacy.Cut(strings.Join(strings.Fields(privacy.PlainText(page.Name)), " "), 80)
	page.Text = privacy.Cut(strings.TrimSpace(privacy.PlainText(page.Text)), longestSource)
	if len([]rune(page.Text)) < shortestSource {
		return Page{}, fmt.Errorf("%w: the page is too short", ErrNone)
	}
	return page, nil
}

// readHTML keeps the title and the text a reader would see.
func readHTML(body []byte) (title, text string) {
	var words strings.Builder
	hidden, inTitle := 0, false
	pages := html.NewTokenizer(bytes.NewReader(body))
	for {
		kind := pages.Next()
		if kind == html.ErrorToken {
			return strings.TrimSpace(title), words.String()
		}
		token := pages.Token()
		switch token.Data {
		case "script", "style", "noscript", "nav", "footer", "svg", "template":
			if kind == html.StartTagToken {
				hidden++
			} else if kind == html.EndTagToken && hidden > 0 {
				hidden--
			}
			continue
		case "title":
			inTitle = kind == html.StartTagToken && title == "" && hidden == 0
			continue
		}
		if kind == html.TextToken && inTitle {
			title += token.Data
		} else if kind == html.TextToken && hidden == 0 {
			if line := strings.Join(strings.Fields(token.Data), " "); line != "" {
				words.WriteString(line + " ")
			}
		} else if kind == html.EndTagToken && (token.Data == "p" || token.Data == "li" || token.Data == "div" || token.Data[0] == 'h') {
			words.WriteString("\n")
		}
	}
}
