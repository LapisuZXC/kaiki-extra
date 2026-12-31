package main

import (
	"image"
	"image/draw"
)

// pixels is a picture without its alpha, four bytes a pixel.
type pixels struct {
	pix  []uint8
	w, h int
}

func flat(src image.Image) *pixels {
	b := src.Bounds()
	to := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(to, to.Rect, src, b.Min, draw.Src)
	return &pixels{pix: to.Pix, w: b.Dx(), h: b.Dy()}
}

func (p *pixels) bounds() image.Rectangle { return image.Rect(0, 0, p.w, p.h) }

// draw puts a part of the picture into the top left of a black one, w by h of
// its toW by toH pixels large, as the models know it: planes of blue, green and
// red from 0 to 1, resized the way OpenCV does it.
func (p *pixels) draw(to []float32, toW, toH int, part image.Rectangle, w, h int) {
	type step struct {
		a, b int
		t    float32
	}
	steps := func(n, from, size int) []step {
		all := make([]step, n)
		for i := range all {
			at := max(0, (float32(i)+.5)*float32(size)/float32(n)-.5)
			a := min(int(at), size-1)
			all[i] = step{from + a, from + min(a+1, size-1), at - float32(a)}
		}
		return all
	}
	xs, ys := steps(w, part.Min.X, part.Dx()), steps(h, part.Min.Y, part.Dy())
	for c := range 3 {
		plane := to[c*toW*toH:]
		for y, v := range ys {
			top, low := p.pix[4*p.w*v.a+2-c:], p.pix[4*p.w*v.b+2-c:]
			for x, u := range xs {
				l := float32(top[4*u.a])*(1-u.t) + float32(top[4*u.b])*u.t
				m := float32(low[4*u.a])*(1-u.t) + float32(low[4*u.b])*u.t
				plane[y*toW+x] = (l*(1-v.t) + m*v.t) / 255
			}
		}
	}
}
