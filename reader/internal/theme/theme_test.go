package theme_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/theme"
)

func colours(bg0 string) string {
	return fmt.Sprintf(`{"variant":"light","colors":{"bg0":%q,"bg1":"#111111","bg2":"#111111","border_in":"#111111","fg0":"#111111","fg1":"#111111","muted":"#111111","accent1":"#111111","accent2":"#111111","warn":"#111111","info":"#111111"}}`, bg0)
}

func TestCurrent(t *testing.T) {
	cases := map[string]struct {
		out  string
		err  error
		want string
	}{
		"a theme":     {colours("#abcdef"), nil, "--bg0: #abcdef;"},
		"no kaiki":    {"", errors.New("not found"), "--bg0: #0e0d12;"},
		"not a color": {colours("red; } body { display: none"), nil, "--bg0: #0e0d12;"},
		"half":        {`{"colors":{"bg0":"#abcdef"}}`, nil, "--bg0: #0e0d12;"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := theme.NewSource("", func(context.Context) ([]byte, error) { return []byte(c.out), c.err }, time.Hour)
			if css := s.Current(t.Context()).CSS(); !strings.Contains(css, c.want) || strings.Contains(css, "display") {
				t.Errorf("css = %s", css)
			}
		})
	}
}

func TestWatchFollowsKaikid(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "k.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	conns := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			if line, _ := bufio.NewReader(c).ReadString('\n'); strings.Contains(line, `"theme"`) {
				_, _ = fmt.Fprintln(c, `{"jsonrpc":"2.0","id":1,"result":{}}`)
				conns <- c
			}
		}
	}()
	var bg atomic.Value
	bg.Store("#000001")
	s := theme.NewSource(socket, func(context.Context) ([]byte, error) { return []byte(colours(bg.Load().(string))), nil }, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := s.Watch(ctx)
	next := func(want string) {
		t.Helper()
		select {
		case p := <-c:
			if p["bg0"] != want {
				t.Fatalf("bg0 = %s, want %s", p["bg0"], want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("nothing came, want %s", want)
		}
	}
	next("#000001")
	conn := <-conns
	bg.Store("#000002")
	_, _ = fmt.Fprintln(conn, `{"jsonrpc":"2.0","method":"v1/event","params":{"topic":"theme","type":"switched"}}`)
	next("#000002")
	bg.Store("#000003") // changed while kaikid was away
	_ = conn.Close()
	next("#000003")
}
