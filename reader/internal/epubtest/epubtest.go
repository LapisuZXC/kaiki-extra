// Package epubtest writes small books for the tests; no real book is in the repository.
package epubtest

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Book describes an EPUB. Files are added as they are, over the generated ones.
type Book struct {
	Title    string
	Meta     string   // extra elements of the metadata
	Chapters []string // the body of each document
	Files    map[string]string
}

// Write puts the book at path, which may be in folders that do not exist yet.
func Write(t testing.TB, path string, b Book) string {
	t.Helper()
	files := map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="OPS/book.opf"/></rootfiles></container>`,
		"OPS/image/a.png":        "\x89PNG\r\n\x1a\n",
	}
	var manifest, spine, nav strings.Builder
	for i, body := range b.Chapters {
		fmt.Fprintf(&manifest, `<item id="c%d" href="c%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, i)
		fmt.Fprintf(&nav, `<li><a href="c%d.xhtml">第%d話</a></li>`, i, i+1)
		files[fmt.Sprintf("OPS/c%d.xhtml", i)] = `<html><head><title>x</title></head><body>` + body + `</body></html>`
	}
	files["OPS/nav.xhtml"] = `<html><body><nav epub:type="toc"><ol>` + nav.String() + `</ol></nav></body></html>`
	files["OPS/book.opf"] = `<package><metadata><title>` + b.Title + `</title><creator>作者</creator>` + b.Meta + `</metadata><manifest>` +
		manifest.String() + `<item id="nav" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/>` +
		`<item id="a" href="image/a.png" media-type="image/png"/></manifest><spine>` + spine.String() + `</spine></package>`
	for name, data := range b.Files {
		files[name] = data
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, data := range files {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write([]byte(data))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}
