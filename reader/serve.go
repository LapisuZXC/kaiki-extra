package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/library"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/lines"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/peer"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/state"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/theme"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/web"
)

// idle is how long the server stays after the last seen page.
const idle = 5 * time.Minute

// activated returns the sockets systemd hands over, nil when a person called.
func activated() []*os.File {
	pid, _ := strconv.Atoi(os.Getenv("LISTEN_PID"))
	n, _ := strconv.Atoi(os.Getenv("LISTEN_FDS"))
	if pid != os.Getpid() || n < 1 {
		return nil
	}
	files := make([]*os.File, n)
	for i := range files {
		files[i] = os.NewFile(uintptr(3+i), "socket") //nolint:gosec // small numbers
	}
	return files
}

func serve(files []*os.File) error {
	dir, err := booksDir()
	if err != nil {
		return err
	}
	keep := os.Getenv("STATE_DIRECTORY")
	if keep == "" {
		return errors.New("STATE_DIRECTORY is not set")
	}
	st, err := state.Open(filepath.Join(keep, "state.json"))
	if err != nil {
		return err
	}
	ln, err := lines.Open(filepath.Join(keep, "lines.json"))
	if err != nil {
		return err
	}
	s := &web.Server{
		Library: library.Open(dir, filepath.Join(keep, "books.json")),
		State:   st,
		Lines:   ln,
		Theme:   theme.New(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "kaiki.sock")),
		Owner:   peer.UID,
		UID:     os.Getuid(),
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ctx, done := context.WithCancel(ctx)
	defer done()
	srv := &http.Server{
		Handler:           whileUsed(s.Handler(), idle, done),
		ConnContext:       s.ConnContext,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       time.Minute,
	}
	failed := make(chan error, len(files))
	for _, f := range files {
		l, err := net.FileListener(f)
		if err != nil {
			return err
		}
		_ = f.Close()
		go func() { failed <- srv.Serve(l) }()
	}
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Open event streams never end by themselves.
	last, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if srv.Shutdown(last) != nil {
		_ = srv.Close()
	}
	return nil
}

// whileUsed calls done once no request has been running for the time given.
// systemd keeps the address and starts the server again for the next one.
func whileUsed(next http.Handler, rest time.Duration, done func()) http.Handler {
	var mu sync.Mutex
	running := 0
	timer := time.AfterFunc(rest, func() {
		mu.Lock()
		defer mu.Unlock()
		if running == 0 {
			done()
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		running++
		timer.Stop()
		mu.Unlock()
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			if running--; running == 0 {
				timer.Reset(rest)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
