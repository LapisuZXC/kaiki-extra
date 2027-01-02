// Package screen shows a grid of characters in a terminal and sends only what
// changed.
package screen

import (
	"bytes"
	"fmt"
	"io"
)

// RGB is a colour.
type RGB [3]uint8

// Cell is one column of one row. A wide character fills two: the second has Rune 0.
type Cell struct {
	Rune   rune
	Fg, Bg RGB
	Bold   bool
}

// Grid is Rows × Cols cells.
type Grid struct {
	Rows, Cols int
	Cells      []Cell
}

// NewGrid makes a grid of zero cells.
func NewGrid(rows, cols int) *Grid {
	return &Grid{Rows: rows, Cols: cols, Cells: make([]Cell, rows*cols)}
}

// At is the cell of a row and a column.
func (g *Grid) At(y, x int) *Cell { return &g.Cells[y*g.Cols+x] }

// Writer draws grids and remembers the last one.
type Writer struct {
	out  io.Writer
	last *Grid
	buf  bytes.Buffer
}

// NewWriter draws to out.
func NewWriter(out io.Writer) *Writer { return &Writer{out: out} }

// Draw brings the terminal to the state of g. Wide characters must start at an
// even column: cells are compared in pairs, so no half of one is left behind.
func (w *Writer) Draw(g *Grid) error {
	w.buf.Reset()
	w.buf.WriteString("\x1b[?2026h") // the terminal shows the frame at once
	empty := w.buf.Len()
	all := w.last == nil || w.last.Rows != g.Rows || w.last.Cols != g.Cols
	if all {
		w.last = NewGrid(g.Rows, g.Cols)
		w.buf.WriteString("\x1b[0m\x1b[2J")
	}
	var pen Cell
	known := false
	for y := range g.Rows {
		at := -1
		for x := 0; x < g.Cols; x += 2 {
			end := min(x+2, g.Cols)
			if !all && *g.At(y, x) == *w.last.At(y, x) && *g.At(y, end-1) == *w.last.At(y, end-1) {
				continue
			}
			if at != x {
				fmt.Fprintf(&w.buf, "\x1b[%d;%dH", y+1, x+1)
			}
			at = end
			for i := x; i < end; i++ {
				c := *g.At(y, i)
				if c.Rune == 0 {
					continue
				}
				if !known || c.Bold != pen.Bold {
					w.buf.WriteString(map[bool]string{true: "\x1b[1m", false: "\x1b[22m"}[c.Bold])
				}
				if !known || c.Fg != pen.Fg {
					fmt.Fprintf(&w.buf, "\x1b[38;2;%d;%d;%dm", c.Fg[0], c.Fg[1], c.Fg[2])
				}
				if !known || c.Bg != pen.Bg {
					fmt.Fprintf(&w.buf, "\x1b[48;2;%d;%d;%dm", c.Bg[0], c.Bg[1], c.Bg[2])
				}
				pen, known = c, true
				w.buf.WriteRune(c.Rune)
			}
		}
	}
	if w.buf.Len() == empty {
		return nil
	}
	copy(w.last.Cells, g.Cells)
	w.buf.WriteString("\x1b[?2026l")
	_, err := w.out.Write(w.buf.Bytes())
	return err
}
