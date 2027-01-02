package rain_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/rain"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/screen"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/theme"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/words"
)

const dt = 1. / 30

func world(opt rain.Options, rows, cols int, seed uint64) *rain.World {
	return rain.New(opt, rows, cols, rand.New(rand.NewPCG(seed, 1)))
}

func run(w *rain.World, seconds float64) {
	for range int(seconds / dt) {
		w.Step(dt)
	}
}

// eyeOf keeps only the signs of the eye: they are bold, the rain is not.
func eyeOf(w *rain.World, rows, cols int) map[[2]int]rune {
	g := screen.NewGrid(rows, cols)
	w.Draw(g, theme.Yomi)
	out := map[[2]int]rune{}
	for y := range rows {
		for x := range cols {
			if c := g.At(y, x); c.Bold {
				out[[2]int{y, x}] = c.Rune
			}
		}
	}
	return out
}

func equal(a, b map[[2]int]rune) bool {
	if len(a) != len(b) {
		return false
	}
	for k, r := range a {
		if b[k] != r {
			return false
		}
	}
	return true
}

// The eye comes once, sign by sign, and stays: it is the same drawing in every
// language, and nothing that has come goes away or changes.
func TestEyeComesAndStays(t *testing.T) {
	var eyes []map[[2]int]rune
	for i, lang := range []string{"ru", "en"} {
		w := world(rain.Options{Phrases: words.In(lang), Eye: true, After: 5}, 54, 192, uint64(i))
		run(w, 4.9)
		if n := len(eyeOf(w, 54, 192)); n > 0 {
			t.Errorf("%s: %d signs before its time", lang, n)
		}
		last, grew := map[[2]int]rune{}, 0
		for range 75 {
			run(w, .2)
			now := eyeOf(w, 54, 192)
			for k, r := range last {
				if now[k] != r {
					t.Fatalf("%s: the sign at %v went away", lang, k)
				}
			}
			if len(now) > len(last) {
				grew++
			}
			last = now
		}
		if grew < 20 {
			t.Errorf("%s: the eye came in %d steps, not little by little", lang, grew)
		}
		run(w, 600)
		if !equal(last, eyeOf(w, 54, 192)) {
			t.Errorf("%s: after ten minutes it is another eye", lang)
		}
		eyes = append(eyes, last)
	}
	if len(eyes[0]) < 500 || !equal(eyes[0], eyes[1]) {
		t.Errorf("%d signs in Russian, %d in English", len(eyes[0]), len(eyes[1]))
	}
}

func TestEyeStaysAfterResizeAndThemes(t *testing.T) {
	opt := rain.Options{Eye: true, After: 1}
	w := world(opt, 54, 192, 1)
	run(w, 20)
	whole := eyeOf(w, 54, 192)
	w.Resize(24, 80)
	if len(eyeOf(w, 24, 80)) < 200 {
		t.Error("a smaller window lost the eye")
	}
	w.Resize(54, 192)
	w.Change(rain.Options{})
	if len(eyeOf(w, 54, 192)) > 0 {
		t.Error("the theme forbids oddities, and the eye stays")
	}
	w.Change(opt)
	if !equal(whole, eyeOf(w, 54, 192)) {
		t.Error("it does not come back with the theme")
	}
}

func TestChangeKeepsPhrasesApart(t *testing.T) {
	all := words.In("ru")
	g := screen.NewGrid(54, 192)
	for seed := range uint64(40) {
		opt := rain.Options{Phrases: all, After: 1e9}
		w := world(opt, 54, 192, seed)
		run(w, 8)
		w.Change(rain.Options{After: 1e9})
		w.Change(opt)
		for range 24 {
			run(w, .25)
			w.Draw(g, theme.Yomi)
			now := map[string]int{}
			for x := range g.Cols {
				for _, p := range all {
					if strings.Contains(bright(g, x), p.Text) {
						if now[p.Text]++; now[p.Text] > 1 {
							t.Fatalf("seed %d: %q is there twice", seed, p.Text)
						}
					}
				}
			}
		}
	}
}

func TestTempoKeepsTheRainDense(t *testing.T) {
	count := func(step float64) (n int) {
		w := world(rain.Options{Phrases: words.In("ru"), After: 1e9}, 54, 192, 10)
		g := screen.NewGrid(54, 192)
		for i := range int(120 / step) {
			w.Step(step)
			if i%int(6/step) == 0 {
				w.Draw(g, theme.Yomi)
				for _, c := range g.Cells {
					if c.Rune != ' ' {
						n++
					}
				}
			}
		}
		return n
	}
	if slow, fast := count(dt), count(10*dt); fast < slow*3/4 {
		t.Errorf("letters at tempo 1: %d, at tempo 10: %d", slow, fast)
	}
}

func TestNoRoomNoEye(t *testing.T) {
	w := world(rain.Options{Phrases: words.In("en"), Eye: true}, 20, 80, 2)
	run(w, 30)
	if len(eyeOf(w, 20, 80)) > 0 {
		t.Error("there is an eye")
	}
}

// text reads a column of the screen as written, letters darker than the far
// layer's brightest left out.
func bright(g *screen.Grid, x int) string {
	var b strings.Builder
	for y := range g.Rows {
		c := g.At(y, x)
		if c.Rune == ' ' || c.Fg[0] < 90 {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(c.Rune)
	}
	return b.String()
}

func TestBrightPhrasesDoNotRepeat(t *testing.T) {
	all := words.In("ru")
	g := screen.NewGrid(54, 192)
	found := map[string]bool{}
	var w *rain.World
	for i := range 960 {
		if i%240 == 0 {
			w = world(rain.Options{Phrases: all, After: 1e9}, 54, 192, uint64(i))
		}
		run(w, .25)
		w.Draw(g, theme.Yomi)
		now := map[string]int{}
		for x := range g.Cols {
			col := bright(g, x)
			for _, p := range all {
				if strings.Contains(col, p.Text) {
					now[p.Text]++
					found[p.Text] = true
				}
			}
		}
		for s, n := range now {
			if n > 1 {
				t.Fatalf("%q is there %d times", s, n)
			}
		}
	}
	if len(found) < 50 {
		t.Errorf("in four minutes only %d phrases could be read", len(found))
	}
}

func TestNextIsSaidLater(t *testing.T) {
	for seed := range uint64(30) {
		w := world(rain.Options{Phrases: []words.Phrase{{Text: "abc", Next: "xyz"}}, After: 1e9}, 24, 10, seed)
		g := screen.NewGrid(24, 10)
		var order []string
		for range 600 {
			run(w, .1)
			w.Draw(g, theme.Yomi)
			for x := range g.Cols {
				for _, s := range []string{"abc", "xyz"} {
					if strings.Contains(bright(g, x), s) && !slices.Contains(order, s) {
						order = append(order, s)
					}
				}
			}
		}
		if !slices.Equal(order, []string{"abc", "xyz"}) {
			t.Errorf("seed %d: said in the order %v", seed, order)
		}
	}
}

func TestRainIsEven(t *testing.T) {
	w := world(rain.Options{Phrases: words.In("ru"), After: 1e9}, 54, 192, 6)
	g := screen.NewGrid(54, 192)
	run(w, 15)
	least, most := 1<<30, 0
	for range 120 {
		run(w, .5)
		w.Draw(g, theme.Yomi)
		n := 0
		for _, c := range g.Cells {
			if c.Rune != ' ' {
				n++
			}
		}
		least, most = min(least, n), max(most, n)
	}
	t.Logf("letters on the screen: %d to %d", least, most)
	if least < 200 || most > 4*least {
		t.Errorf("the rain thins out to %d letters and swells to %d", least, most)
	}
}

func TestEverySize(t *testing.T) {
	for _, s := range [][2]int{{1, 1}, {1, 2}, {2, 1}, {3, 200}, {8, 30}, {10, 41}, {22, 80}, {24, 81}, {100, 20}, {54, 193}, {90, 400}} {
		for _, phrases := range [][]words.Phrase{words.In("ru"), nil} {
			w := world(rain.Options{Phrases: phrases, Eye: true, After: 5}, s[0], s[1], 7)
			g, letters := screen.NewGrid(s[0], s[1]), 0
			for range 200 {
				run(w, .2)
				w.Draw(g, theme.Yomi)
				for y := range g.Rows {
					for x := range g.Cols {
						c := *g.At(y, x)
						if c.Rune != ' ' {
							letters++
						}
						wide := c.Rune > 0x3000 && c.Rune < 0xff00
						if wide && (x%2 == 1 || x+1 == g.Cols || g.At(y, x+1).Rune != 0) || c.Rune == 0 && !(x%2 == 1 && g.At(y, x-1).Rune > 0x3000) {
							t.Fatalf("%v: half a wide character at %d,%d", s, y, x)
						}
					}
				}
			}
			if letters == 0 {
				t.Errorf("%v: nothing falls (phrases: %v)", s, phrases != nil)
			}
		}
	}
}
