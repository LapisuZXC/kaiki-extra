package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The test binary is the program itself when it is told so.
func TestMain(m *testing.M) {
	if os.Getenv("KAIU_TEST_RUN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// terminal is a program in a terminal of its own.
type terminal struct {
	t        *testing.T
	ptm, pts *os.File
	before   *unix.Termios
	cmd      *exec.Cmd
	done     chan error

	mu  sync.Mutex
	out bytes.Buffer
}

func start(t *testing.T, listen bool) *terminal {
	t.Helper()
	ptm, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no terminals here:", err)
	}
	t.Cleanup(func() { _ = ptm.Close() })
	if err := unix.IoctlSetPointerInt(int(ptm.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skip("no terminals here:", err)
	}
	n, err := unix.IoctlGetInt(int(ptm.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	pts, err := os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no terminals here:", err)
	}
	t.Cleanup(func() { _ = pts.Close() })
	c := &terminal{t: t, ptm: ptm, pts: pts, done: make(chan error, 1)}
	c.size(54, 192)
	if c.before, err = unix.IoctlGetTermios(int(pts.Fd()), unix.TCGETS); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c.cmd = exec.Command(exe, "--eye=on", "--after=0")
	c.cmd.Env = []string{"KAIU_TEST_RUN=1", "HOME=" + t.TempDir(), "PATH="} // no KaikiDE
	c.cmd.Stdin, c.cmd.Stdout, c.cmd.Stderr = pts, pts, pts
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.cmd.Process.Kill() })
	go func() { c.done <- c.cmd.Wait() }()
	if listen {
		go func() {
			b := make([]byte, 1<<16)
			for {
				n, err := ptm.Read(b)
				c.mu.Lock()
				c.out.Write(b[:n])
				c.mu.Unlock()
				if err != nil {
					return
				}
			}
		}()
	}
	return c
}

func (c *terminal) size(rows, cols uint16) {
	if err := unix.IoctlSetWinsize(int(c.ptm.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: rows, Col: cols}); err != nil {
		c.t.Fatal(err)
	}
}

func (c *terminal) count(s string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes.Count(c.out.Bytes(), []byte(s))
}

func (c *terminal) wait(what string, ok func() bool) {
	c.t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatal("not seen in 5 seconds: ", what)
}

func (c *terminal) press(keys string) {
	if _, err := io.WriteString(c.ptm, keys); err != nil {
		c.t.Fatal(err)
	}
}

// ends checks that the program ends and the terminal is as it was.
func (c *terminal) ends() error {
	c.t.Helper()
	var err error
	select {
	case err = <-c.done:
	case <-time.After(5 * time.Second):
		c.t.Fatal("it does not end")
	}
	now, terr := unix.IoctlGetTermios(int(c.pts.Fd()), unix.TCGETS)
	if terr != nil || *now != *c.before {
		c.t.Errorf("the terminal is not as it was: %v", terr)
	}
	return err
}

const secondScreen, firstScreen, clearAll = "\x1b[?1049h", "\x1b[?1049l", "\x1b[2J"

func TestEnds(t *testing.T) {
	signal := func(s syscall.Signal) func(*terminal) {
		return func(c *terminal) { _ = c.cmd.Process.Signal(s) }
	}
	press := func(s string) func(*terminal) { return func(c *terminal) { c.press(s) } }
	for name, end := range map[string]func(*terminal){
		"a key": press("q"), "an arrow": press("\x1b[A"), "Ctrl+C": press("\x03"), "Ctrl+S": press("\x13"),
		"SIGINT": signal(syscall.SIGINT), "SIGTERM": signal(syscall.SIGTERM),
		"SIGHUP": signal(syscall.SIGHUP), "SIGQUIT": signal(syscall.SIGQUIT),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := start(t, true)
			c.wait("the first frame", func() bool { return c.count(secondScreen) == 1 && c.count(clearAll) == 1 })
			end(c)
			if err := c.ends(); err != nil {
				t.Error(err)
			}
			c.wait("the first screen", func() bool { return c.count(firstScreen) == 1 })
			if n, _ := unix.IoctlGetInt(int(c.pts.Fd()), unix.TIOCINQ); n != 0 {
				t.Errorf("%d bytes are left for the command line", n)
			}
		})
	}
}

func TestEndsWithAStuckTerminal(t *testing.T) {
	t.Parallel()
	c := start(t, false)
	time.Sleep(1500 * time.Millisecond) // by then nothing more fits into the terminal
	_ = c.cmd.Process.Signal(syscall.SIGTERM)
	_ = c.ends()
}

func TestResizeThereAndBack(t *testing.T) {
	t.Parallel()
	c := start(t, true)
	c.wait("the first frame", func() bool { return c.count(clearAll) == 1 })
	c.size(10, 30)
	c.size(54, 192)
	c.wait("a whole new frame", func() bool { return c.count(clearAll) >= 2 })
	c.press("q")
	if err := c.ends(); err != nil {
		t.Error(err)
	}
}
