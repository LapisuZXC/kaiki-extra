package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindow(t *testing.T) {
	for name, c := range map[string]struct{ clients, want string }{
		"none":          {`[{"address":"0x1","title":"kitty","focusHistoryID":0}]`, ""},
		"broken":        {`no`, ""},
		"with browser":  {`[{"address":"0x1","title":"Shelf · 怪奇 Reader — Mozilla Firefox","focusHistoryID":4}]`, "0x1"},
		"last used":     {`[{"address":"0x1","title":"a · 怪奇 Reader","focusHistoryID":4},{"address":"0x2","title":"b · 怪奇 Reader","focusHistoryID":2}]`, "0x2"},
		"other program": {`[{"address":"0x1","title":"a · 怪奇 Readers","focusHistoryID":1}]`, ""},
		"no address":    {`[{"address":"0x1' })","title":"a · 怪奇 Reader","focusHistoryID":1}]`, ""},
	} {
		if got := window([]byte(c.clients)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestFocus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if focus() {
		t.Error("focus without Hyprland")
	}
	script := `#!/bin/sh
[ "$1" = clients ] && echo '[{"address":"0xab","title":"a · 怪奇 Reader"}]' && exit
[ "$2" = "hl.dsp.focus({ window = 'address:0xab' })" ] && echo ok || echo bad
`
	if err := os.WriteFile(filepath.Join(dir, "hyprctl"), []byte(script), 0o700); err != nil { //nolint:gosec // a program
		t.Fatal(err)
	}
	if !focus() {
		t.Error("the window was not focused")
	}
}
