// Package words holds what the rain says. Every language has phrases of its
// own: they are not translations of each other.
package words

import (
	"embed"
	"io/fs"
	"strings"
)

//go:embed *.txt
var files embed.FS

// Phrase is one thing to say. Next, when there is one, is said instead when
// the phrase comes up again.
type Phrase struct{ Text, Next string }

const fallback = "en"

// Langs lists the languages that have phrases.
func Langs() []string {
	names, _ := fs.Glob(files, "*.txt") // the pattern is a constant
	for i, n := range names {
		names[i] = strings.TrimSuffix(n, ".txt")
	}
	return names
}

// In returns the phrases of a language or a locale such as ru_RU.UTF-8, and
// the English ones for a language that has none.
func In(locale string) []Phrase {
	lang, _, _ := strings.Cut(strings.ToLower(locale), ".")
	lang, _, _ = strings.Cut(lang, "_")
	text, err := files.ReadFile(lang + ".txt")
	if err != nil {
		text, _ = files.ReadFile(fallback + ".txt") // embedded, a test reads it
	}
	var out []Phrase
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimSpace(line); line != "" {
			a, b, _ := strings.Cut(line, " > ")
			out = append(out, Phrase{a, b})
		}
	}
	return out
}
