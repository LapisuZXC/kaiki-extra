package screen_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/screen"
)

func grid(line string) *screen.Grid {
	g := screen.NewGrid(1, 6)
	for i := range g.Cells {
		g.Cells[i].Rune = ' '
	}
	x := 0
	for _, r := range line {
		g.At(0, x).Rune = r
		x++
		if r > 0x3000 {
			g.At(0, x).Rune = 0
			x++
		}
	}
	return g
}

func TestDrawSendsOnlyChanges(t *testing.T) {
	var out bytes.Buffer
	w := screen.NewWriter(&out)
	draw := func(s string) string {
		t.Helper()
		out.Reset()
		if err := w.Draw(grid(s)); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if s := draw("ab目ef"); !strings.Contains(s, "ab目ef") || !strings.Contains(s, "\x1b[2J") {
		t.Errorf("first frame: %q", s)
	}
	if s := draw("ab目ef"); s != "" {
		t.Errorf("nothing changed, but %q was sent", s)
	}
	if s := draw("ab目eX"); !strings.Contains(s, "\x1b[1;5H") || strings.Contains(s, "目") {
		t.Errorf("one changed cell: %q", s)
	}
	if s := draw("ab xeX"); !strings.Contains(s, "\x1b[1;3H") || !strings.Contains(s, " x") {
		t.Errorf("both halves of a wide character must be written again: %q", s)
	}
}

func TestDrawAfterResize(t *testing.T) {
	var out bytes.Buffer
	w := screen.NewWriter(&out)
	_ = w.Draw(grid("abcdef"))
	out.Reset()
	g := screen.NewGrid(1, 3)
	for i := range g.Cells {
		g.Cells[i].Rune = 'z'
	}
	if _ = w.Draw(g); !strings.Contains(out.String(), "\x1b[2J") || !strings.Contains(out.String(), "zzz") {
		t.Errorf("after a resize all is drawn: %q", out.String())
	}
}
