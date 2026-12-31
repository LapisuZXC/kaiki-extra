package main

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"slices"

	ort "github.com/yalue/onnxruntime_go"
)

// The two models of MeikiOCR (https://github.com/rtr46/meikiocr) and the size of
// the pictures they take. Both find things: one lines of text, one characters.
const (
	findModel = "meiki.text.detect.v0.1.960x544.onnx"
	readModel = "meiki.text.rec.v0.960x32.onnx"

	findW, findH = 960, 544
	readW, readH = 960, 32

	sureLine = 0.5
	sureChar = 0.1
	sureEdge = 0.5 // outside the found line, where the model also makes marks up
	// Of two characters that share more than this part of the narrower one, the
	// surer stays.
	overlap = 0.3
)

type models struct{ find, read *ort.DynamicAdvancedSession }

func load(library, dir string) (*models, error) {
	ort.SetSharedLibraryPath(library)
	if err := ort.InitializeEnvironment(ort.WithLogLevelError()); err != nil {
		return nil, err
	}
	in, m := []string{"images", "orig_target_sizes"}, &models{}
	var err error
	if m.find, err = ort.NewDynamicAdvancedSession(filepath.Join(dir, findModel), in, []string{"boxes", "scores"}, nil); err != nil {
		return nil, err
	}
	m.read, err = ort.NewDynamicAdvancedSession(filepath.Join(dir, readModel), in, []string{"char_codes", "boxes", "scores"}, nil)
	return m, err
}

func run(s *ort.DynamicAdvancedSession, picture []float32, w, h int, size [2]int64, out ...ort.Value) ([]ort.Value, error) {
	a, err := ort.NewTensor(ort.NewShape(1, 3, int64(h), int64(w)), picture)
	if err != nil {
		return nil, err
	}
	defer func() { _ = a.Destroy() }()
	b, err := ort.NewTensor(ort.NewShape(1, 2), size[:])
	if err != nil {
		return nil, err
	}
	defer func() { _ = b.Destroy() }()
	return out, s.Run([]ort.Value{a, b}, out)
}

func floats(v ort.Value) ([]float32, error) {
	t, ok := v.(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("the model answered with %T", v)
	}
	return t.GetData(), nil
}

// lines finds the boxes with text, furigana among them.
func (m *models) lines(p *pixels) ([]image.Rectangle, error) {
	scale := min(findW/float64(p.w), findH/float64(p.h))
	in := make([]float32, 3*findW*findH)
	p.draw(in, findW, findH, p.bounds(), max(1, int(float64(p.w)*scale)), max(1, int(float64(p.h)*scale)))
	out, err := run(m.find, in, findW, findH, [2]int64{int64(findW / scale), int64(findH / scale)}, nil, nil)
	if err != nil {
		return nil, err
	}
	boxes, err := floats(out[0])
	if err != nil {
		return nil, err
	}
	scores, err := floats(out[1])
	if err != nil {
		return nil, err
	}
	var found []image.Rectangle
	for i, score := range scores {
		b := boxes[4*i:]
		r := image.Rect(int(b[0]), int(b[1]), int(b[2]), int(b[3])).Intersect(p.bounds())
		if score > sureLine && !r.Empty() {
			found = append(found, r)
		}
	}
	return found, nil
}

type char struct {
	r        rune
	from, to float64 // across the picture
	sure     float32
}

// text reads one horizontal line. A long one is read in pieces: the model takes
// 30 characters at their full height and finds 48 at most.
func (m *models) text(p *pixels, box image.Rectangle) (string, error) {
	const most, shared = 28, 3 // in heights of the line
	line := wider(box, .3, .08, false, p.bounds())
	h := line.Dy()
	var all []char
	for x := line.Min.X; ; x += (most - shared) * h {
		piece := image.Rect(x, line.Min.Y, min(x+most*h, line.Max.X), line.Max.Y)
		last := piece.Max.X == line.Max.X
		found, err := m.chars(p, piece)
		if err != nil {
			return "", err
		}
		// A character cut by an end is whole in the other piece.
		half := float64(shared*h) / 2
		for _, c := range found {
			mid := (c.from + c.to) / 2
			if c.sure < sureEdge && (mid < float64(box.Min.X) || mid > float64(box.Max.X)) {
				continue
			}
			if (x == line.Min.X || mid >= float64(piece.Min.X)+half) && (last || mid < float64(piece.Max.X)-half) {
				all = append(all, c)
			}
		}
		if last {
			return join(all), nil
		}
	}
}

func (m *models) chars(p *pixels, piece image.Rectangle) ([]char, error) {
	w := min(readW, max(1, int(math.Round(float64(piece.Dx())*readH/float64(piece.Dy())))))
	in := make([]float32, 3*readW*readH)
	p.draw(in, readW, readH, piece, w, readH)
	out, err := run(m.read, in, readW, readH, [2]int64{readW, readH}, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	codes, ok := out[0].(*ort.Tensor[int32])
	if !ok {
		return nil, fmt.Errorf("the model answered with %T", out[0])
	}
	boxes, err := floats(out[1])
	if err != nil {
		return nil, err
	}
	scores, err := floats(out[2])
	if err != nil {
		return nil, err
	}
	var found []char
	at := func(x float32) float64 {
		return float64(piece.Min.X) + float64(min(x, float32(w)))/float64(w)*float64(piece.Dx())
	}
	for i, score := range scores {
		if b := boxes[4*i:]; score >= sureChar && b[0] < float32(w) {
			found = append(found, char{codes.GetData()[i], at(b[0]), at(b[2]), score})
		}
	}
	return found, nil
}

// join keeps the surest character of each place, from left to right.
func join(all []char) string {
	slices.SortStableFunc(all, func(a, b char) int { return cmp.Compare(b.sure, a.sure) })
	var kept []char
	for _, c := range all {
		if !slices.ContainsFunc(kept, func(k char) bool {
			both := min(c.to, k.to) - max(c.from, k.from)
			return both > 0 && both > overlap*min(c.to-c.from, k.to-k.from)
		}) {
			kept = append(kept, c)
		}
	}
	slices.SortStableFunc(kept, func(a, b char) int { return cmp.Compare(a.from, b.from) })
	text := make([]rune, len(kept))
	for i, c := range kept {
		text[i] = c.r
	}
	return string(text)
}
