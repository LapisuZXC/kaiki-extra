package words_test

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/words"
)

func TestPhrases(t *testing.T) {
	langs := words.Langs()
	if !slices.Contains(langs, "en") || !slices.Contains(langs, "ru") {
		t.Fatalf("languages: %v", langs)
	}
	for _, lang := range langs {
		all, short := words.In(lang), 0
		if len(all) < 60 {
			t.Errorf("%s: %d phrases, a large screen repeats itself under 60", lang, len(all))
		}
		seen := map[string]bool{}
		for _, p := range all {
			for _, s := range []string{p.Text, p.Next} {
				if s != strings.ToLower(s) {
					t.Errorf("%s: %q: she mutters, without capitals", lang, s)
				}
				if seen[s] && s != "" {
					t.Errorf("%s: %q is there twice", lang, s)
				}
				seen[s] = true
				if utf8.RuneCountInString(s) > 45 {
					t.Errorf("%s: %q is too long for a column", lang, s)
				}
			}
			if utf8.RuneCountInString(p.Text) <= 22 {
				short++
			}
		}
		if short < 15 {
			t.Errorf("%s: only %d phrases fit a terminal of 24 rows", lang, short)
		}
	}
}

func TestIn(t *testing.T) {
	ru, en := words.In("ru"), words.In("en")
	for locale, want := range map[string][]words.Phrase{
		"ru_RU.UTF-8": ru, "RU": ru, "en_GB": en, "ja_JP.UTF-8": en, "C": en, "": en, "../ru": en,
	} {
		if got := words.In(locale); !slices.Equal(got, want) {
			t.Errorf("In(%q) starts with %q", locale, got[0].Text)
		}
	}
	if ru[0] == en[0] {
		t.Error("Russian and English are the same")
	}
}
