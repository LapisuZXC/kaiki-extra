package main

import (
	"image"
	"slices"
	"testing"
)

func TestArrange(t *testing.T) {
	line1, line2 := image.Rect(10, 40, 600, 70), image.Rect(10, 100, 400, 130)
	above1, above2 := image.Rect(30, 25, 60, 38), image.Rect(100, 85, 160, 98)
	turn := func(r image.Rectangle) image.Rectangle { return image.Rect(r.Min.Y, r.Min.X, r.Max.Y, r.Max.X) }
	for name, c := range map[string]struct {
		boxes    []image.Rectangle
		other    bool
		vertical bool
		want     []image.Rectangle
	}{
		"furigana goes":        {[]image.Rectangle{above1, line2, above2, line1}, false, false, []image.Rectangle{line1, line2}},
		"side by side":         {[]image.Rectangle{image.Rect(300, 38, 500, 66), image.Rect(10, 40, 250, 70)}, false, false, []image.Rectangle{image.Rect(10, 40, 250, 70), image.Rect(300, 38, 500, 66)}},
		"columns":              {[]image.Rectangle{turn(line1), turn(above1)}, false, true, []image.Rectangle{turn(line1)}},
		"the other direction":  {[]image.Rectangle{line1}, true, true, []image.Rectangle{line1}},
		"one square character": {[]image.Rectangle{image.Rect(0, 0, 30, 34)}, false, false, []image.Rectangle{image.Rect(0, 0, 30, 34)}},
		"nothing":              {nil, false, false, nil},
	} {
		l := arrange(c.boxes, c.other)
		if l.vertical != c.vertical || !slices.Equal(l.lines, c.want) || l.furigana != (len(c.want) < len(c.boxes)) {
			t.Errorf("%s: %+v", name, l)
		}
	}
}

func TestJoinKeepsTheSurest(t *testing.T) {
	got := join([]char{{'日', 30, 60, .9}, {'目', 32, 58, .4}, {'今', 0, 31, .8}, {'は', 59, 90, .7}})
	if got != "今日は" {
		t.Errorf("got %s", got)
	}
}

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"今 日 は\n雨 ":        "今日は雨",
		"Hello big\nworld": "Hello big world",
		"これは Go 言語":        "これはGo言語",
		" \n":              "",
	} {
		if got := tidy(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// A part of the picture goes to the top left; the rest stays black.
func TestDraw(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	src.Pix[4*2+0], src.Pix[4*2+1], src.Pix[4*2+2] = 51, 102, 204 // the pixel at 2, 0
	to := make([]float32, 3*3*2)
	flat(src).draw(to, 3, 2, image.Rect(2, 0, 4, 2), 2, 2)
	if to[0] != .8 || to[6] != .4 || to[12] != .2 || to[1] != 1 || to[2] != 0 {
		t.Errorf("got %v", to)
	}
}
