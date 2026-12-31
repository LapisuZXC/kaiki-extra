// Command kaiki-ocr reads Japanese text in a picture: horizontal lines with the
// models of MeikiOCR, columns with tesseract. It works without a network.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"strings"
	"unicode"
)

func main() {
	other := flag.Bool("other", false, "read in the direction that was not found: columns as lines, lines as columns")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: kaiki-ocr [--other] <picture.png\n\nPrints the Japanese text of the picture, without furigana.")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	text, err := read(os.Stdin, *other)
	if err != nil {
		fmt.Fprintln(os.Stderr, "kaiki-ocr:", err)
		os.Exit(1)
	}
	fmt.Print(text)
}

func env(name, usual string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return usual
}

func read(in io.Reader, other bool) (string, error) {
	src, _, err := image.Decode(in)
	if err != nil {
		return "", err
	}
	// Other places are for tests and for work on the program.
	m, err := load(env("KAIKI_OCR_RUNTIME", "libonnxruntime.so.1"), env("KAIKI_OCR_MODELS", "/usr/share/kaiki-ocr"))
	if err != nil {
		return "", err
	}
	p := flat(src)
	boxes, err := m.lines(p)
	if err != nil {
		return "", err
	}
	l := arrange(boxes, other)
	if l.vertical {
		return columns(p, l)
	}
	var text strings.Builder
	for _, line := range l.lines {
		one, err := m.text(p, line)
		if err != nil {
			return "", err
		}
		text.WriteString(one)
	}
	return tidy(text.String()), nil
}

// columns lets tesseract read, which knows vertical text better. Furigana it
// takes for columns of their own, so it gets the picture without them.
func columns(p *pixels, l layout) (string, error) {
	from := &image.RGBA{Pix: p.pix, Stride: 4 * p.w, Rect: p.bounds()}
	picture := from
	if l.furigana {
		picture = image.NewRGBA(p.bounds())
		draw.Draw(picture, picture.Rect, image.NewUniform(ground(p)), image.Point{}, draw.Src)
		for _, line := range l.lines {
			r := wider(line, .6, .05, true, p.bounds())
			draw.Draw(picture, r, from, r.Min, draw.Src)
		}
	}
	var in, out, said bytes.Buffer
	if err := png.Encode(&in, picture); err != nil {
		return "", err
	}
	c := exec.Command("tesseract", "-", "-", "-l", "jpn_vert", "--psm", "5")
	c.Stdin, c.Stdout, c.Stderr = &in, &out, &said
	if err := c.Run(); err != nil {
		return "", errors.Join(err, errors.New(strings.TrimSpace(said.String())))
	}
	return tidy(out.String()), nil
}

// ground is the colour of most of the picture, by the middle of each channel.
func ground(p *pixels) color.Color {
	var middle [3]uint8
	for c := range middle {
		var count [256]int
		for i := c; i < len(p.pix); i += 4 {
			count[p.pix[i]]++
		}
		for seen, v := 0, 0; v < 256; v++ {
			if seen += count[v]; 2*seen >= p.w*p.h {
				middle[c] = uint8(v) //nolint:gosec // below 256
				break
			}
		}
	}
	return color.RGBA{middle[0], middle[1], middle[2], 255}
}

// tidy drops the spaces and line ends between Japanese characters, which are
// none of the text, and leaves one between Latin words.
func tidy(text string) string {
	words := strings.FieldsFunc(text, unicode.IsSpace)
	var out strings.Builder
	last := '一'
	for _, w := range words {
		all := []rune(w)
		if out.Len() > 0 && last < 0x80 && all[0] < 0x80 {
			out.WriteByte(' ')
		}
		out.WriteString(w)
		last = all[len(all)-1]
	}
	return out.String()
}
