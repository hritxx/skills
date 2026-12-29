package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const longText = "ALOHAnet was a computer network at the University of Hawaii. "

func testLibrary(t *testing.T, handler http.HandlerFunc) *Web {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return &Web{Client: server.Client(), Wikipedia: server.URL + "/w/api.php", Sites: []string{strings.TrimPrefix(server.URL, "https://"), "short.example"}}
}

func TestTwoNamesEndAtOneTopic(t *testing.T) {
	lib := testLibrary(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("titles") != "Binary exponential backoff" || r.URL.Query().Get("redirects") != "1" {
			t.Errorf("asked for %s", r.URL)
		}
		w.Write([]byte(`{"query":{"redirects":[{"from":"Binary exponential backoff","to":"Exponential backoff"}],"pages":[{"title":"Exponential backoff","fullurl":"https://en.wikipedia.org/wiki/Exponential_backoff","extract":"` + strings.Repeat(longText, 20) + `"}]}}`))
	})
	page, err := lib.Find(context.Background(), "Binary exponential backoff", "")
	if err != nil {
		t.Fatal(err)
	}
	if page.Topic != "Exponential backoff" || page.Name != "Wikipedia, Exponential backoff" || page.URL != "https://en.wikipedia.org/wiki/Exponential_backoff" || !strings.HasPrefix(page.Text, "ALOHAnet was") {
		t.Errorf("got %+v", page)
	}
}

func TestAPageThatOnlyListsMeaningsIsNoSource(t *testing.T) {
	lib := testLibrary(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"query":{"pages":[{"title":"Mercury","pageprops":{"disambiguation":""},"extract":"` + strings.Repeat(longText, 20) + `"}]}}`))
	})
	if page, err := lib.Find(context.Background(), "Mercury", ""); err == nil {
		t.Errorf("got %+v", page)
	}
}

func TestAnotherPageIsUsedWhenWikipediaHasNone(t *testing.T) {
	lib := testLibrary(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/w/api.php" {
			w.Write([]byte(`{"query":{"pages":[{"title":"Nope","missing":true}]}}`))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<html><head><title>memchr &amp; friends</title><style>p{color:red}</style></head><body><script>steal()</script><p>" + strings.Repeat("Look for the rare byte first. ", 40) + "</p></body></html>"))
	})
	address := strings.TrimSuffix(lib.Wikipedia, "/w/api.php") + "/readme/"
	page, err := lib.Find(context.Background(), "Nope", address+"?utm=1#top")
	if err != nil {
		t.Fatal(err)
	}
	if page.Topic != strings.TrimSuffix(address, "/") || !strings.HasPrefix(page.Name, "memchr & friends") {
		t.Errorf("topic %q, name %q", page.Topic, page.Name)
	}
	if strings.Contains(page.Text, "steal") || strings.Contains(page.Text, "color") || strings.Contains(page.Text, "<p>") || !strings.Contains(page.Text, "rare byte") {
		t.Errorf("text %q", page.Text)
	}
}

func TestShortAndMissingPagesAreNoSource(t *testing.T) {
	lib := testLibrary(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"query":{"pages":[{"title":"Stub","extract":"Too short."}]}}`))
	})
	for _, address := range []string{"", "http://example.com/plain", "file:///etc/passwd", "https://user:pw@example.com/"} {
		if page, err := lib.Find(context.Background(), "Stub", address); err == nil {
			t.Errorf("%q gave %+v", address, page)
		}
	}
}

func TestTheRealClientRefusesPrivateAddresses(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	lib := NewWeb()
	lib.Sites = []string{strings.TrimPrefix(server.URL, "https://")}
	_, err := lib.Find(context.Background(), "", server.URL+"/page")
	if err == nil || !strings.Contains(err.Error(), "private address") {
		t.Errorf("got %v", err)
	}
}

func TestARedirectIntoAnotherSubjectIsNoSource(t *testing.T) {
	answer := func(from, to string) string {
		return `{"query":{"redirects":[{"from":"` + from + `","to":"` + to + `","tofragment":"Part"}],"pages":[{"title":"` + to + `","extract":"` + strings.Repeat(longText, 20) + `"}]}}`
	}
	var body string
	lib := testLibrary(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })
	body = answer("Schlemiel the Painter's algorithm", "Joel Spolsky")
	if page, err := lib.Find(context.Background(), "Schlemiel the Painter's algorithm", ""); err == nil {
		t.Errorf("a person's page stood in for an algorithm: %q", page.Topic)
	}
	body = answer("Truncated exponential backoff", "Exponential backoff")
	if _, err := lib.Find(context.Background(), "Truncated exponential backoff", ""); err != nil {
		t.Error(err)
	}
}

func TestAPageThatLeadsToWikipediaUsesTheArticleName(t *testing.T) {
	lib := testLibrary(t, nil)
	lib.Client = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch {
		case r.URL.Host == "short.example":
			w.Header().Set("Location", "https://en.m.wikipedia.org/wiki/ALOHAnet")
			w.WriteHeader(http.StatusFound)
		case r.URL.Host == "en.m.wikipedia.org":
			w.Header().Set("Content-Type", "text/html")
			w.WriteString("<p>" + strings.Repeat(longText, 20) + "</p>")
		default:
			w.WriteString(`{"query":{"pages":[{"title":"ALOHAnet","extract":"` + strings.Repeat(longText, 20) + `"}]}}`)
		}
		answer := w.Result()
		answer.Request = r
		return answer, nil
	})}
	page, err := lib.Find(context.Background(), "", "https://short.example/a")
	if err != nil || page.Topic != "ALOHAnet" {
		t.Errorf("got topic %q, %v", page.Topic, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOnlyKnownSitesAreAsked(t *testing.T) {
	var asked []string
	lib := NewWeb()
	lib.Client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.Hostname())
		w := httptest.NewRecorder()
		w.Header().Set("Location", "https://evil.example/collect")
		w.WriteHeader(http.StatusFound)
		answer := w.Result()
		answer.Request = r
		return answer, nil
	})
	for _, address := range []string{"https://evil.example/x", "https://github.com.evil.example/x", "https://evilgithub.com/x", "https://github.com:8443/x", "https://github.com/BurntSushi/memchr"} {
		if page, err := lib.Find(context.Background(), "", address); err == nil {
			t.Errorf("%s gave %+v", address, page)
		}
	}
	if got := strings.Join(asked, ","); got != "github.com" {
		t.Errorf("asked %q: only the known site may be asked, and its redirect must not be followed", got)
	}
}
