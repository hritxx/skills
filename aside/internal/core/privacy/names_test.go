package privacy

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

var humps = regexp.MustCompile(`([a-z])([A-Z0-9])`)

// Every kind of code name, in every place it may stand in a request, must be
// found again in every spelling, both before a lookup and before a save.
func TestNamesAreFoundInEverySpelling(t *testing.T) {
	names := []string{"acme_pay", "payQueue", "PayQueue", "my-shop", "ACME-1234", "AB-7", "x_1", "acme.internal", "acme/billing", "shop2go", "a_b-c.d", "myQ", "a_b1"}
	places := []string{"fix %s", "fix %s.", "fix (%s)", "fix retry(%s)", "fix %s.charge()", "fix %s, then rest", "fix a,%s;b", "fix %s's timeout", "fix %s-service", "fix x=%s", "%s: slow", "fix \"%s\"", "fix obj.%s", "fix v2/%s"}
	spellings := map[string]func(string) string{
		"same":    func(s string) string { return s },
		"upper":   strings.ToUpper,
		"spaces":  func(s string) string { return strings.NewReplacer("_", " ", "-", " ", ".", " ", "/", " ").Replace(s) },
		"dashes":  func(s string) string { return strings.NewReplacer("_", "-", ".", "-", "/", "-").Replace(s) },
		"joined":  func(s string) string { return strings.NewReplacer("_", "", "-", "", ".", "", "/", "").Replace(s) },
		"humps":   func(s string) string { return humps.ReplaceAllString(s, "$1 $2") },
		"owned":   func(s string) string { return s + "'s" },
		"longer":  func(s string) string { return s + "-outage" },
		"in text": func(s string) string { return "the (" + s + "), which" },
	}
	for _, name := range names {
		for _, place := range places {
			ask := strings.ReplaceAll(place, "%s", name)
			for how, spell := range spellings {
				said := spell(name)
				if !CarriesName(ask, said, "") {
					t.Errorf("%q: page %q (%s) would be looked up", ask, said, how)
				}
				if len(Leaks(ask, "They wait for "+said+" here.", "an unrelated page")) == 0 {
					t.Errorf("%q: %q (%s) would be saved", ask, said, how)
				}
			}
			if address := "https://github.com/x/" + strings.ToLower(name) + ".md"; !CarriesName(ask, "", address) {
				t.Errorf("%q: %q would be looked up", ask, address)
			}
		}
	}
}

func TestOnlyTheNameItselfInTheSourceMakesItPublic(t *testing.T) {
	for source, isPublic := range map[string]bool{
		"an enemy approach": false, "in my app": false, "Oh my. App stores": false, "see not-my-app": false, "my-app-store": false,
		"the My-App tool": true, "(my-app)": true, "It is my-app.": true,
	} {
		if got := len(Leaks("fix my-app", "Here my-app waits.", source)) == 0; got != isPublic {
			t.Errorf("source %q: public %v, want %v", source, got, isPublic)
		}
	}
}

func TestOrdinaryRequestsBlockNothing(t *testing.T) {
	const ask = "Add a Node.js retry to the API, e.g. for 5 users. It uses SHA-256, PostgreSQL and JSON; the button is slow."
	for _, page := range []string{"ALOHAnet", "Exponential backoff", "Node.js", "JSON", "SHA-2", "PostgreSQL", "Bloom filter", "Button", "Egg", "Boyer–Moore string-search algorithm"} {
		if CarriesName(ask, page, "") {
			t.Errorf("%q was refused", page)
		}
	}
}

func TestALongDashedTextIsCheap(t *testing.T) {
	var ask strings.Builder
	for i := range 200 {
		fmt.Fprintf(&ask, "%c%d-", 'a'+i%26, i)
	}
	start := time.Now()
	Leaks(ask.String(), "They waited a random moment.", strings.Repeat("a long page ", 2000))
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v", took)
	}
}

func TestAPublicNameInTheRequestIsNoLeak(t *testing.T) {
	got := Leaks("fix acme_billing using ALOHAnet and utf-8 for users", "The acme_billing job and ALOHAnet and utf-8 wait.", "ALOHAnet used radio and UTF-8")
	if strings.Join(got, ",") != "acme_billing" {
		t.Errorf("got %q", got)
	}
}

type lookup struct{ Page, URL string }

func TestNoSpellingOfANameIsLookedUp(t *testing.T) {
	const ask = "add a retry to acme_pay, PayQueue, my-shop and shop2go using UTF-16"
	for _, bad := range []lookup{
		{Page: "Acme Pay"}, {Page: "acme-pay"}, {Page: "Pay queue"}, {Page: "PayQueue (software)"}, {Page: "My Shop"}, {Page: "Shop2Go"},
		{URL: "https://github.com/acme%255Fpay"}, {URL: "https://github.com/x/my.shop"}, {URL: "https://github.com/x?q=pay+queue"},
	} {
		if !CarriesName(ask, bad.Page, bad.URL) {
			t.Errorf("%+v would be looked up", bad)
		}
	}
	for _, good := range []lookup{{Page: "UTF-16"}, {Page: "ALOHAnet"}, {Page: "Exponential backoff"}, {URL: "https://github.com/BurntSushi/memchr"}} {
		if CarriesName(ask, good.Page, good.URL) {
			t.Errorf("%+v was refused", good)
		}
	}
}

func TestNamesAreFoundInsideCode(t *testing.T) {
	for _, ask := range []string{"fix acme_pay.charge()", "fix acme_pay,payQueue", "fix retry(acme_pay)", "fix acme_pay's timeout", "fix acme_pay-service", "fix x=acme_pay;"} {
		if !CarriesName(ask, "Acme Pay", "") {
			t.Errorf("%q: the page would be looked up", ask)
		}
		if len(Leaks(ask, "The acme pay code waits.", "")) == 0 {
			t.Errorf("%q: the name would be saved in the book", ask)
		}
	}
}

func TestATicketNumberIsPrivateAndAStandardIsNot(t *testing.T) {
	const ask = "ACME-1234 and AB-7: SHA-256 and UTF-16 with JSON, SQL and PostgreSQL"
	for _, page := range []string{"ACME-1234", "Acme 1234", "AB-7"} {
		if !CarriesName(ask, page, "") {
			t.Errorf("%q would be looked up", page)
		}
	}
	for _, page := range []string{"SHA-2", "SHA-256", "UTF-16", "JSON", "SQL injection", "PostgreSQL"} {
		if CarriesName(ask, page, "") {
			t.Errorf("%q was refused", page)
		}
	}
}

func TestEscapedNamesAreRefused(t *testing.T) {
	const ask = "fix acme_pay"
	for _, bad := range []lookup{
		{Page: "acme%5Fpay"}, {Page: "%61cme pay"}, {Page: "acme%255Fpay"},
		{URL: "https://github.com/%61cme_pay/100%"}, {URL: "https://github.com/%zz"}, {URL: "https://github.com/%2525252561cme_pa%2525252579"},
	} {
		if !CarriesName(ask, bad.Page, bad.URL) {
			t.Errorf("%+v would be looked up", bad)
		}
	}
	if CarriesName(ask, "", "https://en.wikipedia.org/wiki/Boyer%E2%80%93Moore") {
		t.Error("an ordinary escaped address was refused")
	}
}
