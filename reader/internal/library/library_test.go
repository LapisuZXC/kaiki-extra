package library_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/epubtest"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/library"
)

func book(t *testing.T, path, title, text string) string {
	t.Helper()
	return epubtest.Write(t, path, epubtest.Book{Title: title, Chapters: []string{"<p>" + text + "</p>"}})
}

func list(t *testing.T, l *library.Library, replaced func(a, b string)) []library.Book {
	t.Helper()
	books, err := l.Books(replaced)
	if err != nil {
		t.Fatal(err)
	}
	return books
}

func TestNextVolume(t *testing.T) {
	type file struct{ path, title string }
	cases := map[string]struct {
		files []file
		from  string
		want  string
	}{
		"numbers in titles":        {[]file{{"a.epub", "物語 1"}, {"b.epub", "物語 2"}}, "a.epub", "b.epub"},
		"wide numbers and notes":   {[]file{{"a.epub", "物語１【電子特典付き】"}, {"b.epub", "物語（２）（文庫）"}}, "a.epub", "b.epub"},
		"第2巻":                      {[]file{{"a.epub", "物語 第1巻"}, {"b.epub", "物語 第2巻"}}, "a.epub", "b.epub"},
		"a first without a number": {[]file{{"a.epub", "物語"}, {"b.epub", "物語 2"}}, "a.epub", "b.epub"},
		"a folder":                 {[]file{{"s/x 1.epub", "始まり"}, {"s/x 2.epub", "終わり"}}, "s/x 1.epub", "s/x 2.epub"},
		"a gap":                    {[]file{{"a.epub", "物語 1"}, {"b.epub", "物語 3"}}, "a.epub", ""},
		"two second volumes":       {[]file{{"a.epub", "物語 1"}, {"b.epub", "物語 2"}, {"c.epub", "物語（2）"}}, "a.epub", ""},
		"a title that is a number": {[]file{{"a.epub", "86"}, {"b.epub", "87"}}, "a.epub", ""},
		"other series":             {[]file{{"a.epub", "物語 1"}, {"b.epub", "別 2"}}, "a.epub", ""},
		"two without a number":     {[]file{{"s/a.epub", "甲"}, {"s/b.epub", "乙"}, {"s/c 2.epub", "丙"}}, "s/a.epub", ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range c.files {
				book(t, filepath.Join(dir, f.path), f.title, f.path)
			}
			books := list(t, library.Open(dir, ""), nil)
			for _, b := range books {
				if b.Path != filepath.Join(dir, c.from) {
					continue
				}
				next, ok := library.Next(books, b)
				if got, _ := filepath.Rel(dir, next.Path); ok != (c.want != "") || ok && got != c.want {
					t.Errorf("next = %q (%v), want %q; books %+v", got, ok, c.want, books)
				}
			}
		})
	}
}

func TestABookIsKnownByItsContent(t *testing.T) {
	dir, cache := t.TempDir(), filepath.Join(t.TempDir(), "c.json")
	a := book(t, filepath.Join(dir, "a.epub"), "甲", "一")
	id := list(t, library.Open(dir, cache), nil)[0].ID
	if err := os.MkdirAll(filepath.Join(dir, "s"), 0o700); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(dir, "s", "b.epub")
	if err := os.Rename(a, b); err != nil {
		t.Fatal(err)
	}
	if got := list(t, library.Open(dir, cache), nil); len(got) != 1 || got[0].ID != id || got[0].Path != b {
		t.Errorf("after a move: %+v", got)
	}
	// The same name with a corrected text: its place has to follow.
	book(t, b, "甲", "二二")
	var was, is string
	got := list(t, library.Open(dir, cache), func(a, b string) { was, is = a, b })
	if was != id || is != got[0].ID || is == id {
		t.Errorf("replaced %q by %q, was %q", was, is, id)
	}
}

func TestABadFileStaysOnTheShelf(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"bad.epub", ".hidden.epub", "note.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := list(t, library.Open(dir, ""), nil); len(got) != 1 || got[0].Err == "" || got[0].Title != "bad" {
		t.Errorf("books = %+v", got)
	}
}

func TestAdd(t *testing.T) {
	dir, from := filepath.Join(t.TempDir(), "Books"), t.TempDir()
	l := library.Open(dir, "")
	a := book(t, filepath.Join(from, "a.epub"), "甲", "一")
	id, err := l.Add(a)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := l.Add(a); err != nil || again != id {
		t.Errorf("again: %q %v", again, err)
	}
	// Another book of the same name replaces nothing.
	if _, err := l.Add(book(t, filepath.Join(from, "x", "a.epub"), "乙", "二")); err != nil {
		t.Fatal(err)
	}
	names, _ := os.ReadDir(dir)
	if len(names) != 2 || names[0].Name() != "a (2).epub" || names[1].Name() != "a.epub" {
		t.Errorf("files = %v", names)
	}
	if _, err := os.Stat(a); err != nil {
		t.Errorf("the original: %v", err)
	}
	if _, err := l.Add(from); err == nil {
		t.Error("a folder was added")
	}
}

func TestPutTakesNoPathFromAName(t *testing.T) {
	data, err := os.ReadFile(book(t, filepath.Join(t.TempDir(), "a.epub"), "甲", "一"))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"本.epub":                          "本.epub",
		"../../.bashrc":                   "_.._.epub",
		"..":                              "book.epub",
		".hidden.epub":                    "hidden.epub",
		"":                                "book.epub",
		"a\nb\x00.epub":                   "a_b_.epub",
		strings.Repeat("本", 90) + ".epub": strings.Repeat("本", 66) + ".epub",
	} {
		dir := t.TempDir()
		if _, err := library.Open(dir, "").Put(bytes.NewReader(data), name); err != nil {
			t.Errorf("%q: %v", name, err)
			continue
		}
		if got, _ := os.ReadDir(dir); len(got) != 1 || got[0].Name() != want {
			t.Errorf("%q became %v, want %q", name, got, want)
		}
	}
	dir := t.TempDir()
	var bad library.BadBook
	if _, err := library.Open(dir, "").Put(strings.NewReader("no"), "a.epub"); !errors.As(err, &bad) {
		t.Errorf("a bad book: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("a bad book left %v", left)
	}
}
