// Package config is xTTY's settings: the TOML file under the user's config
// directory and its defaults.
package config

import (
	"path/filepath"

	"github.com/nsgo-dev/nsgo/core"
)

// AppID is xTTY's application ID (nsgo.yaml). It is the one source for the
// app-scoped directory name NSGo derives from core.AppDirs/Scope.ConfigDir
// (io.github.everyx.xtty under the config base directory on Linux) and for
// the D-Bus bus name.
const AppID = "io.github.everyx.xtty"

// Config is every setting xtty has. The zero value of each field means the
// default, spelled out in Default.
type Config struct {
	Appearance Appearance `toml:"appearance"`
	Font       Font       `toml:"font"`
	Window     Window     `toml:"window"`
	Terminal   Terminal   `toml:"terminal"`
}

// Appearance is the colors and the focus treatment.
type Appearance struct {
	// Theme names the color scheme: "dark", "light" or "" to follow the
	// desktop's preference.
	Theme string `toml:"theme"`
	// Accent is kept so older files still parse; it is no longer read —
	// the desktop's accent always applies.
	Accent string `toml:"accent"`
	// UnfocusedOpacity is kept so older files still parse; it is no longer
	// read — unfocused panes always dim by the fixed amount in app.
	UnfocusedOpacity float64 `toml:"unfocused_opacity"`
	// DividerColor is kept so older files still parse; it is no longer
	// read — the gap between the cards is the divider now.
	DividerColor string `toml:"divider_color"`
}

// Font is the text's face and size.
type Font struct {
	// Family is the font family: "" asks the desktop's monospace font, then
	// fontconfig's monospace. Missing glyphs fall back through fontconfig.
	Family string `toml:"family"`
	// Size is the point size: 0 is 13.
	Size float64 `toml:"size"`
	// LineHeight is accepted for files written before it was dropped, and
	// ignored: the terminal's font metrics decide the line height. It is not
	// in Template, so an old file keeps its line and no new file gets
	// one.
	LineHeight float64 `toml:"line_height"`
	// Padding is kept so older files still parse; it is no longer read —
	// the grid has no padding.
	PaddingX float64 `toml:"padding_x"`
	PaddingY float64 `toml:"padding_y"`
}

// Window is the frame's look.
type Window struct {
	// TabBar is accepted for files written when the tab bar could sit on
	// either side, and ignored: the tab bar is fixed on the left.
	TabBar string `toml:"tab_bar"`
}

// Terminal is what the programs take.
type Terminal struct {
	// Scrollback is how many bytes of output to keep above the screen: 0 is
	// 10 MB.
	Scrollback int `toml:"scrollback"`
	// Shell is the program to run: "" is the user's login shell.
	Shell []string `toml:"shell"`
	// ConfirmClose asks before closing a terminal whose program still runs.
	// A shell that reports its prompt (OSC 133 shell integration) is not
	// running anything, so it closes without asking; without the reports,
	// every terminal counts as running.
	ConfirmClose bool `toml:"confirm_close"`
	// ExitAction is what a terminal does when its program exits: "close"
	// (the default), "keep" its last screen, or "restart" the program. A
	// program that cannot start is shown as an error panel instead.
	ExitAction string `toml:"exit_action"`
	// ClipboardRead lets programs read the clipboard (OSC 52). Off by
	// default, so a program cannot read what you copied elsewhere without a
	// prompt; writes are always allowed.
	ClipboardRead bool `toml:"clipboard_read"`
	// CursorStyle is the default cursor shape: "block" (the default), "bar"
	// or "underline". Programs can still request their own shape with
	// DECSCUSR; this is the shape they reset to.
	CursorStyle string `toml:"cursor_style"`
	// Theme selects the terminal's palette: "" keeps the bundled VS Code
	// light/dark pair; a theme name from the themes/ directory inside the
	// app config directory (or Ghostty's themes, or an absolute file path)
	// applies to both appearances; "light:<name>,dark:<name>" follows
	// light/dark appearance.
	Theme string `toml:"theme"`
}

// Default is every setting's default.
func Default() Config {
	return Config{
		Appearance: Appearance{Theme: "", Accent: "", UnfocusedOpacity: 0.7, DividerColor: ""},
		Font:       Font{Family: "", Size: 13, PaddingX: 8, PaddingY: 8},
		Window:     Window{},
		Terminal:   Terminal{Scrollback: 10 << 20, Shell: nil, ConfirmClose: true, ExitAction: "close", ClipboardRead: false, CursorStyle: "block", Theme: ""},
	}
}

// AppConfigDir is the scope-free app config directory:
// core.AppDirs(AppID).Config. On Linux that is
// $XDG_CONFIG_HOME/io.github.everyx.xtty (or ~/.config/io.github.everyx.xtty
// by default), following NSGo's XDG rules (relative XDG or HOME paths are
// ignored); on other platforms it is whatever NSGo returns. The running
// app must prefer its scope's ConfigDir (core.Scope.ConfigDir), passed to
// LoadIn and friends explicitly; this helper is for pre-nsgo.Run CLI paths
// (--list-themes) and as a fallback in tests that have no scope.
func AppConfigDir() string {
	return core.AppDirs(AppID).Config
}

// PathIn is the config file's path inside dir ("" when dir is "").
func PathIn(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "config.toml")
}

// ThemesDir is the user terminal themes directory inside dir.
func ThemesDir(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "themes")
}
