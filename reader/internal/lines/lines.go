// Package lines keeps the Japanese text that came from outside the books: what
// was read off the screen of a game. The newest line comes last.
package lines

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/atomicfile"
)

const (
	// Kept is how many lines stay; the oldest go first.
	Kept = 200
	// MaxBytes is more than a screen full of text.
	MaxBytes = 16 << 10
)

// ErrText says there is nothing to keep, or far too much.
var ErrText = errors.New("the text is empty or too long")

// Line is one text. IDs grow, also after Clear, so a page never takes a new
// line for one it has shown.
type Line struct {
	ID   int64  `json:"id"` // when it came, in milliseconds
	Text string `json:"text"`
}

// Lines is safe to use from several requests.
type Lines struct {
	path string

	mu      sync.Mutex
	all     []Line
	last    int64
	changed chan struct{} // closed with the next change
}

// Open reads the file. A broken one is set aside, never overwritten.
func Open(path string) (*Lines, error) {
	l := &Lines{path: path, changed: make(chan struct{})}
	raw, err := os.ReadFile(path) //nolint:gosec // the reader's own file
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &l.all) != nil {
		l.all = nil
		return l, os.Rename(path, fmt.Sprintf("%s.broken-%d", path, time.Now().Unix()))
	}
	for _, one := range l.all {
		l.last = max(l.last, one.ID)
	}
	return l, nil
}

// Now returns the lines and a channel that is closed once they are old.
func (l *Lines) Now() ([]Line, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.all), l.changed
}

// Add puts a text at the end. The same text twice in a row is one line.
func (l *Lines) Add(text string) error {
	text = strings.TrimSpace(strings.ToValidUTF8(text, ""))
	if text == "" || len(text) > MaxBytes {
		return ErrText
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if n := len(l.all); n > 0 && l.all[n-1].Text == text {
		return nil
	}
	id := max(time.Now().UnixMilli(), l.last+1)
	all := append(slices.Clone(l.all), Line{ID: id, Text: text})
	return l.keep(all[max(0, len(all)-Kept):], id)
}

// Remove drops one line; one that is gone already is no error.
func (l *Lines) Remove(id int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.keep(slices.DeleteFunc(slices.Clone(l.all), func(one Line) bool { return one.ID == id }), l.last)
}

// Clear drops all lines.
func (l *Lines) Clear() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.keep([]Line{}, l.last)
}

// keep makes the lines current once they are on the disk.
func (l *Lines) keep(all []Line, last int64) error {
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if err := atomicfile.Write(l.path, raw); err != nil {
		return err
	}
	l.all, l.last = all, last
	close(l.changed)
	l.changed = make(chan struct{})
	return nil
}
