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

func TestHeldEyeIsOneDrawing(t *testing.T) {
	var eyes []map[[2]int]rune
	for i, lang := range []string{"ru", "en"} {
		w := world(rain.Options{Phrases: words.In(lang), Eye: true, Every: 1e9}, 54, 192, uint64(i))
		run(w, 5)
		w.ShowEye(true)
		run(w, 10) // 6.5 of a glimpse and 2.6 of developing
		eyes = append(eyes, eyeOf(w, 54, 192))
		run(w, 2)
		eyes = append(eyes, eyeOf(w, 54, 192))
	}
	if len(eyes[0]) < 500 {
		t.Fatalf("only %d signs: the eye is not there", len(eyes[0]))
	}
	for i, e := range eyes[1:] {
		if !equal(eyes[0], e) {
			t.Errorf("eye %d differs: it must not change with time or language", i+1)
		}
	}
}

func TestEyeComesAndGoes(t *testing.T) {
	w := world(rain.Options{Phrases: words.In("en"), Eye: true, Every: 20}, 24, 80, 1)
	seen, left := false, false
	for range 120 {
		run(w, 1)
		n := len(eyeOf(w, 24, 80))
		seen = seen || n > 0
		left = left || seen && n == 0
	}
	if !seen || !left {
		t.Errorf("in two minutes the eye came: %v, went: %v", seen, left)
	}
}

// An eye left to itself: some open whole, and a whole one falls apart.
func TestWholeEyeFalls(t *testing.T) {
	w := world(rain.Options{Eye: true, Every: 1e9}, 54, 192, 8)
	w.ShowEye(true)
	run(w, 11)
	whole := eyeOf(w, 54, 192)
	w = world(rain.Options{Eye: true, Every: 5}, 54, 192, 9)
	came, fell := 0, false
	before := false
	for range 600 {
		run(w, .5)
		now := eyeOf(w, 54, 192)
		held := equal(now, whole)
		if held && !before {
			came++
		}
		before = held
		outside := 0
		for k := range now {
			if _, ok := whole[k]; !ok {
				outside++
			}
		}
		fell = fell || outside > 50
	}
	if came < 2 || !fell {
		t.Errorf("in five minutes the eye was whole %d times, fell apart: %v", came, fell)
	}
}

func TestChangeKeepsPhrasesApart(t *testing.T) {
	all := words.In("ru")
	g := screen.NewGrid(54, 192)
	for seed := range uint64(40) {
		opt := rain.Options{Phrases: all, Every: 1e9}
		w := world(opt, 54, 192, seed)
		run(w, 8)
		w.Change(rain.Options{Every: 1e9})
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
		w := world(rain.Options{Phrases: words.In("ru"), Every: 1e9}, 54, 192, 10)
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

func TestNoEye(t *testing.T) {
	for name, c := range map[string]struct {
		eye        bool
		rows, cols int
	}{"switched off": {false, 54, 192}, "no room": {true, 20, 80}} {
		w := world(rain.Options{Phrases: words.In("en"), Eye: c.eye, Every: 2}, c.rows, c.cols, 2)
		w.ShowEye(true)
		for range 60 {
			run(w, .5)
			if len(eyeOf(w, c.rows, c.cols)) > 0 {
				t.Fatalf("%s: there is an eye", name)
			}
		}
	}
	w := world(rain.Options{Eye: true, Every: 1e9}, 54, 192, 3)
	w.ShowEye(true)
	run(w, 10)
	w.Change(rain.Options{Every: 1e9})
	if len(eyeOf(w, 54, 192)) > 0 {
		t.Error("the theme forbids oddities, and the eye stays")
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
			w = world(rain.Options{Phrases: all, Every: 1e9}, 54, 192, uint64(i))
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
		w := world(rain.Options{Phrases: []words.Phrase{{Text: "abc", Next: "xyz"}}, Every: 1e9}, 24, 10, seed)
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
	w := world(rain.Options{Phrases: words.In("ru"), Every: 1e9}, 54, 192, 6)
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
			w := world(rain.Options{Phrases: phrases, Eye: true, Every: 1}, s[0], s[1], 7)
			g, letters := screen.NewGrid(s[0], s[1]), 0
			for i := range 200 {
				if i == 20 {
					w.ShowEye(true)
				}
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
