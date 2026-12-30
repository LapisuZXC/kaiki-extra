package state_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/state"
)

func open(t *testing.T, path string) *state.State {
	t.Helper()
	s, err := state.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAPlaceOutlivesTheReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k", "state.json")
	if _, err := open(t, path).Move("a", state.Place{Chapter: 3, Para: 12, Tab: "x", Order: 1}); err != nil {
		t.Fatal(err)
	}
	s := open(t, path)
	if p, ok := s.Place("a"); !ok || p.Chapter != 3 || p.Para != 12 || s.Last() != "a" {
		t.Errorf("place %+v, last %q", p, s.Last())
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
}

func TestAnOldTabDoesNotMoveThePlace(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "s.json"))
	move := func(tab string, order, rev int64, para int) (state.Place, error) {
		return s.Move("a", state.Place{Tab: tab, Order: order, Rev: rev, Para: para})
	}
	first, err := move("one", 1, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	second, err := move("two", 1, first.Rev, 9)
	if err != nil {
		t.Fatal(err)
	}
	now, err := move("one", 2, first.Rev, 6)
	if !errors.Is(err, state.ErrStale) || now.Para != 9 {
		t.Errorf("the old tab: %+v %v", now, err)
	}
	// It was told the new revision, and its reader goes on there on purpose.
	if now, err = move("one", 3, second.Rev, 6); err != nil || now.Para != 6 {
		t.Errorf("after being told: %+v %v", now, err)
	}
}

func TestMovesOfOneTabKeepTheirOrder(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "s.json"))
	for _, o := range []int64{1, 3, 2} { // the second arrives last
		if _, err := s.Move("a", state.Place{Tab: "one", Order: o, Para: int(o)}); err != nil {
			t.Fatal(err)
		}
	}
	if p, _ := s.Place("a"); p.Para != 3 {
		t.Errorf("para = %d", p.Para)
	}
}

func TestABrokenFileIsSetAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := open(t, path); !s.Look().Valid() {
		t.Error("no look")
	}
	if left, _ := filepath.Glob(path + ".broken-*"); len(left) != 1 {
		t.Errorf("set aside: %v", left)
	}
}

func TestANewEditionKeepsThePlace(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "s.json"))
	if _, err := s.Move("old", state.Place{Para: 4}); err != nil {
		t.Fatal(err)
	}
	if err := s.Replaced("old", "new"); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Place("new"); p.Para != 4 || s.Last() != "new" {
		t.Errorf("place %+v, last %q", p, s.Last())
	}
}
