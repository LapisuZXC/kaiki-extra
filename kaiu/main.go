// Command kaiu (怪雨, strange rain) lets phrases fall in a terminal, in the
// colours of KaikiDE. At times an eye shows in the rain.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/rain"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/screen"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/theme"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/words"
)

const usage = `Usage: kaiu [options]

Strange rain in the terminal. Any key ends it.

  --eye on|off|theme      an eye in the rain
  --phrases on|off|theme  phrases instead of random characters
  --lang LANG             language of the phrases: %s (default: the locale)
  --every SECONDS         time between two eyes, about (default 150)
  --speed N               tempo (default 1)

"theme" is the default: on when the active theme of KaikiDE allows oddities.
The same names in ~/.config/kaiu/config.json set other defaults:
  {"eye": "on", "lang": "en", "every": 60}
`

var errUsage = errors.New("usage")

// config is the file and the flags.
type config struct {
	Eye     string  `json:"eye"`
	Phrases string  `json:"phrases"`
	Lang    string  `json:"lang"`
	Every   float64 `json:"every"`
	Speed   float64 `json:"speed"`
}

func (c config) check() error {
	for name, v := range map[string]string{"eye": c.Eye, "phrases": c.Phrases} {
		if v != "on" && v != "off" && v != "theme" {
			return fmt.Errorf("%s is %q, not on, off or theme", name, v)
		}
	}
	if c.Lang != "" && !slices.Contains(words.Langs(), c.Lang) {
		return fmt.Errorf("no phrases in %q, only in: %s", c.Lang, strings.Join(words.Langs(), ", "))
	}
	if !(c.Every >= 1) || !(c.Speed >= .1 && c.Speed <= 10) {
		return errors.New("every is at least 1, speed from 0.1 to 10")
	}
	return nil
}

// load reads the file over the defaults and the flags over the file.
func load(file string, args []string) (config, error) {
	c := config{Eye: "theme", Phrases: "theme", Every: 150, Speed: 1}
	alone := c
	if err := alone.flags(args); err != nil { // before the file, which may be broken
		return c, err
	}
	data, err := os.ReadFile(file)
	if file == "" || errors.Is(err, fs.ErrNotExist) {
		return alone, nil
	}
	if err != nil {
		return c, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields() // a typo would be silent
	if err = d.Decode(&c); err == nil {
		if _, end := d.Token(); end != io.EOF {
			err = errors.New("there is more after the settings")
		} else {
			err = c.check()
		}
	}
	if err != nil {
		return c, fmt.Errorf("%s: %w", file, err)
	}
	return c, c.flags(args)
}

func (c *config) flags(args []string) error {
	f := flag.NewFlagSet("kaiu", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&c.Eye, "eye", c.Eye, "")
	f.StringVar(&c.Phrases, "phrases", c.Phrases, "")
	f.StringVar(&c.Lang, "lang", c.Lang, "")
	f.Float64Var(&c.Every, "every", c.Every, "")
	f.Float64Var(&c.Speed, "speed", c.Speed, "")
	err := f.Parse(args)
	if err == nil && f.NArg() > 0 {
		err = fmt.Errorf("what is %q?", f.Arg(0))
	}
	if err == nil {
		err = c.check()
	}
	if err != nil {
		return errors.Join(errUsage, err)
	}
	return nil
}

// locale is the language for messages, as every program finds it.
func locale(env func(string) string) string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := env(k); v != "" {
			return v
		}
	}
	return ""
}

func (c config) options(t theme.Theme, locale string) rain.Options {
	on := func(s string) bool { return s == "on" || s == "theme" && t.Oddities }
	o := rain.Options{Eye: on(c.Eye), Every: c.Every}
	if on(c.Phrases) {
		if c.Lang != "" {
			locale = c.Lang
		}
		o.Phrases = words.In(locale)
	}
	return o
}

func main() {
	file := ""
	if dir, err := os.UserConfigDir(); err == nil { // without a home there is no file
		file = filepath.Join(dir, "kaiu", "config.json")
	}
	c, err := load(file, os.Args[1:])
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Printf(usage, strings.Join(words.Langs(), ", "))
		return
	case errors.Is(err, errUsage):
		fmt.Fprintf(os.Stderr, "kaiu: %s\nkaiu --help shows the options\n", strings.TrimPrefix(err.Error(), "usage\n"))
		os.Exit(2)
	case err == nil:
		err = show(c)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kaiu:", err)
		os.Exit(1)
	}
}

func show(c config) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stop()
	look, terr := theme.Current(ctx)
	if terr != nil {
		look = theme.Yomi
	}
	tty, err := screen.Open(os.Stdin, os.Stdout)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := tty.Close(); err == nil && ctx.Err() == nil {
			err = cerr // after a signal the terminal may be gone
		}
	}()
	ended := make(chan struct{})
	defer close(ended)
	go func() { // a terminal that takes no output holds the loop below for ever
		select {
		case <-ended:
			return
		case <-ctx.Done():
		}
		select {
		case <-ended:
		case <-time.After(time.Second):
			_ = tty.Abandon()
			os.Exit(1)
		}
	}()
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH) // before the size is read, or a change could be lost
	rows, cols, err := tty.Size()
	if err != nil {
		return err
	}
	lang := locale(os.Getenv)
	seed := uint64(time.Now().UnixNano()) //nolint:gosec // any number will do
	world := rain.New(c.options(look, lang), rows, cols, rand.New(rand.NewPCG(seed, 0)))
	grid, out := screen.NewGrid(rows, cols), screen.NewWriter(os.Stdout)

	key := make(chan struct{})
	go func() {
		_, _ = os.Stdin.Read(make([]byte, 1)) // an end of the input is an end too
		close(key)
	}()
	var themes <-chan theme.Theme
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		themes = theme.Watch(ctx, filepath.Join(dir, "kaiki.sock"), 5*time.Second, theme.Current)
	}
	tick := time.NewTicker(time.Second / 30)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-key:
			return nil
		case t := <-themes:
			if t != look {
				if t.Oddities != look.Oddities {
					world.Change(c.options(t, lang))
				}
				look = t
			}
		case <-resized:
			if rows, cols, err = tty.Size(); err != nil {
				return err
			}
			world.Resize(rows, cols)
			// All is drawn again, also in the old size: the terminal may have cut it in between.
			grid, out = screen.NewGrid(rows, cols), screen.NewWriter(os.Stdout)
		case now := <-tick.C:
			world.Step(min(now.Sub(last).Seconds(), .1) * c.Speed) // no jump after sleep
			last = now
			world.Draw(grid, look)
			if err := out.Draw(grid); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
		}
	}
}
