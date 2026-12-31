// kaiki-reader reads Japanese light novels in the browser. Called by a person
// it opens a book there; started by systemd it is the server behind the page.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/library"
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
	fmt.Fprintln(os.Stderr, "usage: kaiki-reader [book.epub]\n\nOpens the book, or the last one, in Firefox.")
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
	if focus() && len(args) == 0 {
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

// focus goes to the window that shows the reader, on whatever workspace it is.
// A reader in a tab behind another one is not found: the window has the title
// of the tab in front.
func focus() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "hyprctl", "clients", "-j").Output()
	if err != nil {
		return false // not Hyprland
	}
	at := window(out)
	if at == "" {
		return false
	}
	call := fmt.Sprintf("hl.dsp.focus({ window = 'address:%s' })", at)
	out, err = exec.CommandContext(ctx, "hyprctl", "dispatch", call).Output() //nolint:gosec // an address checked by window
	return err == nil && strings.TrimSpace(string(out)) == "ok"
}

var address = regexp.MustCompile(`^0x[0-9a-f]+$`)

// window picks the reader's window that was used last.
func window(clients []byte) string {
	var all []struct {
		Address string `json:"address"`
		Title   string `json:"title"`
		Used    int    `json:"focusHistoryID"` // 0 is the focused one
	}
	if json.Unmarshal(clients, &all) != nil {
		return ""
	}
	found, used := "", 0
	for _, w := range all {
		// The browser may add its own name after ours.
		if strings.Contains(w.Title+" ", web.Mark+" ") && address.MatchString(w.Address) && (found == "" || w.Used < used) {
			found, used = w.Address, w.Used
		}
	}
	return found
}

// browse does not wait: a first Firefox runs until it is closed.
func browse(url string) error {
	name := "firefox"
	if _, err := exec.LookPath(name); err != nil {
		name = "xdg-open"
	}
	c := exec.Command(name, url) //nolint:gosec // one of two names, our own address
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
