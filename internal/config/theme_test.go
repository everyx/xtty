package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func isolateThemeDirs(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestResolveTerminalThemeDefault(t *testing.T) {
	isolateThemeDirs(t)
	light, dark, err := ResolveTerminalThemeIn(AppConfigDir(), "")
	if err != nil || light != nil || dark != nil {
		t.Fatalf("ResolveTerminalThemeIn(AppConfigDir(), \"\") = %v, %v, %v; want nil, nil, nil", light, dark, err)
	}
	c, err := ParseIn([]byte("[terminal]\ntheme = \"\"\n"), "config.toml", AppConfigDir())
	if err != nil || c.Terminal.Theme != "" {
		t.Fatalf("empty theme: %+v, %v", c.Terminal, err)
	}
}

func TestResolveTerminalThemeBuiltIn(t *testing.T) {
	isolateThemeDirs(t)
	c, err := ParseIn([]byte("[terminal]\ntheme = \"Dracula\"\n"), "config.toml", AppConfigDir())
	if err != nil || c.Terminal.Theme != "Dracula" {
		t.Fatalf("Dracula parse: %+v, %v", c.Terminal, err)
	}
	light, dark, err := ResolveTerminalThemeIn(AppConfigDir(), "Dracula")
	if err != nil {
		t.Fatal(err)
	}
	if light != dark {
		t.Fatal("single theme resolved to two palettes")
	}
	th := light
	if th.Background != core.RGB(0x282a36) || th.Foreground != core.RGB(0xf8f8f2) ||
		th.Cursor != core.RGB(0xf8f8f2) || th.CursorText != core.RGB(0x282a36) ||
		th.Selection != core.RGB(0x44475a) || th.SelectionText != core.RGB(0xffffff) ||
		th.Palette[1] != core.RGB(0xff5555) || th.Palette[4] != core.RGB(0xbd93f9) ||
		th.Palette[15] != core.RGB(0xffffff) {
		t.Fatalf("Dracula colors = %+v", th)
	}
}

func TestResolveTerminalThemePair(t *testing.T) {
	isolateThemeDirs(t)
	specs := []string{
		"light:Rose Pine Dawn,dark:Rose Pine",
		" dark : Rose Pine , light : Rose Pine Dawn ",
		"light=Rose Pine Dawn,dark=Rose Pine",
	}
	for _, spec := range specs {
		light, dark, err := ResolveTerminalThemeIn(AppConfigDir(), spec)
		if err != nil {
			t.Fatalf("ResolveTerminalThemeIn(AppConfigDir(), %q): %v", spec, err)
		}
		if light.Background != core.RGB(0xfaf4ed) || light.Foreground != core.RGB(0x575279) {
			t.Fatalf("%q light = %+v, want Rose Pine Dawn", spec, light)
		}
		if dark.Background != core.RGB(0x191724) || dark.Foreground != core.RGB(0xe0def4) {
			t.Fatalf("%q dark = %+v, want Rose Pine", spec, dark)
		}
	}
	// Naming the same theme on both sides is one palette.
	light, dark, err := ResolveTerminalThemeIn(AppConfigDir(), "light:Dracula,dark:Dracula")
	if err != nil || light != dark || light.Background != core.RGB(0x282a36) {
		t.Fatalf("same pair = %v, %v, %v", light, dark, err)
	}
}

func TestUserThemeDiscoveryAndPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir := filepath.Join(home, ".config", AppID, "themes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTheme := func(path, bg string) {
		t.Helper()
		body := "background = " + bg + "\nforeground = #a0b0c0\n" +
			"cursor-color = #112233\ncursor-text = #445566\n" +
			"selection-background = #778899\nselection-foreground = #aabbcc\n" +
			"palette = 0=#010203\npalette = 1=#a1b1c1\n"
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	user := filepath.Join(dir, "Test Theme")
	writeTheme(user, "#102030")
	// An xTTY theme named like a built-in takes precedence.
	writeTheme(filepath.Join(dir, "Dracula"), "#203040")
	abs := filepath.Join(t.TempDir(), "theme file")
	writeTheme(abs, "#304050")

	cases := []struct {
		spec string
		bg   core.Color
	}{
		{"Test Theme", core.RGB(0x102030)},
		{"Dracula", core.RGB(0x203040)},
		{abs, core.RGB(0x304050)},
		{"~/outside theme", core.RGB(0x405060)},
	}
	writeTheme(filepath.Join(home, "outside theme"), "#405060")
	writeTheme(filepath.Join(dir, "rose,pine"), "#506070")
	writeTheme(filepath.Join(dir, "colon:name"), "#607080")
	punctuated := filepath.Join(t.TempDir(), "theme:name,with")
	writeTheme(punctuated, "#708090")
	cases = append(cases,
		struct {
			spec string
			bg   core.Color
		}{"rose,pine", core.RGB(0x506070)},
		struct {
			spec string
			bg   core.Color
		}{"colon:name", core.RGB(0x607080)},
		struct {
			spec string
			bg   core.Color
		}{punctuated, core.RGB(0x708090)},
	)
	// Ghostty's user directory remains a fallback; xTTY's directory wins for
	// the same name.
	ghosttyDir := filepath.Join(home, ".config", "ghostty", "themes")
	if err := os.MkdirAll(ghosttyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTheme(filepath.Join(ghosttyDir, "Dracula"), "#8090a0")
	writeTheme(filepath.Join(ghosttyDir, "Ghostty Only"), "#90a0b0")
	cases = append(cases,
		struct {
			spec string
			bg   core.Color
		}{"Dracula", core.RGB(0x203040)},
		struct {
			spec string
			bg   core.Color
		}{"Ghostty Only", core.RGB(0x90a0b0)},
	)
	for _, tc := range cases {
		c, err := ParseIn([]byte("[terminal]\ntheme = \""+strings.ReplaceAll(tc.spec, "\\", "/")+"\"\n"), "config.toml", AppConfigDir())
		if err != nil {
			t.Fatalf("ParseIn(%q): %v", tc.spec, err)
		}
		light, dark, err := ResolveTerminalThemeIn(AppConfigDir(), c.Terminal.Theme)
		if err != nil {
			t.Fatalf("Resolve(%q): %v", tc.spec, err)
		}
		if light != dark {
			t.Fatalf("%q: single theme split into %p, %p", tc.spec, light, dark)
		}
		if light.Background != tc.bg || light.Foreground != core.RGB(0xa0b0c0) ||
			light.Cursor != core.RGB(0x112233) || light.CursorText != core.RGB(0x445566) ||
			light.Selection != core.RGB(0x778899) || light.SelectionText != core.RGB(0xaabbcc) ||
			light.Palette[0] != core.RGB(0x010203) || light.Palette[1] != core.RGB(0xa1b1c1) {
			t.Fatalf("%q theme = %+v", tc.spec, light)
		}
	}
}

func TestOwnThemeErrorDoesNotFallBack(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	own := filepath.Join(xdg, AppID, "themes")
	ghostty := filepath.Join(xdg, "ghostty", "themes")
	for _, dir := range []string{own, ghostty} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(own, "Broken"), []byte("background = not-a-color\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ghostty, "Broken"), []byte("background = #102030\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveTerminalThemeIn(AppConfigDir(), "Broken"); err == nil || !strings.Contains(err.Error(), "Broken") {
		t.Fatalf("ResolveTerminalThemeIn(AppConfigDir(), Broken) = %v, want own theme parse error", err)
	}
}

func TestThemeNamesIncludesOwnAndGhosttyThemes(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	own := filepath.Join(xdg, AppID, "themes")
	ghostty := filepath.Join(xdg, "ghostty", "themes")
	for _, dir := range []string{own, ghostty, filepath.Join(own, "subdir")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{
		filepath.Join(own, "My XTTY Theme"),
		filepath.Join(own, "Dracula"),
		filepath.Join(own, ".hidden"),
		filepath.Join(ghostty, "My XTTY Theme"),
		filepath.Join(ghostty, "Ghostty Only"),
	} {
		if err := os.WriteFile(path, []byte("background = #102030\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	names := ThemeNamesIn(AppConfigDir())
	for _, name := range []string{"Dracula", "My XTTY Theme", "Ghostty Only", "Catppuccin Mocha"} {
		if !slices.Contains(names, name) {
			t.Errorf("ThemeNamesIn(AppConfigDir()) missing %q", name)
		}
	}
	for _, bad := range []string{".hidden", "subdir"} {
		if slices.Contains(names, bad) {
			t.Errorf("ThemeNamesIn(AppConfigDir()) includes %q", bad)
		}
	}
	count := 0
	for _, name := range names {
		if name == "My XTTY Theme" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("ThemeNames() has My XTTY Theme %d times, want 1", count)
	}
	for i := 1; i < len(names); i++ {
		if strings.ToLower(names[i-1]) > strings.ToLower(names[i]) {
			t.Fatalf("ThemeNames() not sorted: %q before %q", names[i-1], names[i])
		}
	}
}

func TestParseUnknownSettingFallsBackToDefaults(t *testing.T) {
	isolateThemeDirs(t)
	for _, body := range []string{
		"[appearance]\ntheme = \"dark\"\n[terminal]\ntheme = \"Dracula\"\n[nope]\nx = 1\n",
		"not = [toml\n",
	} {
		c, err := ParseIn([]byte(body), "config.toml", AppConfigDir())
		if err == nil {
			t.Fatalf("ParseIn(%q) succeeded", body)
		}
		if !reflect.DeepEqual(c, Default()) {
			t.Errorf("ParseIn(%q) config = %+v, want defaults on error", body, c)
		}
	}
}

func TestTerminalThemeErrorsFallBackToDefaults(t *testing.T) {
	isolateThemeDirs(t)
	cases := []struct {
		spec string
		want []string
	}{
		{"No Such Theme", []string{"terminal.theme", "No Such Theme"}},
		{"light:Dracula", []string{"terminal.theme", "must name both light:<name> and dark:<name>"}},
		{"dark:Dracula", []string{"terminal.theme", "must name both light:<name> and dark:<name>"}},
		{"light:Dracula,dark:No Such Theme", []string{"terminal.theme", "dark", "No Such Theme"}},
		{"light:No Such Theme,dark:Dracula", []string{"terminal.theme", "light", "No Such Theme"}},
		{"light:,dark:Dracula", []string{"terminal.theme", "light"}},
		{"light:Dracula,light:Dracula", []string{"terminal.theme", "light"}},
		{"wat:Dracula,dark:Dracula", []string{"terminal.theme", "unknown key", "wat"}},
		{"light:Dracula,dark:Dracula,light:Dracula", []string{"terminal.theme", "must name both light:<name> and dark:<name>"}},
		{"/no/such/theme/file", []string{"terminal.theme", "/no/such/theme/file"}},
	}
	for _, tc := range cases {
		body := "[font]\nsize = 14\n[terminal]\ntheme = \"" + tc.spec + "\"\n"
		c, err := ParseIn([]byte(body), "config.toml", AppConfigDir())
		if err == nil {
			t.Fatalf("ParseIn(%q) accepted invalid theme", tc.spec)
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("ParseIn(%q) error = %q, want %q", tc.spec, err, want)
			}
		}
		if !reflect.DeepEqual(c, Default()) {
			t.Errorf("ParseIn(%q) config = %+v, want defaults on invalid setting", tc.spec, c)
		}
	}
}
