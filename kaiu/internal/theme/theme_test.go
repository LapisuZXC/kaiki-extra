package theme_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/screen"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/theme"
)

func TestParse(t *testing.T) {
	got, err := theme.Parse([]byte(`{"id":"yomi","variant":"dark","oddities":true,"colors":{"bg0":"#0e0d12","accent1":"#c4b5dc","fg0":"#e6e3f0"}}`))
	if err != nil || got != theme.Yomi {
		t.Errorf("yomi: %+v, %v", got, err)
	}
	got, err = theme.Parse([]byte(`{"variant":"light","colors":{"bg0":"#ffffff","accent1":"#101010","fg0":"#010203"}}`))
	if err != nil || got.Oddities || got.Eye != (screen.RGB{1, 2, 3}) {
		t.Errorf("a light theme without oddities: %+v, %v", got, err)
	}
	for _, bad := range []string{``, `{}`, `{"colors":{"bg0":"#0e0d12","accent1":"red","fg0":"#e6e3f0"}}`, `{"colors":{"bg0":"#0e0d1z","accent1":"#c4b5dc","fg0":"#e6e3f0"}}`} {
		if got, err := theme.Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%s) = %+v", bad, got)
		}
	}
}

// socketPath is relative: the address of a socket holds about 100 bytes, and
// the folder of a build may be deeper than that.
func socketPath(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	return "k.sock"
}

func TestCurrentDoesNotWaitForever(t *testing.T) {
	dir := t.TempDir()
	// A child that keeps the output open after its parent was killed.
	if err := os.WriteFile(filepath.Join(dir, "kaiki"), []byte("#!/bin/sh\n/bin/sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	begin := time.Now()
	if _, err := theme.Current(ctx); err == nil {
		t.Error("no error")
	}
	if d := time.Since(begin); d > 5*time.Second {
		t.Errorf("it took %v", d)
	}
}

func TestWatchLeaves(t *testing.T) {
	socket := socketPath(t)
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	theme.Watch(ctx, socket, time.Hour, theme.Current)
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(c)
	if _, err := r.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
		t.Errorf("the connection stays open: %v", err)
	}
}

func TestWatchReadsAgainAfterAFailure(t *testing.T) {
	socket := socketPath(t)
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for { // one answer a connection, and no event after it
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("{\"id\":1}\n"))
		}
	}()
	var n atomic.Int32
	themes := theme.Watch(t.Context(), socket, time.Millisecond, func(context.Context) (theme.Theme, error) {
		if n.Add(1) == 1 {
			return theme.Theme{}, errors.New("slow today")
		}
		return theme.Yomi, nil
	})
	select {
	case <-themes:
	case <-time.After(5 * time.Second):
		t.Error("the change is lost")
	}
}

func TestWatch(t *testing.T) {
	socket := socketPath(t)
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for { // kaikid answers, tells of one change and goes away
			c, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			if strings.Contains(line, `"topics":["theme"]`) {
				_, _ = c.Write([]byte("{\"id\":1}\n{\"method\":\"event\"}\n"))
			}
			_ = c.Close()
		}
	}()
	var n atomic.Int32
	themes := theme.Watch(t.Context(), socket, time.Millisecond, func(context.Context) (theme.Theme, error) {
		return theme.Theme{Back: screen.RGB{uint8(n.Add(1))}}, nil
	})
	for i := uint8(1); i <= 4; i++ { // two connections
		select {
		case got := <-themes:
			if got.Back[0] != i {
				t.Fatalf("theme %d is %v", i, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no theme %d", i)
		}
	}
}
