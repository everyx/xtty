package config

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAppConfigDirUsesNSGoXDG(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("XDG expectations are Linux-specific, GOOS=%s", runtime.GOOS)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)

	t.Setenv("XDG_CONFIG_HOME", "")
	if got, want := AppConfigDir(), filepath.Join(home, ".config", AppID); got != want {
		t.Errorf("empty XDG: AppConfigDir() = %q, want %q", got, want)
	}
	// core.AppDirs is the same scope-free source the CLI uses.
	if got := core.AppDirs(AppID).Config; got != AppConfigDir() {
		t.Errorf("core.AppDirs(AppID).Config = %q, AppConfigDir() = %q, want same", got, AppConfigDir())
	}

	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if got, want := AppConfigDir(), filepath.Join(xdg, AppID); got != want {
		t.Errorf("absolute XDG: AppConfigDir() = %q, want %q", got, want)
	}

	// NSGo ignores a relative XDG_CONFIG_HOME per the XDG spec.
	t.Setenv("XDG_CONFIG_HOME", "relative/cfg")
	if got, want := AppConfigDir(), filepath.Join(home, ".config", AppID); got != want {
		t.Errorf("relative XDG: AppConfigDir() = %q, want %q", got, want)
	}
}

func TestLoadInWritesTemplateInInjectedDir(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "cfg")
	c, err := LoadIn(dest)
	if err != nil {
		t.Fatal(err)
	}
	if c.Font.Size != Default().Font.Size {
		t.Errorf("fresh LoadIn size = %v, want default %v", c.Font.Size, Default().Font.Size)
	}
	body, err := os.ReadFile(PathIn(dest))
	if err != nil || string(body) != Template {
		t.Errorf("template in injected dir = %q... (%v), want Template written", body[:min(20, len(body))], err)
	}
}

func TestResolveAndListThemesUseInjectedDir(t *testing.T) {
	home := t.TempDir()
	xdg := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)

	injected := t.TempDir()
	writeTestFile(t, filepath.Join(ThemesDir(injected), "Injected"), "background = #102030\nforeground = #a0b0c0\n")
	// A different file of the same name in the AppDirs directory must not win
	// when an injected dir is given.
	writeTestFile(t, filepath.Join(ThemesDir(AppConfigDir()), "Injected"), "background = #203040\nforeground = #a0b0c0\n")

	light, _, err := ResolveTerminalThemeIn(injected, "Injected")
	if err != nil || light.Background != core.RGB(0x102030) {
		t.Fatalf("ResolveTerminalThemeIn(injected) = %+v, %v; want injected #102030", light, err)
	}
	if !slices.Contains(ThemeNamesIn(injected), "Injected") {
		t.Error("ThemeNamesIn(injected) missing Injected")
	}
	c, err := ParseIn([]byte("[terminal]\ntheme = \"Injected\"\n"), "config.toml", injected)
	if err != nil || c.Terminal.Theme != "Injected" {
		t.Fatalf("ParseIn with injected theme = %+v, %v", c, err)
	}
}

// The pre-app-id directory under the config base is not read: a config or
// theme there is neither loaded nor listed, and nothing is copied from it.
func TestPreAppIDDirIsNotRead(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", xdg)
	oldDir := filepath.Join(xdg, "xtty")
	writeTestFile(t, filepath.Join(oldDir, "config.toml"), "[font]\nsize = 23\n")
	writeTestFile(t, filepath.Join(oldDir, "themes", "Old Path Theme"), "background = #102030\nforeground = #a0b0c0\n")
	dir := AppConfigDir()

	if slices.Contains(ThemeNamesIn(dir), "Old Path Theme") {
		t.Error("ThemeNamesIn listed a theme from the pre-app-id dir")
	}
	if _, _, err := ResolveTerminalThemeIn(dir, "Old Path Theme"); err == nil {
		t.Error("ResolveTerminalThemeIn resolved a theme from the pre-app-id dir")
	}
	c, err := LoadIn(dir)
	if err != nil || c.Font.Size != Default().Font.Size {
		t.Errorf("LoadIn = size %v, %v; want defaults (template), not pre-app-id 23", c.Font.Size, err)
	}
	if _, err := os.Stat(filepath.Join(ThemesDir(dir), "Old Path Theme")); !os.IsNotExist(err) {
		t.Errorf("a read copied the pre-app-id theme into dir (stat err = %v)", err)
	}
}
