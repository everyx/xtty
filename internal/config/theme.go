package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/terminal"
)

// ResolveTerminalTheme parses spec and returns the light and dark terminal
// palettes for it. An empty spec returns nil, nil, which keeps the bundled
// VS Code light/dark pair.
//
// A single name applies to both appearances. A pair uses Ghostty's
// light:name,dark:name syntax (both required, order free) and is selected by
// the effective appearance. Names resolve from xTTY's own theme directory
// ($XDG_CONFIG_HOME/xtty/themes, ~/.config/xtty/themes by default), then
// Ghostty's user themes directory, then the bundled themes, or an absolute
// path; a leading ~/ expands to the home directory.
func ResolveTerminalTheme(spec string) (light, dark *terminal.Theme, err error) {
	names, set, err := parseTerminalTheme(spec)
	if err != nil {
		return nil, nil, fmt.Errorf("terminal.theme: %w", err)
	}
	if !set {
		return nil, nil, nil
	}
	if names[0] == names[1] {
		th, err := loadTerminalTheme(names[0])
		if err != nil {
			return nil, nil, fmt.Errorf("terminal.theme: %q: %w", names[0], err)
		}
		return th, th, nil
	}
	light, err = loadTerminalTheme(names[0])
	if err != nil {
		return nil, nil, fmt.Errorf("terminal.theme: light %q: %w", names[0], err)
	}
	dark, err = loadTerminalTheme(names[1])
	if err != nil {
		return nil, nil, fmt.Errorf("terminal.theme: dark %q: %w", names[1], err)
	}
	return light, dark, nil
}

// parseTerminalTheme parses the setting into light/dark names. set is false
// for the empty default.
func parseTerminalTheme(spec string) (names [2]string, set bool, err error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return names, false, nil
	}
	if !themePairSyntax(s) {
		return [2]string{s, s}, true, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return names, false, fmt.Errorf("%q must name both light:<name> and dark:<name>", spec)
	}
	var hasLight, hasDark bool
	for _, part := range parts {
		key, value, ok := strings.Cut(part, ":")
		if !ok {
			key, value, ok = strings.Cut(part, "=")
		}
		if !ok {
			return names, false, fmt.Errorf("%q must name both light:<name> and dark:<name>", spec)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "light":
			if hasLight || value == "" {
				return names, false, fmt.Errorf("%q has no single non-empty light theme", spec)
			}
			names[0], hasLight = value, true
		case "dark":
			if hasDark || value == "" {
				return names, false, fmt.Errorf("%q has no single non-empty dark theme", spec)
			}
			names[1], hasDark = value, true
		default:
			return names, false, fmt.Errorf("%q has unknown key %q (want light or dark)", spec, key)
		}
	}
	if !hasLight || !hasDark {
		return names, false, fmt.Errorf("%q must name both light and dark themes", spec)
	}
	return names, true, nil
}

// themePairSyntax reports whether s uses the light:/dark: pair keys. A single
// theme name or absolute path may contain punctuation like commas, equals
// signs or colons; only segments that start with a pair key are treated as
// pair syntax, so those paths still resolve as one theme.
func themePairSyntax(s string) bool {
	for _, part := range strings.Split(s, ",") {
		key, _, ok := strings.Cut(part, ":")
		if !ok {
			key, _, ok = strings.Cut(part, "=")
		}
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "light", "dark":
			return true
		}
	}
	return false
}

// loadTerminalTheme resolves a name from xTTY's own themes directory first,
// then falls back to NSGo's Ghostty lookup (Ghostty user directory, bundled
// themes, or absolute paths).
func loadTerminalTheme(name string) (*terminal.Theme, error) {
	if path, ok := xttyThemePath(name); ok {
		th, err := readTerminalTheme(path)
		if !errors.Is(err, fs.ErrNotExist) {
			return th, err
		}
	}
	return terminal.GhosttyTheme(expandThemeHome(name))
}

// xttyThemePath returns the xTTY theme file for a plain theme name, or ok
// false for absolute paths and names with path separators or dot segments,
// which only NSGo's Ghostty resolver accepts.
func xttyThemePath(name string) (path string, ok bool) {
	if name == "" || filepath.IsAbs(name) || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", false
	}
	dir := xttyThemesDir()
	if dir == "" {
		return "", false
	}
	return filepath.Join(dir, name), true
}

func xttyThemesDir() string {
	dir, err := Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "themes")
}

func readTerminalTheme(path string) (*terminal.Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("terminal: %w", err)
	}
	th, err := terminal.ParseGhosttyTheme(data)
	if err != nil {
		return nil, fmt.Errorf("%w in %s", err, path)
	}
	return th, nil
}

// ThemeNames returns every theme name xTTY accepts, sorted: xTTY's user
// themes, Ghostty's user themes, and NSGo's bundled themes, with duplicate
// names listed once. A theme in xTTY's directory takes precedence when the
// same name also exists in Ghostty's directory or the bundled set.
func ThemeNames() []string {
	names := terminal.GhosttyThemes()
	if dir := xttyThemesDir(); dir != "" {
		if entries, err := os.ReadDir(dir); err == nil {
			for _, entry := range entries {
				name := entry.Name()
				if entry.IsDir() || strings.HasPrefix(name, ".") {
					continue
				}
				names = append(names, name)
			}
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(names)
}

// expandThemeHome expands a leading ~/ like Ghostty's theme path handling.
func expandThemeHome(name string) string {
	if name != "~" && !strings.HasPrefix(name, "~/") && !strings.HasPrefix(name, `~\`) {
		return name
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return name
	}
	if name == "~" {
		return home
	}
	return filepath.Join(home, name[2:])
}
