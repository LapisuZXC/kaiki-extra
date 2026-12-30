package library

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	// 【電子特典付き】 and the like say nothing about the volume.
	notes = regexp.MustCompile(`\s*(?:【[^】]*】|\[[^\]]*\]|（[^）0-9]*）|\([^)0-9]*\))\s*$`)
	// "Title 2", "Title（2）", "Title 第2巻", "Title 2巻".
	numbered = regexp.MustCompile(`^(.*?)[\s:~-]*(?:第|[(（]|[Vv]ol\.?\s*)?\s*(\d{1,3})\s*巻?\s*[)）]?$`)
	digits   = strings.NewReplacer("０", "0", "１", "1", "２", "2", "３", "3", "４", "4",
		"５", "5", "６", "6", "７", "7", "８", "8", "９", "9", "　", " ")
)

// split takes the volume off a title; volume is 0 when there is none.
func split(title string) (name string, volume int) {
	title = strings.TrimSpace(digits.Replace(title))
	for {
		short := notes.ReplaceAllString(title, "")
		if short == title || short == "" {
			break
		}
		title = short
	}
	m := numbered.FindStringSubmatch(title)
	if m == nil || m[1] == "" { // "86" is a title, not a volume
		return title, 0
	}
	volume, _ = strconv.Atoi(m[2])
	return strings.TrimSpace(m[1]), volume
}

// place finds the series of a book: what the book says, else its folder below
// the library, else its title.
func (b *Book) place(root string, series, volume string) {
	name, n := split(b.Title)
	if n == 0 {
		_, n = split(strings.TrimSuffix(filepath.Base(b.Path), filepath.Ext(b.Path)))
	}
	if v, err := strconv.ParseFloat(volume, 64); err == nil && v == float64(int(v)) {
		n = int(v)
	}
	b.Volume = n
	folder, _ := filepath.Rel(root, filepath.Dir(b.Path))
	switch {
	case series != "":
		b.Series = series
	case folder != "." && folder != "":
		b.Series = filepath.Base(folder)
	default:
		b.Series = name
	}
}

// Next returns the volume after b, only when there is no doubt which one it is.
func Next(books []Book, b Book) (Book, bool) {
	var same []Book
	for _, o := range books {
		if o.Err == "" && o.Series == b.Series && b.Series != "" {
			same = append(same, o)
		}
	}
	// A first volume often carries no number.
	first := 0
	for _, o := range same {
		if o.Volume == 1 {
			first = -1
		} else if o.Volume == 0 && first >= 0 {
			first++
		}
	}
	volume := func(o Book) int {
		if o.Volume == 0 && first == 1 {
			return 1
		}
		return o.Volume
	}
	at := volume(b)
	if at == 0 {
		return Book{}, false
	}
	var next []Book
	for _, o := range same {
		if volume(o) == at+1 {
			next = append(next, o)
		}
	}
	if len(next) != 1 {
		return Book{}, false
	}
	return next[0], true
}
