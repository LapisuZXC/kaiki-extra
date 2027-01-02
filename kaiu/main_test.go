package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/theme"
	"github.com/LapisuZXC/kaiki-extra/kaiu/internal/words"
)

func TestLoad(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.json")
	c, err := load(file, nil)
	if err != nil || c != (config{"theme", "theme", "", 20, 1}) {
		t.Errorf("without a file: %+v, %v", c, err)
	}
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"eye":"on","after":60,"lang":"en"}`)
	c, err = load(file, []string{"--after=7", "--phrases", "off"})
	if err != nil || c != (config{"on", "off", "en", 7, 1}) {
		t.Errorf("flags over the file over the defaults: %+v, %v", c, err)
	}
	for _, bad := range []string{`{`, `{"eyes":"on"}`, `{"eye":"yes"}`, `{"speed":0}`, `{"lang":"xx"}`, `{"eye":"on"}} junk`} {
		write(bad)
		if _, err := load(file, nil); err == nil || errors.Is(err, errUsage) || !strings.Contains(err.Error(), file) {
			t.Errorf("file %s: %v", bad, err)
		}
	}
	if _, err := load(file, []string{"--help"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("--help with a broken file: %v", err)
	}
	write(`{}`)
	for _, bad := range []string{"--eye=1", "--lang=../ru", "--after=-1", "--after=NaN", "--every=5", "--speed=-1", "--what", "x"} {
		if _, err := load(file, []string{bad}); !errors.Is(err, errUsage) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if _, err := load(file, []string{"--help"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("--help: %v", err)
	}
}

func TestOptions(t *testing.T) {
	c := config{Eye: "theme", Phrases: "theme", After: 1, Speed: 1}
	plain := theme.Yomi
	plain.Oddities = false
	if o := c.options(theme.Yomi, "ru_RU.UTF-8"); !o.Eye || o.Phrases[0] != words.In("ru")[0] {
		t.Errorf("Yomi: %v", o.Eye)
	}
	if o := c.options(plain, "ru"); o.Eye || o.Phrases != nil {
		t.Error("a theme without oddities has an eye or phrases")
	}
	c = config{Eye: "on", Phrases: "on", Lang: "en"}
	if o := c.options(plain, "ru"); !o.Eye || o.Phrases[0] != words.In("en")[0] {
		t.Error("the user's choice does not win over the theme and the locale")
	}
	c = config{Eye: "off", Phrases: "off"}
	if o := c.options(theme.Yomi, "ru"); o.Eye || o.Phrases != nil {
		t.Error("off does not win over the theme")
	}
}

func TestLocale(t *testing.T) {
	env := map[string]string{"LANG": "en_US.UTF-8"}
	get := func(k string) string { return env[k] }
	for _, c := range [][2]string{{"", "en_US.UTF-8"}, {"LC_MESSAGES", "ru"}, {"LC_ALL", "ja"}} {
		if c[0] != "" {
			env[c[0]] = c[1]
		}
		if got := locale(get); got != c[1] {
			t.Errorf("with %s: %q", c[0], got)
		}
	}
}
