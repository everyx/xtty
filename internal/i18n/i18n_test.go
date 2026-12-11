package i18n

import (
	"strings"
	"testing"
)

// TestMessagesFollowLocale checks the table picks Chinese for Chinese
// locales and English for everything else, falling back to English.
func TestMessagesFollowLocale(t *testing.T) {
	cases := []struct {
		locale string
		msg    Msg
		want   string
	}{
		{"zh-CN", Restart, "重启"},
		{"zh-Hans", Restart, "重启"},
		{"zh-TW", Restart, "重启"},
		{"zh-HK", Restart, "重启"},
		{"zh", Restart, "重启"},
		{"en-US", Restart, "Restart"},
		{"fr-FR", Restart, "Restart"},
		{"", Restart, "Restart"},
		{"zh-CN", Close, "关闭"},
		{"en-US", Close, "Close"},
	}
	for _, c := range cases {
		if got := In(c.locale, c.msg); got != c.want {
			t.Errorf("In(%q, %q) = %q, want %q", c.locale, c.msg, got, c.want)
		}
	}
}

// TestEveryMessageHasEveryLanguage checks the table has no message that is
// missing a translation: a missing one would show English in Chinese, or
// nothing at all.
func TestEveryMessageHasEveryLanguage(t *testing.T) {
	for m, tr := range messages {
		if m == "" {
			t.Error("a message has an empty name")
		}
		for _, lang := range Catalog.Languages() {
			if strings.TrimSpace(tr[lang]) == "" {
				t.Errorf("message %q has no %s text", m, lang)
			}
		}
	}
}

// TestCatalogLanguages checks the catalog declares what the table has.
func TestCatalogLanguages(t *testing.T) {
	langs := Catalog.Languages()
	if len(langs) != 2 || langs[0] != "en" || langs[1] != "zh-Hans" {
		t.Fatalf("catalog languages = %v, want [en zh-Hans]", langs)
	}
}
