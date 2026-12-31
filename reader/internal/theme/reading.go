package theme

import (
	"fmt"
	"math"
	"strconv"
)

// read sets the colours of the text: the theme's own where it has them, else
// those of its palette, made strong enough to read for hours. Themes choose
// their accents for frames and buttons, and many are too dim for thin strokes.
func (p Palette) read(own map[string]string) {
	for _, c := range []struct {
		name, from string
		contrast   float64
	}{
		{"text", "fg0", 0},
		{"new", "accent2", 11},
		{"learning", "warn", 13},
		{"note", "fg1", 11},
		{"due", "muted", 6},
	} {
		if v := own[c.name]; colour.MatchString(v) {
			p["read-"+c.name] = v
			continue
		}
		p["read-"+c.name] = strengthen(p[c.from], p["bg0"], c.contrast, p["fg0"])
	}
}

// strengthen moves a colour towards white, or towards black on a light page,
// until it has the contrast. It stays weaker than plain text, so that a page
// without much contrast of its own keeps its look.
func strengthen(c, page string, want float64, text string) string {
	want = min(want, 0.8*contrast(text, page))
	pole := "#ffffff"
	if luminance(page) > 0.18 { // black has more contrast there
		pole = "#000000"
	}
	for i := 0; i <= 20; i++ {
		if m := mix(c, pole, float64(i)/20); contrast(m, page) >= want {
			return m
		}
	}
	return pole
}

func rgb(c string) [3]float64 {
	v, _ := strconv.ParseUint(c[1:], 16, 32) // checked by the pattern before
	return [3]float64{float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255)}
}

func mix(a, b string, t float64) string {
	x, y := rgb(a), rgb(b)
	var m [3]int
	for i := range m {
		m[i] = int(math.Round(x[i] + (y[i]-x[i])*t))
	}
	return fmt.Sprintf("#%02x%02x%02x", m[0], m[1], m[2])
}

// luminance and contrast are those of WCAG 2.
func luminance(c string) float64 {
	v := rgb(c)
	for i := range v {
		if v[i] /= 255; v[i] <= 0.04045 {
			v[i] /= 12.92
		} else {
			v[i] = math.Pow((v[i]+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*v[0] + 0.7152*v[1] + 0.0722*v[2]
}

func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}
