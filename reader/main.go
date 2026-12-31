// kaiki-reader reads Japanese light novels in the browser. Called by a person
// it opens a book there; started by systemd it is the server behind the page.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/library"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/lines"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/peer"
	"github.com/LapisuZXC/kaiki-extra/reader/internal/web"
)

func main() {
	if files := activated(); files != nil {
		if err := serve(files); err != nil {
			fmt.Fprintln(os.Stderr, "kaiki-reader:", err)
			os.Exit(1)
		}
		return
	}
	args := os.Args[1:]
	if len(args) == 1 && (args[0] == "--lines" || args[0] == "--add-line") {
		if err := showLines(args[0] == "--add-line"); err != nil {
			complain(err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	} else if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		usage()
	}
	if len(args) > 1 {
		usage()
	}
	if err := show(args); err != nil {
		complain(err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: kaiki-reader [book.epub]\n       kaiki-reader --lines | --add-line\n\nOpens the book, or the last one, in Firefox. --lines opens the page of texts\nread off the screen, --add-line first puts the text on its input there.")
	os.Exit(2)
}

// complain also speaks on the screen when nobody sees the terminal.
func complain(err error) {
	fmt.Fprintln(os.Stderr, "kaiki-reader:", err)
	if info, e := os.Stderr.Stat(); e == nil && info.Mode()&fs.ModeCharDevice != 0 && info.Mode()&fs.ModeDevice != 0 && os.Getenv("TERM") != "" {
		return
	}
	// The text may name a file, and a notification body is markup.
	text := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(err.Error())
	_ = exec.Command("notify-send", "-a", "kaiki", "--", "Reader", text).Run() //nolint:gosec // no shell
}

func show(args []string) error {
	dir, err := booksDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // a folder like any other in the home
		return err
	}
	path := "/continue"
	if len(args) == 1 {
		id, err := library.Open(dir, "").Add(args[0])
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(args[0]), err)
		}
		path = "/b/" + id
	}
	if err := listen(); err != nil {
		return err
	}
	fmt.Println(web.Origin + path)
	// A given book still needs a tab; Firefox opens it in the window just focused.
	if at, ok := find(clients(), false); ok && focus(at) && len(args) == 0 {
		return nil
	}
	return browse(web.Origin + path)
}

var loopback = []netip.AddrPort{
	netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), web.Port),
	netip.AddrPortFrom(netip.MustParseAddr("::1"), web.Port),
}

// listen makes systemd hold the address, and checks that it is ours: another
// user's program there would see the books, and could answer in our name.
func listen() error {
	const unit = "kaiki-reader.socket"
	_ = exec.Command("systemctl", "--user", "--quiet", "reset-failed", unit, "kaiki-reader.service").Run()
	out, startErr := exec.Command("systemctl", "--user", "start", unit, "kaiki-reader-ipv6.socket").CombinedOutput()
	for _, at := range loopback {
		if uid, err := peer.Listener(at); err == nil && uid != os.Getuid() {
			return fmt.Errorf("port %d belongs to another user", web.Port)
		}
	}
	if _, err := peer.Listener(loopback[0]); err != nil {
		return fmt.Errorf("nothing listens on port %d: %s", web.Port, strings.TrimSpace(string(out)))
	}
	if startErr != nil && exec.Command("systemctl", "--user", "--quiet", "is-active", unit).Run() != nil {
		return fmt.Errorf("port %d is taken by another program", web.Port)
	}
	return nil
}

// hyprctl returns nothing where Hyprland does not run.
func hyprctl(args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "hyprctl", args...).Output() //nolint:gosec // our own words and a checked address
	if err != nil {
		return nil
	}
	return out
}

func clients() []byte { return hyprctl("clients", "-j") }

// focus goes to the window, on whatever workspace it is.
func focus(w client) bool {
	out := hyprctl("dispatch", fmt.Sprintf("hl.dsp.focus({ window = 'address:%s' })", w.Address))
	return strings.TrimSpace(string(out)) == "ok"
}

var address = regexp.MustCompile(`^0x[0-9a-f]+$`)

type client struct {
	Address    string `json:"address"`
	Title      string `json:"title"`
	Used       int    `json:"focusHistoryID"` // 0 is the focused one
	Fullscreen int    `json:"fullscreen"`
	Hidden     bool   `json:"hidden"` // behind another one of its group
	Workspace  struct {
		ID int `json:"id"`
	} `json:"workspace"`
}

// find picks the window used last that shows a book, or the lines. A page in a
// tab behind another one is not found: the window has the title of the tab in
// front.
func find(clients []byte, lines bool) (found client, ok bool) {
	var all []client
	if json.Unmarshal(clients, &all) != nil {
		return client{}, false
	}
	for _, w := range all {
		// The browser may add its own name after ours.
		title := w.Title + " "
		if !strings.Contains(title, web.Mark+" ") || strings.HasPrefix(title, web.LinesTitle+" ") != lines || !address.MatchString(w.Address) {
			continue
		}
		if !ok || w.Used < found.Used {
			found, ok = w, true
		}
	}
	return found, ok
}

// inSight says a person sees the window now: its workspace is on a screen, and
// no full-screen window covers it.
func inSight(w client, clients, monitors []byte) bool {
	var all []client
	var screens []struct {
		Active struct {
			ID int `json:"id"`
		} `json:"activeWorkspace"`
		Special struct {
			ID int `json:"id"`
		} `json:"specialWorkspace"` // 0 when none is open
	}
	if json.Unmarshal(clients, &all) != nil || json.Unmarshal(monitors, &screens) != nil || w.Hidden {
		return false
	}
	for _, other := range all {
		if other.Workspace.ID == w.Workspace.ID && other.Fullscreen > 0 && w.Fullscreen == 0 {
			return false
		}
	}
	for _, s := range screens {
		if s.Active.ID == w.Workspace.ID || s.Special.ID != 0 && s.Special.ID == w.Workspace.ID {
			return true
		}
	}
	return false
}

// showLines brings the page of lines to the eyes. With a new line, a page that
// can be seen beside a game leaves the keyboard with the game.
func showLines(add bool) error {
	var text []byte
	if add {
		var err error
		if text, err = io.ReadAll(io.LimitReader(os.Stdin, lines.MaxBytes+1)); err != nil {
			return err
		}
	}
	if err := listen(); err != nil {
		return err
	}
	if add {
		if err := post(web.Origin+"/lines", string(text)); err != nil {
			return err
		}
	}
	all := clients()
	if at, ok := find(all, true); ok && (add && inSight(at, all, hyprctl("monitors", "-j")) || focus(at)) {
		return nil
	}
	// A window of its own: it stands beside a game, not behind a tab.
	return browse("--new-window", web.Origin+"/lines")
}

func post(url, text string) error {
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", web.Origin)
	// No proxy: the text stays on this machine.
	resp, err := (&http.Client{Transport: &http.Transport{}}).Do(r)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent {
		why, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return errors.New(strings.TrimSpace(string(why)))
	}
	return nil
}

// browse does not wait: a first Firefox runs until it is closed.
func browse(args ...string) error {
	name := "firefox"
	if _, err := exec.LookPath(name); err != nil {
		name, args = "xdg-open", args[len(args)-1:] // it takes the address alone
	}
	c := exec.Command(name, args...) //nolint:gosec // one of two names, our own address
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return fmt.Errorf("no browser: %w", err)
	}
	return c.Process.Release()
}

// booksDir is ~/Books unless the user's config names another folder.
func booksDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	c := struct {
		Books string `json:"books"`
	}{Books: "~/Books"}
	path := filepath.Join(config, "kaiki-reader", "config.json")
	data, err := os.ReadFile(path) //nolint:gosec // the user's config
	if err == nil {
		err = json.Unmarshal(data, &c)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	if rest, ok := strings.CutPrefix(c.Books, "~/"); ok {
		c.Books = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(c.Books) {
		return "", fmt.Errorf("%s: books must be a full path or start with ~/", path)
	}
	return c.Books, nil
}
