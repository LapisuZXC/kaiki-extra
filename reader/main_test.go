package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindow(t *testing.T) {
	for name, c := range map[string]struct{ clients, want string }{
		"none":          {`[{"address":"0x1","title":"kitty","focusHistoryID":0}]`, ""},
		"broken":        {`no`, ""},
		"with browser":  {`[{"address":"0x1","title":"Shelf · 怪奇 Reader — Mozilla Firefox","focusHistoryID":4}]`, "0x1"},
		"last used":     {`[{"address":"0x1","title":"a · 怪奇 Reader","focusHistoryID":4},{"address":"0x2","title":"b · 怪奇 Reader","focusHistoryID":2}]`, "0x2"},
		"not the lines": {`[{"address":"0x1","title":"Lines · 怪奇 Reader — Mozilla Firefox","focusHistoryID":1},{"address":"0x2","title":"b · 怪奇 Reader","focusHistoryID":2}]`, "0x2"},
		"other program": {`[{"address":"0x1","title":"a · 怪奇 Readers","focusHistoryID":1}]`, ""},
		"no address":    {`[{"address":"0x1' })","title":"a · 怪奇 Reader","focusHistoryID":1}]`, ""},
	} {
		if w, _ := find([]byte(c.clients), false); w.Address != c.want {
			t.Errorf("%s: %q, want %q", name, w.Address, c.want)
		}
	}
}

func TestFocus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if _, ok := find(clients(), false); ok {
		t.Error("focus without Hyprland")
	}
	script := `#!/bin/sh
[ "$1" = clients ] && echo '[{"address":"0xab","title":"a · 怪奇 Reader"}]' && exit
[ "$2" = "hl.dsp.focus({ window = 'address:0xab' })" ] && echo ok || echo bad
`
	if err := os.WriteFile(filepath.Join(dir, "hyprctl"), []byte(script), 0o700); err != nil { //nolint:gosec // a program
		t.Fatal(err)
	}
	if at, ok := find(clients(), false); !ok || !focus(at) {
		t.Error("the window was not focused")
	}
}

func TestLinesInSight(t *testing.T) {
	const monitors = `[{"activeWorkspace":{"id":2},"specialWorkspace":{"id":0}},{"activeWorkspace":{"id":5},"specialWorkspace":{"id":-98}}]`
	const page = `{"address":"0x1","title":"Lines · 怪奇 Reader — Mozilla Firefox","workspace":{"id":%s}%s}`
	for name, c := range map[string]struct {
		workspace, more, others string
		want                    bool
	}{
		"beside a game":       {"2", "", `,{"address":"0x2","title":"game","workspace":{"id":2}}`, true},
		"on the other screen": {"5", "", `,{"address":"0x2","title":"game","fullscreen":2,"workspace":{"id":2}}`, true},
		"behind a full game":  {"2", "", `,{"address":"0x2","title":"game","fullscreen":2,"workspace":{"id":2}}`, false},
		"full itself":         {"2", `,"fullscreen":2`, "", true},
		"other workspace":     {"3", "", "", false},
		"open scratchpad":     {"-98", "", "", true},
		"behind in its group": {"2", `,"hidden":true`, "", false},
	} {
		all := []byte("[" + fmt.Sprintf(page, c.workspace, c.more) + c.others + "]")
		w, ok := find(all, true)
		if !ok || w.Address != "0x1" {
			t.Fatalf("%s: found %v", name, w)
		}
		if got := inSight(w, all, []byte(monitors)); got != c.want {
			t.Errorf("%s: in sight %v", name, got)
		}
	}
}

// The login screen has a user manager of its own. A socket that it opens as well
// is taken when the user's manager asks for it.
func TestTheLoginScreenDoesNotTakeTheAddress(t *testing.T) {
	for _, unit := range []string{"dist/kaiki-reader.socket", "dist/kaiki-reader-ipv6.socket"} {
		raw, err := os.ReadFile(unit)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "\nConditionUser=!@system\n") {
			t.Errorf("%s opens for the users of the system too", unit)
		}
	}
}
