package main

import (
	"cmp"
	"image"
	"slices"
)

// small is where furigana ends: a line thinner than this part of the usual one.
const small = 0.7

// layout is how the lines of a picture are read.
type layout struct {
	vertical bool
	lines    []image.Rectangle // in the order of reading
	furigana bool              // some was left out
}

func thick(r image.Rectangle, vertical bool) int {
	if vertical {
		return r.Dx()
	}
	return r.Dy()
}

// arrange tells the direction and the order, and leaves furigana out. The
// direction is the one with more text; other asks for the opposite one.
func arrange(boxes []image.Rectangle, other bool) layout {
	var across, down int
	for _, b := range boxes {
		switch area := b.Dx() * b.Dy(); {
		case b.Dy() > b.Dx()*3/2: // a square is one character, and says nothing
			down += area
		case b.Dx() > b.Dy()*3/2:
			across += area
		}
	}
	l := layout{vertical: (down > across) != other}

	// The usual thickness, by the room the lines take: many short furigana
	// weigh little against one line of text.
	var sum, room float64
	for _, b := range boxes {
		area := float64(b.Dx() * b.Dy())
		sum += area * float64(thick(b, l.vertical))
		room += area
	}
	for _, b := range boxes {
		if float64(thick(b, l.vertical)) > small*sum/room {
			l.lines = append(l.lines, b)
		} else {
			l.furigana = true
		}
	}

	slices.SortFunc(l.lines, func(a, b image.Rectangle) int { return cmp.Compare(a.Min.Y+a.Max.Y, b.Min.Y+b.Max.Y) })
	if !l.vertical {
		l.lines = rows(l.lines)
	}
	return l
}

// rows puts boxes that stand side by side from left to right.
func rows(boxes []image.Rectangle) []image.Rectangle {
	for from := 0; from < len(boxes); {
		to := from + 1
		for to < len(boxes) {
			mid := (boxes[to].Min.Y + boxes[to].Max.Y) / 2
			if mid > boxes[from].Max.Y {
				break
			}
			to++
		}
		slices.SortFunc(boxes[from:to], func(a, b image.Rectangle) int { return cmp.Compare(a.Min.X, b.Min.X) })
		from = to
	}
	return boxes
}

// wider gives a line the room the finder cuts off, where a first or a last
// character would be lost.
func wider(r image.Rectangle, along, across float64, vertical bool, in image.Rectangle) image.Rectangle {
	t := float64(thick(r, vertical))
	x, y := int(t*along), int(t*across)
	if vertical {
		x, y = y, x
	}
	return image.Rect(r.Min.X-x, r.Min.Y-y, r.Max.X+x, r.Max.Y+y).Intersect(in)
}
