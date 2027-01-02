// Package theme asks KaikiDE for the colours of the active theme and for its
// taste for oddities, and says when they change.
package theme

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os/exec"
	"strconv"
	"time"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/screen"
)

// Theme is what the rain takes from KaikiDE.
type Theme struct {
	Back, Rain, Head, Eye screen.RGB
	Oddities              bool // the theme lets things be a little wrong
}

// Yomi is KaikiDE's own theme of that name, for a system without KaikiDE.
var Yomi = Theme{
	Back: screen.RGB{14, 13, 18}, Rain: screen.RGB{196, 181, 220}, Head: screen.RGB{230, 227, 240},
	Eye: paper, Oddities: true,
}

// paper is the white of every eye in KaikiDE, whatever the theme.
var paper = screen.RGB{242, 240, 231}

// Parse reads the output of `kaiki theme --json current`.
func Parse(out []byte) (Theme, error) {
	var t struct {
		Variant  string `json:"variant"`
		Oddities bool   `json:"oddities"`
		Colors   struct {
			Back string `json:"bg0"`
			Rain string `json:"accent1"`
			Head string `json:"fg0"`
		} `json:"colors"`
	}
	if err := json.Unmarshal(out, &t); err != nil {
		return Theme{}, err
	}
	back, e1 := rgb(t.Colors.Back)
	rain, e2 := rgb(t.Colors.Rain)
	head, e3 := rgb(t.Colors.Head)
	if err := errors.Join(e1, e2, e3); err != nil {
		return Theme{}, err // half a theme would be unreadable
	}
	eye := paper
	if t.Variant == "light" {
		eye = head // paper does not show on paper
	}
	return Theme{Back: back, Rain: rain, Head: head, Eye: eye, Oddities: t.Oddities}, nil
}

func rgb(s string) (c screen.RGB, err error) {
	if len(s) != 7 || s[0] != '#' {
		return c, errors.New("not a colour: " + strconv.Quote(s))
	}
	n, err := strconv.ParseUint(s[1:], 16, 24)
	return screen.RGB{uint8(n >> 16), uint8(n >> 8), uint8(n)}, err //nolint:gosec // cut to bytes on purpose
}

// Current asks the kaiki program.
func Current(ctx context.Context) (Theme, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kaiki", "theme", "--json", "current")
	cmd.WaitDelay = 200 * time.Millisecond // a child of it may hold the pipe open
	out, err := cmd.Output()
	if err != nil {
		return Theme{}, err
	}
	return Parse(out)
}

// Watch sends the theme whenever kaikid at socket says that it changed, until
// the context ends. current reads the theme, retry is the pause between two
// attempts to reach kaikid.
func Watch(ctx context.Context, socket string, retry time.Duration, current func(context.Context) (Theme, error)) <-chan Theme {
	c := make(chan Theme)
	go func() {
		for ctx.Err() == nil {
			_ = subscribe(ctx, socket, current, c) // kaikid may be away or restart: the colours stay
			select {
			case <-ctx.Done():
			case <-time.After(retry):
			}
		}
	}()
	return c
}

func subscribe(ctx context.Context, socket string, current func(context.Context) (Theme, error), c chan<- Theme) error {
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	defer func() { _ = conn.Close() }()
	if _, err := io.WriteString(conn, `{"jsonrpc":"2.0","id":1,"method":"v1/subscribe","params":{"topics":["theme"]}}`+"\n"); err != nil {
		return err
	}
	lines := bufio.NewScanner(conn)
	lines.Buffer(nil, 4<<20)
	// The answer to the subscription counts as an event: what changed while
	// nobody was connected is read then. An event carries no colours itself.
	for lines.Scan() {
		t, err := current(ctx)
		if err != nil {
			return err // the next connection reads again
		}
		select {
		case c <- t:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return lines.Err()
}
