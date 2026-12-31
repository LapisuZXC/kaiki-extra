package web_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/epubtest"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/library"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/lines"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/state"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/theme"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/web"
)

type site struct {
	*httptest.Server
	t     *testing.T
	owner atomic.Int64
	dir   string
	lib   *library.Library
}

func start(t *testing.T) *site {
	t.Helper()
	s := &site{t: t, dir: t.TempDir()}
	s.owner.Store(7)
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := lines.Open(filepath.Join(t.TempDir(), "l.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.lib = library.Open(s.dir, "")
	srv := &web.Server{
		Library: s.lib, State: st, Lines: ln, UID: 7,
		Theme: theme.NewSource("", func(context.Context) ([]byte, error) { return nil, errors.New("none") }, time.Hour),
		Owner: func(_, _ netip.AddrPort) (int, error) { return int(s.owner.Load()), nil },
	}
	s.Server = httptest.NewUnstartedServer(srv.Handler())
	s.Config.ConnContext = srv.ConnContext
	s.Start()
	t.Cleanup(s.Close)
	return s
}

func (s *site) add(name string, b epubtest.Book) string {
	s.t.Helper()
	id, err := library.Hash(epubtest.Write(s.t, filepath.Join(s.dir, name), b))
	if err != nil {
		s.t.Fatal(err)
	}
	return id
}

// ask sends what the reader's own page would, changed by the pairs.
func (s *site) ask(method, path, body string, header ...string) (*http.Response, string) {
	s.t.Helper()
	r, err := http.NewRequestWithContext(s.t.Context(), method, s.URL+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	r.Host = "localhost:4747"
	if method != http.MethodGet {
		r.Header.Set("Origin", web.Origin)
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i < len(header); i += 2 {
		if header[i] == "Host" {
			r.Host = header[i+1]
		} else {
			r.Header.Set(header[i], header[i+1])
		}
	}
	c := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := c.Do(r)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	return resp, string(data)
}

func TestWhoIsRefused(t *testing.T) {
	s := start(t)
	look := `{"mode":"h","space":3,"size":24,"reading":"show"}`
	cases := map[string]struct {
		method, body string
		header       []string
		want         int
	}{
		"own page":          {"GET", "", nil, 200},
		"own save":          {"PUT", look, nil, 204},
		"rebound name":      {"GET", "", []string{"Host", "evil.example:4747"}, 403},
		"other name":        {"GET", "", []string{"Host", "127.0.0.1:4747"}, 302},
		"save by address":   {"PUT", look, []string{"Host", "127.0.0.1:4747"}, 403},
		"other site's save": {"PUT", look, []string{"Origin", "https://evil.example"}, 403},
		"save, no origin":   {"PUT", look, []string{"Origin", ""}, 403},
		"a form":            {"PUT", look, []string{"Content-Type", "text/plain"}, 403},
		"other site's img":  {"GET", "", []string{"Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "no-cors"}, 403},
		"a link from there": {"GET", "", []string{"Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "navigate"}, 200},
		"nonsense":          {"PUT", `{"mode":"x"}`, nil, 400},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := "/"
			if c.method == "PUT" {
				path = "/look"
			}
			if resp, body := s.ask(c.method, path, c.body, c.header...); resp.StatusCode != c.want {
				t.Errorf("status %d, want %d: %s", resp.StatusCode, c.want, body)
			}
		})
	}
	s.owner.Store(8)
	if resp, _ := s.ask("GET", "/", ""); resp.StatusCode != 403 {
		t.Errorf("another user got %d", resp.StatusCode)
	}
}

func TestReadingOn(t *testing.T) {
	s := start(t)
	id := s.add("a.epub", epubtest.Book{Title: "甲", Chapters: []string{"<p>一</p>", "<p>二</p><p>三</p>"}})
	to := func(path string) string {
		resp, _ := s.ask("GET", path, "")
		return resp.Header.Get("Location")
	}
	if got := to("/continue"); got != "/" {
		t.Errorf("before the first book: %q", got)
	}
	if got := to("/b/" + id); got != "/b/"+id+"/c/0?p=saved" {
		t.Errorf("a new book: %q", got)
	}
	s.ask("GET", "/b/"+id+"/c/1", "")
	if got := to("/continue"); got != "/" {
		t.Error("a GET moved the place")
	}
	resp, body := s.ask("PUT", "/b/"+id+"/place", `{"chapter":1,"para":1,"part":0.5,"percent":60,"rev":0,"tab":"x","order":1}`)
	var got struct{ Rev int64 }
	if err := json.Unmarshal([]byte(body), &got); err != nil || resp.StatusCode != 200 || got.Rev != 1 {
		t.Fatalf("save: %d %s", resp.StatusCode, body)
	}
	if to("/continue") != "/b/"+id || to("/b/"+id) != "/b/"+id+"/c/1?p=saved" {
		t.Errorf("after: %q, %q", to("/continue"), to("/b/"+id))
	}
	if _, body := s.ask("GET", "/b/"+id+"/c/1", ""); !strings.Contains(body, `data-para="1" data-part="0.5"`) {
		t.Errorf("the page does not know its place: %s", body)
	}
	resp, _ = s.ask("GET", "/b/"+id+"/c/0?p=0", "", "Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "navigate")
	if got := resp.Header.Get("Location"); got != web.Origin+"/b/"+id+"/c/0" {
		t.Errorf("another site chose the place: %d %q", resp.StatusCode, got)
	}
	if resp, _ := s.ask("PUT", "/b/"+id+"/place", `{"chapter":0,"tab":"y","order":1}`); resp.StatusCode != 409 {
		t.Errorf("an old tab got %d", resp.StatusCode)
	}
	if resp, _ := s.ask("PUT", "/b/"+id+"/place", `{"chapter":9}`); resp.StatusCode != 400 {
		t.Errorf("no such chapter got %d", resp.StatusCode)
	}
	if _, body := s.ask("GET", "/", ""); !strings.Contains(body, `class="book last"`) || !strings.Contains(body, "60 %") {
		t.Errorf("shelf: %s", body)
	}
}

func TestTheEndNamesTheNextVolume(t *testing.T) {
	s := start(t)
	one := s.add("a.epub", epubtest.Book{Title: "物語 1", Chapters: []string{"<p>一</p>"}})
	two := s.add("b.epub", epubtest.Book{Title: "物語 2", Chapters: []string{"<p>二</p>"}})
	if _, body := s.ask("GET", "/b/"+one+"/c/0", ""); !strings.Contains(body, `href="/b/`+two+`"`) {
		t.Error("the first volume does not lead to the second")
	}
	if _, body := s.ask("GET", "/b/"+two+"/c/0", ""); strings.Contains(body, "Next volume") {
		t.Error("the last volume leads on")
	}
}

func TestPicturesAndMissingBooks(t *testing.T) {
	s := start(t)
	id := s.add("a.epub", epubtest.Book{Title: "&lt;script&gt;", Chapters: []string{`<img src="image/a.png"/>`}})
	for path, want := range map[string]int{
		"/b/" + id + "/image/OPS/image/a.png": 200,
		"/b/" + id + "/image/OPS/book.opf":    404,
		"/b/" + id + "/c/1":                   404,
		"/b/" + strings.Repeat("0", 32):       404,
		"/setup":                              200,
		"/theme.css":                          200,
	} {
		if resp, _ := s.ask("GET", path, ""); resp.StatusCode != want {
			t.Errorf("%s: %d, want %d", path, resp.StatusCode, want)
		}
	}
	if _, body := s.ask("GET", "/", ""); strings.Contains(body, `"<script>"`) {
		t.Error("a title is markup")
	}
}

func TestEveryPageHasTheMark(t *testing.T) {
	s := start(t)
	for _, path := range []string{"/", "/setup", "/b/none"} {
		if _, body := s.ask("GET", path, ""); !strings.Contains(body, web.Mark+"</title>") {
			t.Errorf("%s: no mark in the title", path)
		}
	}
}

func TestAddingFromThePage(t *testing.T) {
	s := start(t)
	data, err := os.ReadFile(epubtest.Write(t, filepath.Join(t.TempDir(), "a.epub"), epubtest.Book{Title: "甲", Chapters: []string{"<p>一</p>"}}))
	if err != nil {
		t.Fatal(err)
	}
	const kind = "application/epub+zip"
	resp, body := s.ask("POST", "/books?name=%E6%9C%AC.epub", string(data), "Content-Type", kind)
	var got struct{ ID string }
	if err := json.Unmarshal([]byte(body), &got); err != nil || resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	if resp, _ := s.ask("GET", "/b/"+got.ID, ""); resp.StatusCode != 302 {
		t.Errorf("the new book: %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "本.epub")); err != nil {
		t.Error(err)
	}
	if resp, _ := s.ask("POST", "/books?name=x", "no book", "Content-Type", kind); resp.StatusCode != 422 {
		t.Errorf("no book: %d", resp.StatusCode)
	}
	if resp, _ := s.ask("POST", "/books?name=x", string(data), "Content-Type", kind, "Origin", "https://evil.example"); resp.StatusCode != 403 {
		t.Errorf("another site: %d", resp.StatusCode)
	}
}
