// Package library is the shelf: the EPUB files of one plain folder. A book is
// known by its content, so it can be renamed and moved inside the folder.
package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/atomicfile"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/epub"
)

// Book is one file of the library.
type Book struct {
	ID, Path, Title, Author, Series string
	Volume                          int
	// Err says why the file cannot be read, "" for a good book.
	Err string
}

// known is what one look into a file told, good until the file changes.
type known struct {
	Size int64
	Time time.Time
	ID   string
	Meta epub.Meta
	Err  string
}

// Library reads a folder of books.
type Library struct {
	dir, cache string

	mu    sync.Mutex
	files map[string]known
}

// Open takes the folder and a file to remember its contents in; with an empty
// cache nothing is written.
func Open(dir, cache string) *Library {
	l := &Library{dir: dir, cache: cache, files: map[string]known{}}
	if data, err := os.ReadFile(cache); err == nil {
		if json.Unmarshal(data, &l.files) != nil || l.files == nil {
			l.files = map[string]known{}
		}
	}
	return l
}

// Dir is the folder.
func (l *Library) Dir() string { return l.dir }

// Books lists the library by series and volume. replaced is told of every file
// whose content became another book, with the old and the new id.
func (l *Library) Books(replaced func(was, is string)) ([]Book, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	root, err := filepath.EvalSymlinks(l.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var books []Book
	found, changed := map[string]known{}, false
	type change struct{ was, is string }
	var changes []change
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil // one closed folder does not hide the others
		}
		if path != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".epub") {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		k, ok := l.files[path]
		if !ok || k.Size != info.Size() || !k.Time.Equal(info.ModTime()) {
			was := k.ID
			k, changed = look(path, info), true
			if was != "" && k.ID != "" && was != k.ID {
				changes = append(changes, change{was, k.ID})
			}
		}
		found[path] = k
		b := Book{ID: k.ID, Path: path, Title: k.Meta.Title, Author: k.Meta.Author, Err: k.Err}
		if b.Title == "" {
			b.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		b.place(root, k.Meta.Series, k.Meta.Volume)
		books = append(books, b)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if changed || len(found) != len(l.files) {
		l.files = found
		l.remember()
	}
	if replaced != nil {
		for _, c := range changes {
			// The old book may only have moved, and another taken its name.
			if !slices.ContainsFunc(books, func(b Book) bool { return b.ID == c.was }) {
				replaced(c.was, c.is)
			}
		}
	}
	slices.SortStableFunc(books, func(a, b Book) int {
		if c := strings.Compare(a.Series, b.Series); c != 0 {
			return c
		}
		if a.Volume != b.Volume {
			return a.Volume - b.Volume
		}
		return strings.Compare(a.Path, b.Path)
	})
	return books, nil
}

func (l *Library) remember() {
	if l.cache == "" {
		return
	}
	if data, err := json.Marshal(l.files); err == nil {
		_ = atomicfile.Write(l.cache, data) // a cache: the next look builds it again
	}
}

func look(path string, info fs.FileInfo) known {
	k := known{Size: info.Size(), Time: info.ModTime()}
	id, err := Hash(path)
	if err != nil {
		k.Err = err.Error()
		return k
	}
	k.ID = id
	if k.Meta, err = epub.ReadMeta(path); err != nil {
		k.Err = err.Error()
	}
	return k
}

// Hash returns the id of a book: 32 hex digits of the SHA-256 of its file.
func Hash(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // the user's own book
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return idOf(h), nil
}

func idOf(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil))[:32] }

// Add copies a file into the library, as Put does. The original is not touched.
func (l *Library) Add(path string) (string, error) {
	info, err := os.Stat(path) // before opening: a pipe would wait for ever
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a file")
	}
	f, err := os.Open(path) //nolint:gosec // the user's own book
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return l.Put(f, filepath.Base(path))
}

// ErrClosed says the folder cannot be written to.
var ErrClosed = errors.New("the books folder cannot be written to")

// BadBook is a file that is no readable book.
type BadBook struct{ Err error }

func (b BadBook) Error() string { return b.Err.Error() }
func (b BadBook) Unwrap() error { return b.Err }

// Put writes a book into the library under a name like the one given, unless the
// same content is there, and returns its id.
func (l *Library) Put(r io.Reader, name string) (string, error) {
	if err := os.MkdirAll(l.dir, 0o755); err != nil { //nolint:gosec // a folder like any other in the home
		return "", fmt.Errorf("%w: %w", ErrClosed, err)
	}
	tmp, err := os.CreateTemp(l.dir, ".adding-*")
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrClosed, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), r)
	if err = errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return "", err
	}
	b, err := epub.Open(tmp.Name()) // the whole book: a bad one is refused here
	if err != nil {
		return "", BadBook{err}
	}
	_ = b.Close()
	id := idOf(h)
	books, err := l.Books(nil)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(books, func(b Book) bool { return b.ID == id }) {
		return id, nil
	}
	return id, settle(tmp.Name(), l.dir, stem(name))
}

// stem makes a visible file name of what a person or a web page calls the book.
func stem(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || unicode.IsControl(r) || r == unicode.ReplacementChar {
			return '_'
		}
		return r
	}, strings.TrimSuffix(name, filepath.Ext(name)))
	name = strings.TrimSpace(strings.TrimLeft(name, ". "))
	for len(name) > 200 { // the system takes 255 bytes
		_, last := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-last]
	}
	if name == "" {
		return "book"
	}
	return name
}

// settle never replaces a file: a taken name gets a number.
func settle(tmp, dir, stem string) error {
	for i := 1; i < 100; i++ {
		name := stem + ".epub"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).epub", stem, i)
		}
		// The empty file holds the name until the copy takes its place.
		hold, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // inside dir
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_ = hold.Close()
		if err := os.Rename(tmp, hold.Name()); err != nil {
			_ = os.Remove(hold.Name())
			return err
		}
		return nil
	}
	return errors.New("too many books of this name")
}
