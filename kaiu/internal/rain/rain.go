// Package rain is the scene: phrases fall in columns, and after a while they
// leave an eye behind, which stays.
package rain

import (
	_ "embed"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/screen"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/theme"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/words"
)

// The launcher's eye of KaikiDE in several sizes: # is its white, a dot its black.
//
//go:embed eyes.txt
var eyesText string

var (
	// The signs of the eye never depend on the language.
	signs = []rune("怪奇目見夜影霊闇雨声眼魂鬼夢幽異視瞳黒深")
	// What falls when there are no phrases.
	kana = []rune("ｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿﾀﾁﾂﾃﾄﾅﾆﾇﾈﾉﾊﾋﾌﾍﾎﾏﾐﾑﾒﾓﾔﾕﾖﾗﾘﾙﾚﾛﾜﾝ")
)

// Seconds that a letter stays lit, and that it takes to go out.
const hold, fade = 1.8, 2.4

// The far layer is dimmer than any phrase of the near one.
const far = .36

// The eye comes column by column: each starts within so many seconds, and goes
// down so many rows a second.
const spread, slowest, fastest = 7.0, 7.0, 12.0

// column is one drop: a head that goes down and the letters it leaves.
type column struct {
	x           int
	head, speed float64 // rows, rows a second
	light       float64
	text        []rune // by row, 0 is a gap
	said        []int  // phrases, by index
}

// Options are the choices of the user.
type Options struct {
	Phrases []words.Phrase // none: random characters
	Eye     bool
	After   float64 // seconds until the eye comes
}

// World is the state of the scene.
type World struct {
	opt        Options
	rng        *rand.Rand
	rows, cols int
	columns    []*column
	said       map[int]bool // whose continuation comes next

	eye        [][]rune
	eyeY, eyeX int     // eyeX counts pairs of columns
	since      float64 // seconds since the eye began to come; negative before that
}

// New makes an empty sky.
func New(opt Options, rows, cols int, rng *rand.Rand) *World {
	w := &World{opt: opt, rng: rng, said: map[int]bool{}, since: -opt.After}
	w.Resize(rows, cols)
	return w
}

// Change takes other options; what falls already goes on. Phrases may come and
// go, but not change: columns know them by their number.
func (w *World) Change(opt Options) {
	w.opt = opt
}

// Resize starts the rain anew in another size. An eye that is there stays.
func (w *World) Resize(rows, cols int) {
	w.rows, w.cols = rows, cols
	w.columns, w.eye = nil, nil
	for text := range strings.SplitSeq(strings.TrimRight(eyesText, "\n"), "\n=\n") {
		var eye [][]rune
		width := 0
		for line := range strings.SplitSeq(text, "\n") {
			eye = append(eye, []rune(line))
			width = max(width, len(eye[len(eye)-1]))
		}
		fits := len(eye) <= rows && width <= cols/2
		if fits && (w.eye == nil || float64(len(eye)) <= .8*float64(rows)) {
			w.eye, w.eyeY, w.eyeX = eye, (rows-len(eye))/2, (cols/2-width)/2
		}
	}
}

// Step moves the scene on by dt seconds.
func (w *World) Step(dt float64) {
	// At most one column comes in a step, so a long one would thin the rain.
	const longest = 1. / 30
	for ; dt > longest; dt -= longest {
		w.step(longest)
	}
	w.step(dt)
}

func (w *World) step(dt float64) {
	w.moveColumns(dt)
	w.since += dt
}

func (w *World) moveColumns(dt float64) {
	keep := w.columns[:0]
	for _, c := range w.columns {
		c.head += c.speed * dt
		if c.head > float64(w.rows)+c.speed*(hold+fade) {
			continue
		}
		keep = append(keep, c)
	}
	w.columns = keep
	// As many as leave come back: an even rain, not a wave after each other.
	life := float64(w.rows)/9.5 + hold + fade
	most := max(float64(w.cols)/5, 1)
	if float64(len(w.columns)) < most && w.rng.Float64() < dt*3*most/life {
		w.addColumn()
	}
}

// free says that nothing falls right beside a column.
func (w *World) free(x int) bool {
	for _, c := range w.columns {
		if c.x-x < 3 && x-c.x < 3 {
			return false
		}
	}
	return true
}

func (w *World) addColumn() {
	x := w.rng.IntN(w.cols)
	if !w.free(x) {
		return
	}
	c := &column{x: x, head: -1, speed: 7 + 5*w.rng.Float64(), text: make([]rune, w.rows)}
	c.light = []float64{.7, .85, 1}[w.rng.IntN(3)]
	if len(w.opt.Phrases) == 0 {
		for y := w.rng.IntN(min(6, w.rows)); y < w.rows; y++ {
			if w.rng.Float64() < .9 {
				c.text[y] = kana[w.rng.IntN(len(kana))]
			}
		}
		w.columns = append(w.columns, c)
		return
	}
	if w.rng.Float64() < .45 {
		c.light = far
	}
	w.write(c)
	if len(c.said) == 0 { // every phrase is on the screen: the far layer may repeat one
		c.light = far
		w.write(c)
	}
	if len(c.said) > 0 {
		w.columns = append(w.columns, c)
	}
}

// write fills a column with phrases from top to bottom. A bright phrase is
// never there twice; a far one only keeps away from its like.
func (w *World) write(c *column) {
	taken := map[int]bool{}
	for _, o := range w.columns {
		near := o.x-c.x < 24 && c.x-o.x < 24
		if c.light == far && !near || c.light != far && o.light == far {
			continue
		}
		for _, id := range o.said {
			taken[id] = true
		}
	}
	at := w.rng.IntN(max(w.rows/3, 1))
	for at < w.rows {
		id, text := w.pick(taken, w.rows-at)
		if id < 0 && len(c.said) == 0 && w.rows < 24 {
			at = 0
			id, text = w.pick(taken, math.MaxInt) // a low window cuts
		}
		if id < 0 {
			return
		}
		for i, r := range text {
			if r != ' ' && at+i < w.rows {
				c.text[at+i] = r
			}
		}
		taken[id] = true
		if c.light != far { // nobody reads the far layer, so it does not count
			w.said[id] = !w.said[id] // the phrase, its continuation, the phrase again
		}
		c.said = append(c.said, id)
		at += len(text) + 5 + w.rng.IntN(9)
	}
}

func (w *World) pick(taken map[int]bool, room int) (int, []rune) {
	for _, id := range w.rng.Perm(len(w.opt.Phrases)) {
		p := w.opt.Phrases[id]
		text := []rune(p.Text)
		if p.Next != "" && w.said[id] {
			text = []rune(p.Next)
		}
		if !taken[id] && len(text) <= room {
			return id, text
		}
	}
	return -1, nil
}

// Draw fills the grid, which has the size of the world.
func (w *World) Draw(g *screen.Grid, t theme.Theme) {
	for i := range g.Cells {
		g.Cells[i] = screen.Cell{Rune: ' ', Fg: t.Back, Bg: t.Back}
	}
	w.drawColumns(g, t)
	if w.opt.Eye {
		w.drawEye(g, t)
	}
}

func (w *World) drawColumns(g *screen.Grid, t theme.Theme) {
	for _, c := range w.columns {
		for y := 0; y < w.rows && float64(y) <= c.head; y++ {
			if c.text[y] == 0 {
				continue
			}
			age := (c.head - float64(y)) / c.speed
			lit := 1 - max(age-hold, 0)/fade
			if lit <= 0 {
				continue
			}
			colour, light := t.Rain, c.light*lit
			if age < .13 {
				colour, light = t.Head, max(c.light, .7)
			}
			*g.At(y, c.x) = screen.Cell{Rune: c.text[y], Fg: mix(t.Back, colour, light), Bg: t.Back}
		}
	}
}

// drawEye draws as much of the eye as has come. What has come never changes.
func (w *World) drawEye(g *screen.Grid, t theme.Theme) {
	back := mix(t.Back, t.Eye, .2)
	for ey, line := range w.eye {
		for ex, mark := range line {
			speed := slowest + (fastest-slowest)*noise(3, ex)
			if mark == ' ' || w.since < spread*noise(7, ex)+float64(w.eyeY+ey)/speed {
				continue
			}
			y, x := w.eyeY+ey, 2*(w.eyeX+ex)
			if mark != '#' {
				blank := screen.Cell{Rune: ' ', Fg: t.Back, Bg: t.Back}
				*g.At(y, x), *g.At(y, x+1) = blank, blank
				continue
			}
			r := signs[int(noise(ey, ex)*float64(len(signs)))]
			*g.At(y, x) = screen.Cell{Rune: r, Fg: t.Eye, Bg: back, Bold: true}
			*g.At(y, x+1) = screen.Cell{Bg: back}
		}
	}
}

// mix goes from a to b in steps, so that a slow fade changes few cells a frame.
func mix(a, b screen.RGB, t float64) (c screen.RGB) {
	t = math.Round(min(max(t, 0), 1)*24) / 24
	for i := range a {
		c[i] = uint8(float64(a[i]) + (float64(b[i])-float64(a[i]))*t)
	}
	return c
}

// noise is the same number from 0 to 1 for the same place, always.
func noise(y, x int) float64 {
	h := uint32(y*73856093) ^ uint32(x*19349663) //nolint:gosec // only has to scatter
	h ^= h >> 13
	h *= 0x5bd1e995
	h ^= h >> 15
	return float64(h%10000) / 10000
}
