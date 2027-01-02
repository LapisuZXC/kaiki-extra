// Package rain is the scene: phrases fall in columns, and at times an eye
// shows where they pass.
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

// Seconds of each part of the eye's visit.
const (
	glimpseToDevelop = 6.5
	glimpseToEnd     = 11
	develop          = 2.6
	held             = 4.5
	fall             = 3.6
)

type phase int

const (
	noEye phase = iota
	glimpsed
	developing
	holding
	falling
)

// column is one drop: a head that goes down and the letters it leaves.
type column struct {
	x           int
	head, speed float64 // rows, rows a second
	light       float64
	text        []rune // by row, 0 is a gap
	said        []int  // phrases, by index
	inEye       bool   // shows only the eye, not letters
}

// Options are the choices of the user.
type Options struct {
	Phrases []words.Phrase // none: random characters
	Eye     bool
	Every   float64 // seconds between two eyes, about
}

// World is the state of the scene.
type World struct {
	opt        Options
	rng        *rand.Rand
	rows, cols int
	columns    []*column
	said       map[int]bool // whose continuation comes next

	eye        [][]rune
	eyeY, eyeX int // eyeX counts pairs of columns
	phase      phase
	since      float64 // seconds in this phase
	whole      bool    // this eye shows itself whole
	wait       float64 // until the next eye
	dim        float64
}

// New makes an empty sky.
func New(opt Options, rows, cols int, rng *rand.Rand) *World {
	w := &World{opt: opt, rng: rng, said: map[int]bool{}}
	w.Resize(rows, cols)
	w.rest()
	return w
}

// Change takes other options; what falls already goes on. Phrases may come and
// go, but not change: columns know them by their number.
func (w *World) Change(opt Options) {
	w.opt = opt
	if !opt.Eye {
		w.phase = noEye
	}
}

// Resize starts anew in another size.
func (w *World) Resize(rows, cols int) {
	w.rows, w.cols = rows, cols
	w.columns, w.phase, w.eye, w.dim = nil, noEye, nil, 1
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

// ShowEye lets the eye come now, whole or as a glimpse, if it is allowed and
// has room.
func (w *World) ShowEye(whole bool) {
	if w.opt.Eye && w.eye != nil && w.phase == noEye {
		w.phase, w.since, w.whole = glimpsed, 0, whole
	}
}

func (w *World) rest() {
	w.phase, w.since = noEye, 0
	w.wait = w.opt.Every * (.8 + .4*w.rng.Float64())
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
	w.moveEye(dt)
	light := 1.0
	if w.phase != noEye {
		light = .6
	}
	w.dim += (light - w.dim) * min(dt*1.5, 1)
}

func (w *World) moveColumns(dt float64) {
	words, inEye := 0, 0
	keep := w.columns[:0]
	for _, c := range w.columns {
		c.head += c.speed * dt
		if c.head > float64(w.rows)+c.speed*(hold+fade) {
			continue
		}
		keep = append(keep, c)
		if c.inEye {
			inEye++
		} else {
			words++
		}
	}
	w.columns = keep
	// As many as leave come back: an even rain, not a wave after each other.
	life := float64(w.rows)/9.5 + hold + fade
	most := max(float64(w.cols)/5, 1)
	if float64(words) < most && w.rng.Float64() < dt*3*most/life {
		w.addColumn()
	}
	if w.phase == glimpsed && w.since < 6 && inEye < w.cols/9 && w.rng.Float64() < dt*float64(w.cols)/16 {
		w.addInEye()
	}
}

// free says that a column has gap columns of its kind free around it.
func (w *World) free(x, gap int, inEye bool) bool {
	for _, c := range w.columns {
		if c.inEye == inEye && c.x-x < gap && x-c.x < gap {
			return false
		}
	}
	return true
}

func (w *World) newColumn(x int) *column {
	return &column{x: x, head: -1, speed: 7 + 5*w.rng.Float64(), text: make([]rune, w.rows)}
}

func (w *World) addInEye() {
	x := 2 * (w.eyeX + w.rng.IntN(len(w.eye[0])))
	if !w.free(x, 2, true) {
		return
	}
	c := w.newColumn(x)
	c.inEye = true
	for y := range c.text {
		if (y/9+x)%3 != 0 { // broken, as phrases are by their gaps
			c.text[y] = ' '
		}
	}
	w.columns = append(w.columns, c)
}

func (w *World) addColumn() {
	x := w.rng.IntN(w.cols)
	if !w.free(x, 3, false) {
		return
	}
	c := w.newColumn(x)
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

func (w *World) moveEye(dt float64) {
	w.since += dt
	next := func(p phase) { w.phase, w.since = p, 0 }
	switch w.phase {
	case noEye:
		if w.wait -= dt; w.wait <= 0 {
			w.rest()
			w.ShowEye(w.rng.IntN(3) == 0)
		}
	case glimpsed:
		if w.whole && w.since > glimpseToDevelop {
			next(developing)
		} else if w.since > glimpseToEnd {
			w.rest()
		}
	case developing:
		if w.since > develop {
			next(holding)
		}
	case holding:
		if w.since > held {
			next(falling)
		}
	case falling:
		if w.since > fall {
			w.rest()
		}
	}
}

// Draw fills the grid, which has the size of the world.
func (w *World) Draw(g *screen.Grid, t theme.Theme) {
	for i := range g.Cells {
		g.Cells[i] = screen.Cell{Rune: ' ', Fg: t.Back, Bg: t.Back}
	}
	wet := w.drawColumns(g, t)
	if w.phase != noEye {
		w.drawEye(g, t, wet)
	}
}

// drawColumns returns how lit every pair of columns is by what fell there.
func (w *World) drawColumns(g *screen.Grid, t theme.Theme) []float64 {
	half := w.cols/2 + 1
	wet := make([]float64, w.rows*half)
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
			p := &wet[y*half+c.x/2]
			*p = max(*p, lit)
			if c.inEye {
				continue
			}
			colour, light := t.Rain, c.light*lit
			if age < .13 {
				colour, light = t.Head, max(c.light, .7)
			}
			*g.At(y, c.x) = screen.Cell{Rune: c.text[y], Fg: mix(t.Back, colour, light*w.dim), Bg: t.Back}
		}
	}
	return wet
}

func (w *World) drawEye(g *screen.Grid, t theme.Theme, wet []float64) {
	put := func(y, x int, r rune, light, back float64) {
		bg := mix(t.Back, t.Eye, back)
		*g.At(y, x) = screen.Cell{Rune: r, Fg: mix(bg, t.Eye, light), Bg: bg, Bold: true}
		*g.At(y, x+1) = screen.Cell{Bg: bg}
	}
	type sign struct {
		y, x  int
		r     rune
		light float64
	}
	var loose []sign
	height := float64(len(w.eye))
	for ey, line := range w.eye {
		for ex, mark := range line {
			y, x := w.eyeY+ey, 2*(w.eyeX+ex)
			if mark == ' ' {
				continue
			}
			blank := screen.Cell{Rune: ' ', Fg: t.Back, Bg: t.Back}
			*g.At(y, x), *g.At(y, x+1) = blank, blank
			if mark != '#' {
				continue
			}
			r := signs[int(noise(ey, ex)*float64(len(signs)))]
			lit := wet[y*(w.cols/2+1)+x/2]
			down := float64(ey) / height
			switch w.phase {
			case developing: // from the top, each column at its own pace
				if w.since/2.2*1.3-.15 > down+.3*(noise(7, ex)-.5) {
					lit = 1
				}
			case holding:
				lit = 1
			case falling: // from the bottom
				lit = 1
				if s := w.since - (1-down)*1.5 - .35*noise(ex, ey); s > 0 {
					loose = append(loose, sign{y + int(s*3+s*s*18), x, r, .9 - s*.5})
					lit = 0
				}
			}
			if lit > 0 {
				put(y, x, r, lit, .2*lit)
			}
		}
	}
	for _, s := range loose {
		if s.y < w.rows && s.light > 0 && !g.At(s.y, s.x).Bold {
			put(s.y, s.x, s.r, s.light, 0)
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
