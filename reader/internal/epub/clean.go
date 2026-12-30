package epub

import (
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode"
)

var (
	keep = set("p div span br ruby rt rp rb h1 h2 h3 h4 h5 h6 em strong b i ul ol li hr blockquote sub sup section dl dt dd table tr td th tbody")
	drop = set("head script style iframe object embed form input button audio video template noscript math")
	void = set("br hr img")
	// A paragraph has a number of its own; a box gets one when text stands in it
	// directly, as in books that put every line in a div.
	para = set("p h1 h2 h3 h4 h5 h6 dt")
	box  = set("div section blockquote li dd td th")
	// What the reader's own stylesheet knows; every other class goes.
	class = map[string]string{
		"tcy": "tcy", "em-dot": "dots", "em-sesame": "dots", "bold": "strong", "gfont": "gothic",
		"start-1em": "in1", "start-2em": "in2", "start-3em": "in3", "section": "mid", "align-end": "end",
	}
)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// cleaner copies the allowed part of one document and numbers its paragraphs.
type cleaner struct {
	book  *Book
	name  string
	out   []byte
	c     Chapter
	open  []tag
	depth int
	skip  int  // depth inside a dropped tag
	ruby  int  // inside rt: a reading is not text of the book
	inner bool // inside a numbered paragraph
}

type tag struct {
	name   string
	at     int // where in out an attribute can still be added
	number bool
}

func (b *Book) clean(name string) (Chapter, error) {
	data, err := b.readText(name)
	if err != nil {
		return Chapter{}, err
	}
	w := cleaner{book: b, name: name}
	d := lenient(data)
	for {
		tok, err := d.Token()
		if err != nil {
			w.c.Damaged = !errors.Is(err, io.EOF)
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if w.depth++; w.depth > maxDepth {
				return Chapter{}, errors.New("the tags are nested too deeply")
			}
			w.start(t)
			if w.book.html+len(w.out) > maxHTML {
				return Chapter{}, errors.New("the book holds too much text")
			}
		case xml.EndElement:
			w.depth--
			w.end(strings.ToLower(t.Name.Local))
		case xml.CharData:
			w.text(string(t))
		}
	}
	for len(w.open) > 0 {
		w.close()
	}
	b.html += len(w.out)
	w.c.HTML = string(w.out)
	return w.c, nil
}

func (w *cleaner) start(t xml.StartElement) {
	n := strings.ToLower(t.Name.Local)
	switch {
	case w.skip > 0 || drop[n]:
		w.skip++
	case n == "img":
		w.picture(attr(t, "src"))
	case n == "image":
		w.picture(attr(t, "href"))
	case n == "a":
		w.out = append(w.out, "<a"...)
		w.open = append(w.open, tag{name: n, at: len(w.out)})
		if i, ok := w.book.docs[resolve(w.name, attr(t, "href"))]; ok {
			w.out = fmt.Appendf(w.out, ` href="%d?p=0"`, i)
		}
		w.out = append(w.out, '>')
	case keep[n]:
		w.out = append(w.out, "<"+n...)
		at := len(w.out)
		var cl []string
		for _, one := range strings.Fields(attr(t, "class")) {
			if class[one] != "" {
				cl = append(cl, class[one])
			}
		}
		if len(cl) > 0 {
			w.out = fmt.Appendf(w.out, ` class="%s"`, strings.Join(cl, " "))
		}
		w.out = append(w.out, '>')
		if void[n] {
			return
		}
		w.open = append(w.open, tag{name: n, at: at})
		if para[n] && !w.inner {
			w.number(len(w.open) - 1)
		}
		if n == "rt" || n == "rp" {
			w.ruby++
		}
	}
}

// number makes the i-th open tag the next paragraph.
func (w *cleaner) number(i int) {
	w.out = slices.Insert(w.out, w.open[i].at, fmt.Appendf(nil, ` data-p="%d"`, w.c.Paras)...)
	w.open[i].number, w.inner = true, true
	w.c.Paras++
}

func (w *cleaner) end(n string) {
	switch {
	case w.skip > 0:
		w.skip--
	case len(w.open) > 0 && w.open[len(w.open)-1].name == n:
		w.close()
	}
}

func (w *cleaner) close() {
	t := w.open[len(w.open)-1]
	w.open = w.open[:len(w.open)-1]
	w.out = append(w.out, "</"+t.name+">"...)
	if t.name == "rt" || t.name == "rp" {
		w.ruby--
	}
	if t.number {
		w.inner = false
	}
}

func (w *cleaner) text(s string) {
	if w.skip > 0 {
		return
	}
	chars := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			chars++
		}
	}
	if chars > 0 && !w.inner {
		for i := len(w.open) - 1; i >= 0; i-- {
			if box[w.open[i].name] {
				w.number(i)
				break
			}
		}
	}
	w.out = append(w.out, html.EscapeString(s)...)
	if w.ruby == 0 {
		w.c.Chars += chars
	}
}

func (w *cleaner) picture(src string) {
	if p := resolve(w.name, src); w.book.images[p] != "" {
		w.out = fmt.Appendf(w.out, `<img src="../image/%s" alt="">`, html.EscapeString((&url.URL{Path: p}).EscapedPath()))
		w.c.Pictures++
	}
}
