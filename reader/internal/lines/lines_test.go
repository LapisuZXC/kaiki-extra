package lines_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/lines"
)

func open(t *testing.T, path string) *lines.Lines {
	t.Helper()
	l, err := lines.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func texts(l *lines.Lines) string {
	all, _ := l.Now()
	var out []string
	for _, one := range all {
		out = append(out, one.Text)
	}
	return strings.Join(out, "|")
}

func add(t *testing.T, l *lines.Lines, text ...string) {
	t.Helper()
	for _, one := range text {
		if err := l.Add(one); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLinesSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lines.json")
	l := open(t, path)
	add(t, l, " 一\n", "二", "二", "三")
	all, _ := l.Now()
	if err := l.Remove(all[1].ID); err != nil {
		t.Fatal(err)
	}
	if got := texts(open(t, path)); got != "一|三" {
		t.Errorf("after a restart: %q", got)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v: what was read is private", info.Mode(), err)
	}
}

func TestIDsNeverComeBack(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "lines.json"))
	add(t, l, "一", "二")
	before, _ := l.Now()
	if err := l.Clear(); err != nil {
		t.Fatal(err)
	}
	add(t, l, "三")
	after, _ := l.Now()
	if len(after) != 1 || after[0].ID <= before[1].ID {
		t.Errorf("%v came after %v", after, before)
	}
}

func TestOldestLinesGo(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "lines.json"))
	for i := range lines.Kept + 2 {
		add(t, l, strconv.Itoa(i))
	}
	if all, _ := l.Now(); len(all) != lines.Kept || all[0].Text != "2" {
		t.Errorf("%d lines from %q", len(all), all[0].Text)
	}
}

func TestBadTextIsRefused(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "lines.json"))
	for _, text := range []string{"", " \n", strings.Repeat("a", lines.MaxBytes+1)} {
		if err := l.Add(text); !errors.Is(err, lines.ErrText) {
			t.Errorf("%d bytes: %v", len(text), err)
		}
	}
}

func TestAChangeIsTold(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "lines.json"))
	_, old := l.Now()
	add(t, l, "一")
	select {
	case <-old:
	default:
		t.Error("nobody was told")
	}
}

func TestABrokenFileIsSetAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lines.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	add(t, open(t, path), "一")
	if old, _ := filepath.Glob(path + ".broken-*"); len(old) != 1 {
		t.Errorf("set aside: %v", old)
	}
}
