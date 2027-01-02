package screen

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// TTY is a terminal taken over for drawing.
type TTY struct {
	in, out *os.File
	before  *unix.Termios
}

// Open switches to the second screen, hides the cursor and passes every key,
// Ctrl+C too, as it is pressed.
func Open(in, out *os.File) (*TTY, error) {
	before, err := unix.IoctlGetTermios(int(in.Fd()), unix.TCGETS)
	if err != nil {
		return nil, fmt.Errorf("the input is not a terminal: %w", err)
	}
	t := &TTY{in: in, out: out, before: before}
	if _, _, err := t.Size(); err != nil {
		return nil, fmt.Errorf("the output is not a terminal: %w", err)
	}
	raw := *before
	raw.Iflag &^= unix.IXON // Ctrl+S would stop the output, and the program with it
	raw.Lflag &^= unix.ECHO | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(int(in.Fd()), unix.TCSETS, &raw); err != nil {
		return nil, err
	}
	if _, err = out.WriteString("\x1b[?1049h\x1b[?25l\x1b[?7l"); err != nil {
		_ = t.Close()
		return nil, err
	}
	return t, nil
}

// Size is the number of rows and columns now.
func (t *TTY) Size() (rows, cols int, err error) {
	s, err := unix.IoctlGetWinsize(int(t.out.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0, err
	}
	if s.Row == 0 || s.Col == 0 {
		return 24, 80, nil // a terminal that does not say
	}
	return int(s.Row), int(s.Col), nil
}

// Close leaves the terminal as it was. It drops what was typed: the rest of an
// arrow key would land on the command line.
func (t *TTY) Close() error {
	_, werr := t.out.WriteString("\x1b[?2026l\x1b[0m\x1b[?7h\x1b[?25h\x1b[?1049l")
	return errors.Join(t.modes(unix.TCIFLUSH), werr)
}

// Abandon is Close for a terminal that takes no more output: what waits for it
// is dropped.
func (t *TTY) Abandon() error { return t.modes(unix.TCIOFLUSH) }

func (t *TTY) modes(drop int) error {
	fd := int(t.in.Fd())
	return errors.Join(unix.IoctlSetInt(fd, unix.TCFLSH, drop), unix.IoctlSetTermios(fd, unix.TCSETS, t.before))
}
