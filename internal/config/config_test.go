package config

import (
	"testing"
)

func TestParseKeepsDefaults(t *testing.T) {
	c, err := ParseIn([]byte("[font]\nsize = 14\n"), "config.toml", AppConfigDir())
	if err != nil {
		t.Fatal(err)
	}
	if c.Font.Size != 14 {
		t.Errorf("size = %v, want 14", c.Font.Size)
	}
}

func TestCursorStyleValues(t *testing.T) {
	c, err := ParseIn([]byte("[font]\nsize = 14\n"), "config.toml", AppConfigDir())
	if err != nil {
		t.Fatal(err)
	}
	if c.Terminal.CursorStyle != "block" {
		t.Errorf("default cursor_style = %q, want block", c.Terminal.CursorStyle)
	}
	for _, want := range []string{"bar", "underline"} {
		c, err := ParseIn([]byte("[terminal]\ncursor_style = \""+want+"\"\n"), "config.toml", AppConfigDir())
		if err != nil {
			t.Fatal(err)
		}
		if c.Terminal.CursorStyle != want {
			t.Errorf("cursor_style = %q, want %q", c.Terminal.CursorStyle, want)
		}
	}
}

func TestParseAcceptsOldTabBar(t *testing.T) {
	// The setting is gone; older files keep their line and are ignored.
	for _, side := range []string{"left", "right", "top", "bottom"} {
		if _, err := ParseIn([]byte("[window]\ntab_bar = \""+side+"\"\n"), "config.toml", AppConfigDir()); err != nil {
			t.Errorf("tab_bar = %q: %v", side, err)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for _, in := range []string{
		"[font]\nsize = -1\n",
		"[terminal]\nexit_action = \"wait\"\n",
		"[terminal]\ncursor_style = \"oval\"\n",
		"[nope]\nx = 1\n",
		"not = [toml\n",
	} {
		if _, err := ParseIn([]byte(in), "config.toml", AppConfigDir()); err == nil {
			t.Errorf("ParseIn(%q) = nil error", in)
		}
	}
}
