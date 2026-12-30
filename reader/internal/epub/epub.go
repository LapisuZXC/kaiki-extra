// Package epub reads light novels out of EPUB files. A book is foreign input:
// what it may unpack is bounded, nothing of it touches the disk, and only an
// allowlist of tags reaches the page.
package epub

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
)

// Limits on what one book may cost. The largest light novels hold a few hundred
// documents and some megabytes of text.
const (
	maxFiles = 20000
	maxEntry = 32 << 20 // a picture
	maxText  = 16 << 20 // all chapters, as they are in the file
	maxHTML  = 32 << 20 // all chapters, cleaned
	maxIndex = 2 << 20  // each file that describes the book: XML costs many times its size
	maxLines = 10000    // of the contents
	maxDepth = 200
	maxTitle = 300 // characters
)

// ErrProtected says the text is encrypted by a shop.
var ErrProtected = errors.New("the book is copy protected")

// Meta is what a shelf shows of a book.
type Meta struct {
	Title, Author string
	// Series and Volume are what the book says of itself; empty when it is silent.
	Series, Volume string
}

// Entry is one line of the contents. A heading only groups what follows it.
type Entry struct {
	Title   string
	Item    int
	Heading bool
}

// Chapter is one cleaned document of the book. Its HTML is served at
// c/<number> below the book's address, with the pictures at image/<name>.
type Chapter struct {
	HTML  string
	Paras int
	Chars int
	// Pictures counts them; a chapter of one and no text is a plate.
	Pictures int
	// Damaged says the document broke off: HTML holds what came before.
	Damaged bool
}

// Book is an open EPUB. Paragraph numbers are the same every time.
type Book struct {
	Meta
	Contents []Entry
	Chapters []Chapter

	zip    *zip.ReadCloser
	files  map[string]*zip.File
	images map[string]string // path in the zip -> media type
	docs   map[string]int    // path in the zip -> chapter
	text   int               // bytes of chapters unpacked so far
	html   int               // bytes of chapters cleaned so far
}

type item struct {
	ID    string `xml:"id,attr"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"media-type,attr"`
	Props string `xml:"properties,attr"`
}

type opf struct {
	Title  string `xml:"metadata>title"`
	Author string `xml:"metadata>creator"`
	Metas  []struct {
		ID       string `xml:"id,attr"`
		Name     string `xml:"name,attr"`
		Content  string `xml:"content,attr"`
		Property string `xml:"property,attr"`
		Refines  string `xml:"refines,attr"`
		Text     string `xml:",chardata"`
	} `xml:"metadata>meta"`
	Manifest []item `xml:"manifest>item"`
	Spine    struct {
		NCX  string `xml:"toc,attr"`
		Refs []struct {
			Ref string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

// ReadMeta reads the title page only.
func ReadMeta(name string) (Meta, error) {
	b, _, _, err := open(name)
	if err != nil {
		return Meta{}, err
	}
	return b.Meta, b.Close()
}

// Open reads and cleans the whole book. Close it: pictures are read on demand.
func Open(name string) (*Book, error) {
	b, pkg, root, err := open(name)
	if err != nil {
		return nil, err
	}
	if err := b.load(pkg, root); err != nil {
		_ = b.Close()
		return nil, err
	}
	return b, nil
}

// Close lets go of the file.
func (b *Book) Close() error { return b.zip.Close() }

func open(name string) (b *Book, pkg opf, root string, err error) {
	z, err := zip.OpenReader(name)
	if err != nil {
		return nil, pkg, "", fmt.Errorf("not an EPUB: %w", err)
	}
	defer func() {
		if err != nil {
			_ = z.Close()
		}
	}()
	if len(z.File) > maxFiles {
		return nil, pkg, "", errors.New("the book holds too many files")
	}
	b = &Book{zip: z, files: map[string]*zip.File{}, images: map[string]string{}, docs: map[string]int{}}
	for _, f := range z.File {
		b.files[f.Name] = f
	}
	var box struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := b.xml("META-INF/container.xml", &box); err != nil {
		return nil, pkg, "", fmt.Errorf("not an EPUB: %w", err)
	}
	if len(box.Roots) == 0 {
		return nil, pkg, "", errors.New("not an EPUB: it names no package")
	}
	root = box.Roots[0].Path
	if err := b.xml(root, &pkg); err != nil {
		return nil, pkg, "", err
	}
	b.Meta = pkg.meta()
	return b, pkg, root, nil
}

func (p opf) meta() Meta {
	m := Meta{Title: strings.TrimSpace(p.Title), Author: strings.TrimSpace(p.Author)}
	collection := ""
	for _, e := range p.Metas {
		switch {
		case e.Property == "belongs-to-collection" && m.Series == "":
			m.Series, collection = strings.TrimSpace(e.Text), "#"+e.ID
		case e.Name == "calibre:series" && m.Series == "":
			m.Series = strings.TrimSpace(e.Content)
		case e.Name == "calibre:series_index" && m.Volume == "":
			m.Volume = strings.TrimSpace(e.Content)
		}
	}
	for _, e := range p.Metas {
		if collection != "" && e.Property == "group-position" && e.Refines == collection {
			m.Volume = strings.TrimSpace(e.Text)
		}
	}
	for _, s := range []*string{&m.Title, &m.Author, &m.Series, &m.Volume} {
		*s = shorten(*s)
	}
	return m
}

func shorten(s string) string {
	if r := []rune(s); len(r) > maxTitle {
		return string(r[:maxTitle]) + "…"
	}
	return s
}

func (b *Book) load(pkg opf, root string) error {
	byID, nav := map[string]string{}, ""
	for _, it := range pkg.Manifest {
		p := resolve(root, it.Href)
		byID[it.ID] = p
		switch it.Type {
		case "image/jpeg", "image/png", "image/gif", "image/webp":
			b.images[p] = it.Type
		}
		if strings.Contains(" "+it.Props+" ", " nav ") {
			nav = p
		}
	}
	var order []string
	for _, s := range pkg.Spine.Refs {
		p := byID[s.Ref]
		if _, twice := b.docs[p]; p == "" || twice {
			continue
		}
		b.docs[p] = len(order)
		order = append(order, p)
	}
	if len(order) == 0 {
		return errors.New("the book has no chapters")
	}
	if b.protected() {
		return ErrProtected
	}
	for _, p := range order {
		c, err := b.clean(p)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		b.Chapters = append(b.Chapters, c)
	}
	if nav != "" {
		b.nav(nav)
	}
	if ncx := byID[pkg.Spine.NCX]; len(b.Contents) == 0 && ncx != "" {
		b.ncx(ncx)
	}
	// Two lines opening the same document: the first names the part.
	for i := range b.Contents[:max(0, len(b.Contents)-1)] {
		b.Contents[i].Heading = b.Contents[i].Item == b.Contents[i+1].Item
	}
	return nil
}

// protected says a chapter is encrypted. Scrambled fonts alone are common and harmless.
func (b *Book) protected() bool {
	var e struct {
		Data []struct {
			Ref struct {
				URI string `xml:"URI,attr"`
			} `xml:"CipherData>CipherReference"`
		} `xml:"EncryptedData"`
	}
	if b.xml("META-INF/encryption.xml", &e) != nil {
		return false
	}
	for _, d := range e.Data {
		// The address counts from the root of the book, not from META-INF.
		if _, ok := b.docs[resolve("root", d.Ref.URI)]; ok {
			return true
		}
	}
	return false
}

func (b *Book) read(name string, limit int) ([]byte, error) {
	f := b.files[name]
	if f == nil {
		return nil, fmt.Errorf("%s is not in the book", name)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if len(data) > limit {
		return nil, fmt.Errorf("%s is too large", name)
	}
	return data, err
}

func (b *Book) readText(name string) ([]byte, error) {
	data, err := b.read(name, maxText-b.text)
	b.text += len(data)
	return data, err
}

func (b *Book) xml(name string, v any) error {
	data, err := b.read(name, maxIndex)
	if err != nil {
		return err
	}
	return xml.Unmarshal(data, v)
}

// Image opens a picture the book declares; nothing else can be fetched.
func (b *Book) Image(name string) (io.ReadCloser, string, error) {
	kind, f := b.images[name], b.files[name]
	if kind == "" || f == nil || f.UncompressedSize64 > maxEntry {
		return nil, "", errors.New("no such picture")
	}
	r, err := f.Open() // fails when more comes out than the size says
	return r, kind, err
}

func resolve(from, href string) string {
	u, err := url.Parse(href)
	if err != nil || u.IsAbs() || u.Host != "" || u.Path == "" {
		return ""
	}
	return path.Join(path.Dir(from), u.Path)
}

func lenient(data []byte) *xml.Decoder {
	d := xml.NewDecoder(strings.NewReader(string(data)))
	d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	return d
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// nav reads the contents of an EPUB 3.
func (b *Book) nav(name string) {
	data, err := b.read(name, maxIndex)
	if err != nil {
		return
	}
	var title strings.Builder
	d, in, link, href := lenient(data), false, false, ""
	for {
		tok, err := d.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "nav":
				in = attr(t, "type") == "toc"
			case "a":
				link, href = in, attr(t, "href")
				title.Reset()
			}
		case xml.CharData:
			if link && title.Len() < 4*maxTitle {
				title.Write(t)
			}
		case xml.EndElement:
			switch {
			case t.Name.Local == "nav":
				in = false
			case t.Name.Local == "a" && link:
				link = false
				b.entry(name, title.String(), href)
			}
		}
	}
}

// ncx reads the contents of an EPUB 2.
func (b *Book) ncx(name string) {
	data, err := b.read(name, maxIndex)
	if err != nil {
		return
	}
	var title strings.Builder
	d, in := lenient(data), false
	for {
		tok, err := d.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "navLabel":
				in = true
				title.Reset()
			case "content":
				b.entry(name, title.String(), attr(t, "src"))
			case "pageList":
				return
			}
		case xml.CharData:
			if in && title.Len() < 4*maxTitle {
				title.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "navLabel" {
				in = false
			}
		}
	}
}

func (b *Book) entry(from, title, href string) {
	title = shorten(strings.TrimSpace(title))
	if n, ok := b.docs[resolve(from, href)]; ok && title != "" && len(b.Contents) < maxLines {
		b.Contents = append(b.Contents, Entry{Title: title, Item: n})
	}
}
