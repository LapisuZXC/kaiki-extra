// Package state keeps where each book was left and how the reader looks.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/atomicfile"
)

// ErrStale says another tab has moved the place since this one was opened.
var ErrStale = errors.New("another tab moved the place")

// Look is shared by all books.
type Look struct {
	Mode    string `json:"mode"` // v or h
	Space   int    `json:"space"`
	Size    int    `json:"size"`
	Reading string `json:"reading"` // furigana: show, hover or hide
}

// Valid says the page can be drawn with it.
func (l Look) Valid() bool {
	return (l.Mode == "v" || l.Mode == "h") && l.Space >= 1 && l.Space <= 5 && l.Size >= 14 && l.Size <= 48 &&
		(l.Reading == "show" || l.Reading == "hover" || l.Reading == "hide")
}

// Place is a paragraph of a book and how far into it, from 0 to below 1. Rev grows with every move, Tab and Order say
// which tab made it and when in that tab's own count.
type Place struct {
	Chapter int       `json:"chapter"`
	Para    int       `json:"para"`
	Part    float64   `json:"part,omitempty"`
	Percent int       `json:"percent"`
	Rev     int64     `json:"rev"`
	Tab     string    `json:"tab,omitempty"`
	Order   int64     `json:"order,omitempty"`
	At      time.Time `json:"at"`
}

type data struct {
	Look   Look             `json:"look"`
	Last   string           `json:"last"`
	Places map[string]Place `json:"places"`
}

// State is safe to use from several requests.
type State struct {
	path string
	mu   sync.Mutex
	data data
}

// Open reads the file. A broken one is set aside, never overwritten.
func Open(path string) (*State, error) {
	fresh := data{Look: Look{Mode: "v", Space: 3, Size: 24, Reading: "show"}, Places: map[string]Place{}}
	s := &State{path: path, data: fresh}
	raw, err := os.ReadFile(path) //nolint:gosec // the reader's own file
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &s.data) != nil {
		s.data = fresh
		aside := fmt.Sprintf("%s.broken-%d", path, time.Now().Unix())
		return s, os.Rename(path, aside)
	}
	if !s.data.Look.Valid() {
		s.data.Look = fresh.Look
	}
	if s.data.Places == nil {
		s.data.Places = map[string]Place{}
	}
	return s, nil
}

// Look returns how the page is drawn.
func (s *State) Look() Look {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Look
}

// SetLook saves it.
func (s *State) SetLook(l Look) error {
	return s.change(func(d *data) error { d.Look = l; return nil })
}

// Last returns the book read last, "" before the first.
func (s *State) Last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Last
}

// Place returns where a book was left.
func (s *State) Place(id string) (Place, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data.Places[id]
	return p, ok
}

// Move saves a place. p.Rev is the revision the tab last saw. A tab that saw an
// older one gets ErrStale and the place as it is; its own moves never collide,
// and one that arrives late is dropped.
func (s *State) Move(id string, p Place) (Place, error) {
	var now Place
	err := s.change(func(d *data) error {
		now = d.Places[id]
		own := p.Tab != "" && p.Tab == now.Tab
		if own && p.Order <= now.Order {
			return errUnchanged
		}
		if !own && p.Rev != now.Rev {
			return ErrStale
		}
		p.Rev, p.At = now.Rev+1, time.Now().UTC().Truncate(time.Second)
		now = p
		d.Places[id], d.Last = p, id
		return nil
	})
	if errors.Is(err, errUnchanged) {
		err = nil
	}
	return now, err
}

// Replaced hands the place of a book on to its new edition, unless that has one.
func (s *State) Replaced(was, is string) error {
	err := s.change(func(d *data) error {
		p, ok := d.Places[was]
		if _, has := d.Places[is]; !ok || has {
			return errUnchanged
		}
		d.Places[is] = p
		if d.Last == was {
			d.Last = is
		}
		return nil
	})
	if errors.Is(err, errUnchanged) {
		return nil
	}
	return err
}

var errUnchanged = errors.New("unchanged")

func (s *State) change(f func(*data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := f(&s.data); err != nil {
		return err
	}
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	return atomicfile.Write(s.path, raw)
}
