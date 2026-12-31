// Package web serves the shelf and the books to the browser of one user. Web
// pages, other users of the machine and the books themselves are not trusted.
package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/epub"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/library"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/lines"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/state"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/theme"
)

// Port and Origin never change: Jiten Reader is told the address once.
const (
	Port   = 4747
	Origin = "http://localhost:4747"
)

// Mark ends the title of every page, so that its window can be found.
const Mark = " · 怪奇 Reader"

const (
	cachedBooks = 3
	maxBook     = 512 << 20 // one with many colour plates has some 100 MB
	bookType    = "application/epub+zip"
)

//go:embed assets
var assets embed.FS

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"in": func(series string, books []library.Book) (in []library.Book) {
		for _, b := range books {
			if b.Series == series {
				in = append(in, b)
			}
		}
		return in
	},
}).ParseFS(assets, "assets/*.html"))

// Server is the reader's site.
type Server struct {
	Library *library.Library
	State   *state.State
	Lines   *lines.Lines
	Theme   *theme.Source
	// Owner tells who is asking; it must return UID for a request to be served.
	Owner func(client, server netip.AddrPort) (int, error)
	UID   int

	mu    sync.Mutex
	books []*open // used last comes last
}

type open struct {
	id     string
	book   *epub.Book
	before []int // characters before each chapter
	total  int
}

type ownKey struct{}

// ConnContext asks once per connection who holds its other end.
func (s *Server) ConnContext(ctx context.Context, c net.Conn) context.Context {
	client, err1 := netip.ParseAddrPort(c.RemoteAddr().String())
	server, err2 := netip.ParseAddrPort(c.LocalAddr().String())
	own := false
	if err1 == nil && err2 == nil {
		uid, err := s.Owner(client, server)
		own = err == nil && uid == s.UID
	}
	return context.WithValue(ctx, ownKey{}, own)
}

// Handler returns the whole site behind its checks.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, name := range []string{"words.css", "reader.css", "reader.js", "lines.css", "lines.js", "shelf.css", "shelf.js", "theme.js", "add.js", "add.css"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, assets, "assets/"+name)
		})
	}
	mux.HandleFunc("GET /{$}", s.shelf)
	mux.HandleFunc("GET /setup", s.setup)
	mux.HandleFunc("GET /continue", s.resume)
	mux.HandleFunc("GET /b/{id}", s.book)
	mux.HandleFunc("GET /b/{id}/c/{n}", s.chapter)
	mux.HandleFunc("GET /b/{id}/image/{name...}", s.image)
	mux.HandleFunc("PUT /b/{id}/place", s.place)
	mux.HandleFunc("PUT /look", s.look)
	mux.HandleFunc("POST /books", s.add)
	mux.HandleFunc("GET /theme.css", s.colours)
	mux.HandleFunc("GET /events", s.events)
	mux.HandleFunc("GET /lines", s.linesPage)
	mux.HandleFunc("GET /lines/events", s.lineEvents)
	mux.HandleFunc("POST /lines", s.addLine)
	mux.HandleFunc("DELETE /lines", s.clearLines)
	mux.HandleFunc("DELETE /lines/{id}", s.removeLine)
	return guard(mux)
}

func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refuse := func(why string) { http.Error(w, why, http.StatusForbidden) }
		if own, _ := r.Context().Value(ownKey{}).(bool); !own {
			refuse("this reader belongs to another user")
			return
		}
		read := r.Method == http.MethodGet || r.Method == http.MethodHead
		switch r.Host {
		case "localhost:4747":
		case "127.0.0.1:4747", "[::1]:4747":
			if read { // Jiten Reader knows the other name only
				http.Redirect(w, r, Origin+r.URL.RequestURI(), http.StatusFound)
				return
			}
			fallthrough
		default: // a web page can point its own name at this machine
			refuse("wrong host")
			return
		}
		site := r.Header.Get("Sec-Fetch-Site")
		if (site == "cross-site" || site == "same-site") && r.Header.Get("Sec-Fetch-Mode") != "navigate" {
			refuse("not for other sites")
			return
		}
		// A link from elsewhere may show a page, but ?p would save its place.
		if site != "" && site != "same-origin" && site != "none" && r.URL.RawQuery != "" {
			http.Redirect(w, r, Origin+r.URL.EscapedPath(), http.StatusFound)
			return
		}
		// Neither type can be sent by a form of another site.
		kind := r.Header.Get("Content-Type")
		if !read && (r.Header.Get("Origin") != Origin || kind != "application/json" && kind != bookType) {
			refuse("not for other sites")
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) list() ([]library.Book, error) {
	return s.Library.Books(func(was, is string) { _ = s.State.Replaced(was, is) })
}

// find returns a book of the library, parsed. The file is looked up each time:
// it may have moved since.
func (s *Server) find(id string) (*open, []library.Book, library.Book, error) {
	books, err := s.list()
	if err != nil {
		return nil, nil, library.Book{}, err
	}
	i := slices.IndexFunc(books, func(b library.Book) bool { return b.ID == id && id != "" })
	if i < 0 {
		return nil, nil, library.Book{}, errMissing
	}
	o, err := s.parsed(id, books[i].Path)
	return o, books, books[i], err
}

var errMissing = errors.New("this book is not in the library")

func (s *Server) parsed(id, path string) (*open, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.books, func(o *open) bool { return o.id == id }); i >= 0 {
		o := s.books[i]
		s.books = append(slices.Delete(s.books, i, i+1), o)
		return o, nil
	}
	b, err := epub.Open(path)
	if err != nil {
		return nil, err
	}
	o := &open{id: id, book: b}
	for _, c := range b.Chapters {
		o.before = append(o.before, o.total)
		o.total += c.Chars
	}
	s.books = append(s.books, o)
	if len(s.books) > cachedBooks {
		// Not closed: a request may be reading a picture. The file goes with it.
		s.books = slices.Delete(s.books, 0, 1)
	}
	return o, nil
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	code := http.StatusInternalServerError
	if errors.Is(err, errMissing) {
		code = http.StatusNotFound
	}
	render(w, code, "error.html", map[string]any{"Error": err.Error()})
}

func render(w http.ResponseWriter, code int, name string, v any) {
	var out bytes.Buffer
	if err := pages.ExecuteTemplate(&out, name, v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(out.Bytes())
}

func (s *Server) shelf(w http.ResponseWriter, r *http.Request) {
	books, err := s.list()
	if err != nil {
		fail(w, r, err)
		return
	}
	percent, series := map[string]int{}, []string{}
	var last *library.Book
	for i, b := range books {
		if p, ok := s.State.Place(b.ID); ok {
			percent[b.ID] = p.Percent
		}
		if b.Err == "" && b.ID == s.State.Last() {
			last = &books[i]
		}
		if !slices.Contains(series, b.Series) {
			series = append(series, b.Series)
		}
	}
	render(w, http.StatusOK, "shelf.html", map[string]any{
		"Books": books, "Series": series, "Percent": percent, "Last": last, "Dir": s.Library.Dir(),
	})
}

// SiteRule is what Jiten Reader takes under "Extra Meta".
const SiteRule = `[{"host": "` + Origin + `/*", "auto": true, "parseVisibleObserver": true, "addedObserver": {"notifyFor": "[data-p]"}}]`

func (s *Server) setup(w http.ResponseWriter, _ *http.Request) {
	render(w, http.StatusOK, "setup.html", map[string]any{"Rule": SiteRule})
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	to := "/"
	if _, _, b, err := s.find(s.State.Last()); err == nil {
		to = "/b/" + b.ID
	}
	http.Redirect(w, r, to, http.StatusFound)
}

func (s *Server) book(w http.ResponseWriter, r *http.Request) {
	o, _, b, err := s.find(r.PathValue("id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	p, _ := s.State.Place(b.ID)
	p = clamp(p, o.book)
	http.Redirect(w, r, fmt.Sprintf("/b/%s/c/%d?p=saved", b.ID, p.Chapter), http.StatusFound)
}

// clamp keeps a place inside a book that may have become shorter.
func clamp(p state.Place, b *epub.Book) state.Place {
	p.Chapter = min(max(p.Chapter, 0), len(b.Chapters)-1)
	p.Para = min(max(p.Para, 0), max(0, b.Chapters[p.Chapter].Paras-1))
	return p
}

func (s *Server) chapter(w http.ResponseWriter, r *http.Request) {
	o, books, at, err := s.find(r.PathValue("id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	b := o.book
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n >= len(b.Chapters) {
		http.NotFound(w, r)
		return
	}
	current, title, part := -1, at.Title, ""
	for i, e := range b.Contents {
		if e.Item <= n && !e.Heading {
			current = i
		}
	}
	if current >= 0 {
		title = b.Contents[current].Title
		for _, e := range b.Contents[:current] {
			if e.Heading {
				part, _, _ = strings.Cut(e.Title, "　")
			}
		}
	}
	p, _ := s.State.Place(at.ID)
	var here state.Place
	if stored := clamp(p, b); stored.Chapter == n {
		here = stored
	}
	next, more := library.Next(books, at)
	c := b.Chapters[n]
	render(w, http.StatusOK, "reader.html", map[string]any{
		"Book": at, "Contents": b.Contents, "N": n, "Last": len(b.Chapters) - 1, "Look": s.State.Look(),
		"Current": current, "Title": title, "Part": part, "Para": here.Para, "At": here.Part, "Rev": p.Rev, "Order": p.Order,
		"Picture": c.Pictures == 1 && c.Chars == 0, "Damaged": c.Damaged,
		"Before": o.before[n], "Chars": c.Chars, "Total": max(1, o.total),
		"Next": next, "More": more,
		"Text": template.HTML(c.HTML), //nolint:gosec // cleaned by package epub
	})
}

func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	o, _, _, err := s.find(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	picture, kind, err := o.book.Image(r.PathValue("name"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = picture.Close() }()
	w.Header().Set("Content-Type", kind)
	_, _ = io.Copy(w, picture)
}

func decode(w http.ResponseWriter, r *http.Request, v any, most int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(v); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func (s *Server) place(w http.ResponseWriter, r *http.Request) {
	o, _, b, err := s.find(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var p state.Place
	if !decode(w, r, &p, 1024) {
		return
	}
	if p.Chapter < 0 || p.Chapter >= len(o.book.Chapters) || p.Para < 0 || p.Part < 0 || p.Part >= 1 || p.Percent < 0 || p.Percent > 100 || len(p.Tab) > 64 {
		http.Error(w, "no such place", http.StatusBadRequest)
		return
	}
	now, err := s.State.Move(b.ID, clamp(p, o.book))
	code := http.StatusOK
	switch {
	case errors.Is(err, state.ErrStale):
		code = http.StatusConflict
	case err != nil:
		http.Error(w, "the place could not be saved", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"rev": now.Rev, "chapter": now.Chapter})
}

// add takes a book that was dropped on a page or chosen in its dialog.
func (s *Server) add(w http.ResponseWriter, r *http.Request) {
	id, err := s.Library.Put(http.MaxBytesReader(w, r.Body, maxBook), r.URL.Query().Get("name"))
	var bad library.BadBook
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &bad):
		http.Error(w, bad.Error(), http.StatusUnprocessableEntity)
	case errors.As(err, &large):
		http.Error(w, "the file is too large", http.StatusRequestEntityTooLarge)
	case errors.Is(err, library.ErrClosed):
		http.Error(w, "the reader may not write to "+s.Library.Dir()+": open the file with kaiki-reader instead", http.StatusInternalServerError)
	case err != nil:
		http.Error(w, "the book could not be saved", http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id": id})
	}
}

func (s *Server) look(w http.ResponseWriter, r *http.Request) {
	var l state.Look
	if !decode(w, r, &l, 1024) {
		return
	}
	if !l.Valid() {
		http.Error(w, "no such look", http.StatusBadRequest)
		return
	}
	if err := s.State.SetLook(l); err != nil {
		http.Error(w, "the look could not be saved", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) colours(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write([]byte(s.Theme.Current(r.Context()).CSS()))
}

// events sends each new palette. A page asks for it only while it is seen.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	out := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(p theme.Palette) error {
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return err
		}
		return out.Flush()
	}
	palettes := s.Theme.Watch(r.Context())
	if send(s.Theme.Current(r.Context())) != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case p := <-palettes:
			if send(p) != nil {
				return
			}
		}
	}
}
