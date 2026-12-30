package epub_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/epub"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/epubtest"
)

func open(t *testing.T, b epubtest.Book) (*epub.Book, error) {
	t.Helper()
	got, err := epub.Open(epubtest.Write(t, filepath.Join(t.TempDir(), "a.epub"), b))
	if err == nil {
		t.Cleanup(func() { _ = got.Close() })
	}
	return got, err
}

func TestCleanKeepsOnlyWhatThePageKnows(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"ruby":             {`<p><ruby>漢<rt>かん</rt></ruby></p>`, `<p data-p="0"><ruby>漢<rt>かん</rt></ruby></p>`},
		"script":           {`<p onclick="x()">a<script>alert(1)</script></p>`, `<p data-p="0">a</p>`},
		"foreign picture":  {`<p><img src="http://evil/x.png"/></p>`, `<p data-p="0"></p>`},
		"own picture":      {`<img src="image/a.png"/>`, `<img src="../image/OPS/image/a.png" alt="">`},
		"foreign link":     {`<p><a href="javascript:x()">a</a></p>`, `<p data-p="0"><a>a</a></p>`},
		"own link":         {`<p><a href="c0.xhtml#n">a</a></p>`, `<p data-p="0"><a href="0?p=0">a</a></p>`},
		"known class":      {`<p class="x tcy">1</p>`, `<p data-p="0" class="tcy">1</p>`},
		"lines in divs":    {`<div><div>一</div><div>二</div></div>`, `<div><div data-p="0">一</div><div data-p="1">二</div></div>`},
		"quote with lines": {`<blockquote><p>一</p><p>二</p></blockquote>`, `<blockquote><p data-p="0">一</p><p data-p="1">二</p></blockquote>`},
		"escaped":          {`<p>&lt;script&gt;</p>`, `<p data-p="0">&lt;script&gt;</p>`},
		"tag that is gone": {`<p><font>a</font></p>`, `<p data-p="0">a</p>`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			b, err := open(t, epubtest.Book{Chapters: []string{c.in}})
			if err != nil {
				t.Fatal(err)
			}
			if got := b.Chapters[0].HTML; got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestReadingsAreNotCounted(t *testing.T) {
	b, err := open(t, epubtest.Book{Chapters: []string{`<p><ruby>漢字<rt>かんじ</rt></ruby> だ</p>`}})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Chapters[0].Chars; got != 3 {
		t.Errorf("chars = %d, want 3", got)
	}
}

func TestADamagedChapterKeepsItsBeginning(t *testing.T) {
	b, err := open(t, epubtest.Book{Chapters: []string{"x"}, Files: map[string]string{"OPS/c0.xhtml": `<html><body><p>一</p><p><em>二`}})
	if err != nil {
		t.Fatal(err)
	}
	c := b.Chapters[0]
	if want := `<p data-p="0">一</p><p data-p="1"><em>二</em></p>`; c.HTML != want || !c.Damaged {
		t.Errorf("damaged %v, %s", c.Damaged, c.HTML)
	}
}

func TestContents(t *testing.T) {
	t.Run("EPUB 3", func(t *testing.T) {
		b, err := open(t, epubtest.Book{Chapters: []string{"<p>一</p>", "<p>二</p>"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(b.Contents) != 2 || b.Contents[1].Title != "第2話" || b.Contents[1].Item != 1 {
			t.Errorf("contents = %+v", b.Contents)
		}
	})
	t.Run("EPUB 2", func(t *testing.T) {
		b, err := open(t, epubtest.Book{Files: map[string]string{
			"OPS/c.xhtml": `<html><body><p>一</p></body></html>`,
			"OPS/toc.ncx": `<ncx><docTitle><text>Book</text></docTitle><navMap><navPoint><navLabel><text>序章</text></navLabel><content src="c.xhtml"/></navPoint></navMap></ncx>`,
			"OPS/book.opf": `<package><metadata><title>古</title></metadata><manifest><item id="c" href="c.xhtml" media-type="application/xhtml+xml"/>` +
				`<item id="n" href="toc.ncx" media-type="application/x-dtbncx+xml"/></manifest><spine toc="n"><itemref idref="c"/></spine></package>`,
		}})
		if err != nil {
			t.Fatal(err)
		}
		if len(b.Contents) != 1 || b.Contents[0].Title != "序章" {
			t.Errorf("contents = %+v", b.Contents)
		}
	})
}

func TestMeta(t *testing.T) {
	cases := map[string]string{
		"EPUB 3":  `<meta property="belongs-to-collection" id="s">物語</meta><meta refines="#s" property="group-position">2</meta>`,
		"calibre": `<meta name="calibre:series" content="物語"/><meta name="calibre:series_index" content="2"/>`,
	}
	for name, meta := range cases {
		t.Run(name, func(t *testing.T) {
			m, err := epub.ReadMeta(epubtest.Write(t, filepath.Join(t.TempDir(), "a.epub"), epubtest.Book{Title: "本", Meta: meta, Chapters: []string{""}}))
			if err != nil {
				t.Fatal(err)
			}
			if want := (epub.Meta{Title: "本", Author: "作者", Series: "物語", Volume: "2"}); m != want {
				t.Errorf("got %+v", m)
			}
		})
	}
}

func TestHostileBooks(t *testing.T) {
	cases := map[string]struct {
		book epubtest.Book
		want string
	}{
		"a bomb":          {epubtest.Book{Chapters: []string{strings.Repeat(" ", 33<<20)}}, "too large"},
		"too much text":   {epubtest.Book{Chapters: []string{strings.Repeat(" ", 9<<20), strings.Repeat(" ", 9<<20)}}, "too large"},
		"many tags":       {epubtest.Book{Chapters: []string{strings.Repeat("<p/>", 3<<20)}}, "too much text"},
		"a long index":    {epubtest.Book{Chapters: []string{""}, Meta: strings.Repeat("<meta/>", 1<<20)}, "too large"},
		"deep tags":       {epubtest.Book{Chapters: []string{strings.Repeat("<div>", 5000)}}, "too deeply"},
		"no chapters":     {epubtest.Book{}, "no chapters"},
		"a missing entry": {epubtest.Book{Chapters: []string{""}, Files: map[string]string{"META-INF/container.xml": `<container><rootfiles><rootfile full-path="../../etc/passwd"/></rootfiles></container>`}}, "not in the book"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := open(t, c.book); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
	t.Run("not a zip", func(t *testing.T) {
		name := filepath.Join(t.TempDir(), "a.epub")
		if err := os.WriteFile(name, []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := epub.Open(name); err == nil {
			t.Error("opened")
		}
	})
}

func TestProtection(t *testing.T) {
	lock := func(uri string) map[string]string {
		return map[string]string{"META-INF/encryption.xml": `<encryption><EncryptedData><CipherData><CipherReference URI="` + uri + `"/></CipherData></EncryptedData></encryption>`}
	}
	if _, err := open(t, epubtest.Book{Chapters: []string{"x"}, Files: lock("OPS/c0.xhtml")}); !errors.Is(err, epub.ErrProtected) {
		t.Errorf("a locked chapter: %v", err)
	}
	if _, err := open(t, epubtest.Book{Chapters: []string{"x"}, Files: lock("OPS/font.otf")}); err != nil {
		t.Errorf("a scrambled font: %v", err)
	}
}

func TestOnlyDeclaredPicturesAreServed(t *testing.T) {
	b, err := open(t, epubtest.Book{Chapters: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	r, kind, err := b.Image("OPS/image/a.png")
	if err != nil || kind != "image/png" {
		t.Fatalf("declared: %q %v", kind, err)
	}
	_ = r.Close()
	if _, _, err := b.Image("OPS/book.opf"); err == nil {
		t.Error("the package file was served")
	}
}

// These took seconds to minutes when text was joined piece by piece.
func TestLongTitlesAreCheap(t *testing.T) {
	nav := `<html><body><nav type="toc"><a href="c0.xhtml">` + strings.Repeat("x<i/>", 1<<18) + `</a></nav></body></html>`
	begin := time.Now()
	b, err := open(t, epubtest.Book{Title: "x" + strings.Repeat("[]", 1<<18), Chapters: []string{"x"}, Files: map[string]string{"OPS/nav.xhtml": nav}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(b.Title)); n != 301 {
		t.Errorf("title of %d", n)
	}
	if len(b.Contents) != 1 || len([]rune(b.Contents[0].Title)) != 301 {
		t.Errorf("contents of %d lines", len(b.Contents))
	}
	if took := time.Since(begin); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}
