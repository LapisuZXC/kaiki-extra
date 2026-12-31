// Package theme takes the colours from the active KaikiDE theme and says when
// they change. Without KaikiDE there is a palette of the reader's own.
package theme

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Palette maps the names of KaikiDE's colours to #rrggbb, and "variant" to
// dark or light. The names that start with "read-" are the colours of the text
// and its marked words.
type Palette map[string]string

// yomi is KaikiDE's own theme of that name.
var yomi = Palette{
	"variant": "dark", "bg0": "#0e0d12", "bg1": "#16141d", "bg2": "#1f1d29", "border_in": "#302d3f",
	"fg0": "#e6e3f0", "fg1": "#aba6bf", "muted": "#6e6a82", "accent1": "#c4b5dc", "accent2": "#d4a6ad", "warn": "#dec096",
	"read-text": "#f4f2fa", "read-new": "#f5bfca", "read-learning": "#f5dca6", "read-note": "#c8c2dc", "read-due": "#a596cf",
}

var colour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// CSS writes the palette as a rule. Only checked values get in.
func (p Palette) CSS() string {
	var b strings.Builder
	fmt.Fprintf(&b, ":root { color-scheme: %s;", p["variant"])
	for _, k := range slices.Sorted(maps.Keys(p)) {
		if k != "variant" {
			fmt.Fprintf(&b, " --%s: %s;", k, p[k])
		}
	}
	return b.String() + " }\n"
}

// Source reads the theme and watches it while somebody listens.
type Source struct {
	read   func(context.Context) ([]byte, error)
	socket string
	retry  time.Duration

	mu        sync.Mutex
	last      Palette
	listeners map[chan Palette]bool
	stop      context.CancelFunc
}

// New reads with the kaiki program and watches kaikid at socket.
func New(socket string) *Source {
	return NewSource(socket, func(ctx context.Context) ([]byte, error) {
		return exec.CommandContext(ctx, "kaiki", "theme", "--json", "current").Output()
	}, 5*time.Second)
}

// NewSource is New with the program and the pause between two attempts to
// reach kaikid given by the caller.
func NewSource(socket string, read func(context.Context) ([]byte, error), retry time.Duration) *Source {
	return &Source{read: read, socket: socket, retry: retry, last: yomi, listeners: map[chan Palette]bool{}}
}

// Current reads the theme now. On a failure the last one stays.
func (s *Source) Current(ctx context.Context) Palette {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := s.read(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		if p, ok := parse(out); ok {
			s.last = p
		}
	}
	return s.last
}

func parse(out []byte) (Palette, bool) {
	var t struct {
		Variant string            `json:"variant"`
		Colors  map[string]string `json:"colors"`
		Reading map[string]string `json:"reading"`
	}
	if json.Unmarshal(out, &t) != nil {
		return nil, false
	}
	p := maps.Clone(yomi)
	if t.Variant == "light" {
		p["variant"] = "light"
	}
	for k := range yomi {
		if k == "variant" || strings.HasPrefix(k, "read-") {
			continue
		}
		if !colour.MatchString(t.Colors[k]) {
			return nil, false // half a theme would be unreadable
		}
		p[k] = t.Colors[k]
	}
	p.read(t.Reading)
	return p, true
}

// Watch sends every new palette until the context ends. A slow listener gets
// the newest one only.
func (s *Source) Watch(ctx context.Context) <-chan Palette {
	c := make(chan Palette, 1)
	s.mu.Lock()
	s.listeners[c] = true
	if s.stop == nil {
		var all context.Context
		all, s.stop = context.WithCancel(context.Background())
		go s.follow(all)
	}
	s.mu.Unlock()
	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.listeners, c)
		if len(s.listeners) == 0 && s.stop != nil {
			s.stop()
			s.stop = nil
		}
	})
	return c
}

func (s *Source) follow(ctx context.Context) {
	for ctx.Err() == nil {
		_ = s.subscribe(ctx) // kaikid may be away or restart: the pages keep their colours
		select {
		case <-ctx.Done():
		case <-time.After(s.retry):
		}
	}
}

func (s *Source) subscribe(ctx context.Context) error {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", s.socket)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	defer func() { _ = conn.Close() }()
	if _, err := io.WriteString(conn, `{"jsonrpc":"2.0","id":1,"method":"v1/subscribe","params":{"topics":["theme"]}}`+"\n"); err != nil {
		return err
	}
	lines := bufio.NewScanner(conn)
	lines.Buffer(nil, 4<<20)
	// The answer to the subscription counts as an event: what changed while
	// nobody was connected is read then. An event carries no colours itself.
	for lines.Scan() {
		s.tell(s.Current(ctx))
	}
	return lines.Err()
}

func (s *Source) tell(p Palette) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.listeners {
		select {
		case <-c:
		default:
		}
		c <- p
	}
}
