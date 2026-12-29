package privacy

import (
	"strings"
	"testing"
)

func TestCleanAskDropsPrivateDetails(t *testing.T) {
	ask := "fix the upload in /Users/sam/work/secret-app/up.go and ~/notes/x.md, C:\\work\\a.txt, src/billing/pay.ts " +
		"mail sam@corp.example see https://intra.corp.example/x?t=1 key sk-live-abcdefghij0123456789 AKIAABCDEFGHIJKLMNOP " +
		"password=hunter2 TOKEN: abc123 host db.internal.corp 10.2.3.4\n```go\nprivateCode()\n```\nplease"
	got := CleanAsk(ask)
	for _, bad := range []string{"Users", "sam", "secret-app", "up.go", "notes", "C:", "billing", "pay.ts", "corp", "sk-live", "AKIA", "hunter2", "abc123", "10.2.3.4", "privateCode"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q is still in %q", bad, got)
		}
	}
	for _, good := range []string{"fix the upload", "please"} {
		if !strings.Contains(got, good) {
			t.Errorf("%q is missing from %q", good, got)
		}
	}
}

func TestCleanAskKeepsOrdinaryWords(t *testing.T) {
	ask := "Make the payment webhook retry on timeout and/or 5xx errors, then run the tests. Use Node.js 22"
	if got := CleanAsk(ask); got != ask {
		t.Errorf("got %q", got)
	}
}

func TestCleanAskCutsTo500Characters(t *testing.T) {
	if n := len([]rune(CleanAsk(strings.Repeat("é a ", 400)))); n > 500 {
		t.Errorf("%d characters", n)
	}
}

func TestCleanHintsKeepsOnlyShortPlainNames(t *testing.T) {
	got := CleanHints([]string{"ripgrep", ".ts", "/Users/sam/x", "sam@corp.example", "two words", "ripgrep", strings.Repeat("a", 60), "Stripe", "a\x1b[31m"})
	if strings.Join(got, ",") != "ripgrep,.ts,stripe" {
		t.Errorf("got %q", got)
	}
}

func TestPlainTextRemovesTerminalAndHiddenCharacters(t *testing.T) {
	got := PlainText("a\x1b[31mred\x1b[0m\x07b\u202ec\u200bd\u009b2Je\tf\r\ng \x1b]0;title\x07h")
	if got != "aredbcde f\ng h" {
		t.Errorf("got %q", got)
	}
}

func TestCleanAskDropsCredentialFormats(t *testing.T) {
	for ask, secret := range map[string]string{
		`login with {"password": "hunter2"} please`:      "hunter2",
		`login with 'api_key': 'zebra' please`:           "zebra",
		`send Authorization: Bearer abc123 please`:       "abc123",
		`send Authorization: Basic dXNlcg please`:        "dXNlcg",
		`use bearer abc123 please`:                       "abc123",
		`run with DB_NAME=payroll PGUSER=quillon please`: "payroll",
	} {
		got := CleanAsk(ask)
		if strings.Contains(got, secret) || strings.Contains(got, "quillon") || !strings.HasSuffix(got, "please") {
			t.Errorf("%q became %q", ask, got)
		}
	}
}
