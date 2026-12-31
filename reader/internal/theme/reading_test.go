package theme

import (
	"encoding/json"
	"testing"
)

func palette(t *testing.T, variant string, colours, reading map[string]string) Palette {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"variant": variant, "colors": colours, "reading": reading})
	if err != nil {
		t.Fatal(err)
	}
	p, ok := parse(raw)
	if !ok {
		t.Fatal("not a palette")
	}
	return p
}

// Three themes nobody has: neon, grey and light.
func TestReadingColoursOfAnyTheme(t *testing.T) {
	for name, c := range map[string]struct {
		variant string
		colours map[string]string
	}{
		"neon":  {"dark", map[string]string{"bg0": "#05060a", "fg0": "#f0ffff", "fg1": "#8090a0", "muted": "#445060", "accent2": "#d0007a", "warn": "#c09000"}},
		"grey":  {"dark", map[string]string{"bg0": "#0a0a0c", "fg0": "#e8e8ec", "fg1": "#8a8a92", "muted": "#55555c", "accent2": "#7a7a84", "warn": "#a89a70"}},
		"light": {"light", map[string]string{"bg0": "#faf8f4", "fg0": "#1c1a18", "fg1": "#6a645c", "muted": "#a8a298", "accent2": "#e08090", "warn": "#d0a040"}},
	} {
		for _, k := range []string{"bg1", "bg2", "border_in", "accent1"} {
			c.colours[k] = c.colours["bg0"]
		}
		p := palette(t, c.variant, c.colours, nil)
		if p["read-text"] != c.colours["fg0"] {
			t.Errorf("%s: text %s", name, p["read-text"])
		}
		for k, least := range map[string]float64{"read-new": 9, "read-learning": 9, "read-note": 9, "read-due": 5.9} {
			if got := contrast(p[k], p["bg0"]); got < least {
				t.Errorf("%s: %s %s has a contrast of %.1f", name, k, p[k], got)
			}
		}
		if p["read-new"] == p["read-learning"] {
			t.Errorf("%s: new and learning are one colour", name)
		}
	}
}

func TestOwnReadingColours(t *testing.T) {
	own := map[string]string{"new": "#123456", "due": "red; }"}
	p := palette(t, "dark", yomi, own)
	if p["read-new"] != "#123456" {
		t.Errorf("new = %s", p["read-new"])
	}
	if !colour.MatchString(p["read-due"]) || !colour.MatchString(p["read-learning"]) {
		t.Errorf("due %s, learning %s", p["read-due"], p["read-learning"])
	}
	if yomi["read-new"] != "#f5bfca" {
		t.Error("the built-in palette was changed")
	}
}
