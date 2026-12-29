package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	baseterminal "github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	uiterminal "github.com/nsgo-dev/nsgo/ui/terminal"

	"xtty/internal/config"
)

// panelTheme builds a pane the way the workspace does and returns the
// terminal view's assigned palettes, proving the mounted terminal receives
// the selected theme rather than only the app-level cache.
func panelTheme(t *testing.T, w *Workspace, key string, cfg config.Config) (light, dark *baseterminal.Theme) {
	t.Helper()
	tab := w.tabOfPanel(key)
	if tab == nil {
		t.Fatalf("no tab holds panel %s", key)
	}
	node := w.panel(w.scope, tab, key, cfg, false)
	root, ok := node.(core.View)
	if !ok || len(root.Children) == 0 {
		t.Fatalf("panel %s = %T, want a core.View wrapping its context menu", key, node)
	}
	menu, ok := root.Children[0].(base.ContextMenu)
	if !ok {
		t.Fatalf("panel %s child = %T, want base.ContextMenu", key, root.Children[0])
	}
	termView, ok := menu.Trigger.(uiterminal.View)
	if !ok {
		t.Fatalf("panel %s trigger = %T, want uiterminal.View", key, menu.Trigger)
	}
	return termView.Theme, termView.DarkTheme
}

func TestTerminalThemeDefaultAndSelected(t *testing.T) {
	cfg := config.Default()
	app, a := start(t, cfg)
	app.Settle()
	light, dark := a.paletteSet().themes(a.ws.scope)
	if light != nil || dark != nil {
		t.Fatalf("default no-material themes = %v, %v; want nil, nil", light, dark)
	}
	if viewLight, viewDark := panelTheme(t, a.ws, "term-1", cfg); viewLight != nil || viewDark != nil {
		t.Fatalf("default mounted pane palette = %v/%v, want nil/nil for NSGo's VS Code pair", viewLight, viewDark)
	}

	cfg.Terminal.Theme = "Dracula"
	a.Reload(cfg, nil)
	app.Settle()
	if got := a.cfg.Get().Terminal.Theme; got != "Dracula" {
		t.Fatalf("reloaded terminal.theme = %q, want Dracula", got)
	}
	light, dark = a.paletteSet().themes(a.ws.scope)
	if light == nil || dark == nil || light != dark {
		t.Fatalf("Dracula themes = %v, %v; want one shared palette", light, dark)
	}
	if viewLight, viewDark := panelTheme(t, a.ws, "term-1", cfg); viewLight != light || viewDark != dark {
		t.Fatalf("mounted pane palette = %p/%p, want cached %p/%p", viewLight, viewDark, light, dark)
	}
	if light.Background != core.RGB(0x282a36) || light.Foreground != core.RGB(0xf8f8f2) ||
		light.Cursor != core.RGB(0xf8f8f2) || light.CursorText != core.RGB(0x282a36) ||
		light.Selection != core.RGB(0x44475a) || light.SelectionText != core.RGB(0xffffff) ||
		light.Palette[1] != core.RGB(0xff5555) || light.Palette[4] != core.RGB(0xbd93f9) ||
		light.Palette[15] != core.RGB(0xffffff) {
		t.Fatalf("Dracula palette = %+v", light)
	}
	if !app.Exists("id:terminal-term-1") {
		t.Fatal("existing terminal disappeared after theme reload")
	}
}

func TestTerminalThemeHotReloadExistingPanesAndNewTab(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	if !app.Exists("id:terminal-term-1") || !app.Exists("id:terminal-term-2") {
		t.Fatal("split panes did not mount")
	}

	cfg := config.Default()
	cfg.Terminal.Theme = "Catppuccin Mocha"
	a.Reload(cfg, nil)
	app.Settle()
	for _, id := range []string{"terminal-term-1", "terminal-term-2"} {
		if !app.Exists("id:" + id) {
			t.Fatalf("existing pane %s disappeared after theme reload", id)
		}
	}
	light, dark := a.paletteSet().themes(a.ws.scope)
	if light == nil || light.Background != core.RGB(0x1e1e2e) || light.Foreground != core.RGB(0xcdd6f4) ||
		light.Palette[1] != core.RGB(0xf38ba8) || dark != light {
		t.Fatalf("hot-reloaded theme = %+v / %+v, want Catppuccin Mocha", light, dark)
	}
	for _, key := range []string{"term-1", "term-2"} {
		if viewLight, viewDark := panelTheme(t, a.ws, key, cfg); viewLight != light || viewDark != dark {
			t.Fatalf("pane %s after reload = %p/%p, want Catppuccin %p/%p", key, viewLight, viewDark, light, dark)
		}
	}

	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	if !app.Exists("id:terminal-term-3") {
		t.Fatal("new tab did not mount")
	}
	light, dark = a.paletteSet().themes(a.ws.scope)
	if light == nil || light.Background != core.RGB(0x1e1e2e) || dark != light {
		t.Fatalf("new tab theme = %+v / %+v, want Catppuccin Mocha", light, dark)
	}
	if viewLight, viewDark := panelTheme(t, a.ws, "term-3", cfg); viewLight != light || viewDark != dark {
		t.Fatalf("new tab pane palette = %p/%p, want Catppuccin %p/%p", viewLight, viewDark, light, dark)
	}
}

func TestTerminalThemeNewWindow(t *testing.T) {
	cfg := config.Default()
	cfg.Terminal.Theme = "Dracula"
	app, a := startWithWindows(t, cfg)
	app.Settle()
	if len(a.workspaces) != 1 {
		t.Fatalf("workspaces = %d, want 1", len(a.workspaces))
	}
	app.Post(func() { a.newWindow() })
	app.Settle()
	if len(a.workspaces) != 2 {
		t.Fatalf("workspaces = %d after new window, want 2", len(a.workspaces))
	}
	ws2 := a.workspaces[1]
	if ws2 == a.ws {
		t.Fatal("new window reused the source workspace")
	}
	light, dark := a.paletteSet().themes(ws2.scope)
	if light == nil || light.Background != core.RGB(0x282a36) || light.Foreground != core.RGB(0xf8f8f2) || dark != light {
		t.Fatalf("new window theme = %+v / %+v, want Dracula", light, dark)
	}
	tab := ws2.activeTab()
	if tab == nil {
		t.Fatal("new window has no active tab")
	}
	if viewLight, viewDark := panelTheme(t, ws2, tab.key, cfg); viewLight != light || viewDark != dark {
		t.Fatalf("new window pane palette = %p/%p, want Dracula %p/%p", viewLight, viewDark, light, dark)
	}
}

func TestTerminalThemePairFollowsEffectiveAppearance(t *testing.T) {
	cfg := config.Default()
	cfg.Appearance.Theme = "light"
	cfg.Terminal.Theme = "light:Rose Pine Dawn,dark:Rose Pine"
	app, a := start(t, cfg)
	app.Settle()
	if a.ws.scope.Env().Dark() {
		t.Fatal("forced light appearance is dark")
	}
	light, dark := a.paletteSet().themes(a.ws.scope)
	if light == nil || dark == nil || light == dark ||
		light.Background != core.RGB(0xfaf4ed) || light.Foreground != core.RGB(0x575279) ||
		dark.Background != core.RGB(0x191724) || dark.Foreground != core.RGB(0xe0def4) {
		t.Fatalf("light/dark pair = %+v / %+v", light, dark)
	}
	viewLight, viewDark := panelTheme(t, a.ws, "term-1", cfg)
	if viewLight != light || viewDark != dark {
		t.Fatalf("pair pane palette = %p/%p, want %p/%p", viewLight, viewDark, light, dark)
	}
	if shown := viewLight; shown.Background != core.RGB(0xfaf4ed) {
		t.Fatalf("light appearance picked %+v, want Rose Pine Dawn", shown)
	}

	cfg.Appearance.Theme = "dark"
	a.Reload(cfg, nil)
	app.Settle()
	if !a.ws.scope.Env().Dark() {
		t.Fatal("forced dark appearance stayed light")
	}
	light, dark = a.paletteSet().themes(a.ws.scope)
	if light == nil || dark == nil ||
		light.Background != core.RGB(0xfaf4ed) || dark.Background != core.RGB(0x191724) {
		t.Fatalf("pair after appearance switch = %+v / %+v", light, dark)
	}
	viewLight, viewDark = panelTheme(t, a.ws, "term-1", cfg)
	if viewLight != light || viewDark != dark {
		t.Fatalf("pair pane palette after switch = %p/%p, want %p/%p", viewLight, viewDark, light, dark)
	}
	if !a.ws.scope.Env().Dark() || viewDark.Background != core.RGB(0x191724) {
		t.Fatalf("dark appearance picked %+v, want Rose Pine", viewDark)
	}
}

func TestTerminalThemeMaterialTint(t *testing.T) {
	env := nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, CanStartDrag: true, WindowMaterial: core.WindowMaterialMica})

	cfg := config.Default()
	cfg.Terminal.Theme = "Dracula"
	app, a := start(t, cfg, env)
	app.Settle()
	if !desktop.ShowsMaterial(a.ws.scope) {
		t.Fatal("material test environment reports no material")
	}
	light, dark := a.paletteSet().themes(a.ws.scope)
	if light == nil || dark == nil {
		t.Fatal("material selected theme is nil")
	}
	if light.Background != core.RGBA(0x282a36, materialTerminalOpacity) ||
		light.Foreground != core.RGB(0xf8f8f2) || light.Palette[1] != core.RGB(0xff5555) {
		t.Fatalf("material-tinted Dracula = %+v", light)
	}
	if viewLight, viewDark := panelTheme(t, a.ws, "term-1", cfg); viewLight != light || viewDark != dark {
		t.Fatalf("material pane palette = %p/%p, want tinted %p/%p", viewLight, viewDark, light, dark)
	}
	freshLight, freshDark, err := config.ResolveTerminalThemeIn(config.AppConfigDir(), "Dracula")
	if err != nil || freshLight.Background != core.RGB(0x282a36) || freshDark != freshLight {
		t.Fatalf("material tint mutated resolved theme: %+v / %+v, err %v", freshLight, freshDark, err)
	}

	// The default pair still gets the same material tint as before.
	cfg = config.Default()
	appDefault, aDefault := start(t, cfg, env)
	appDefault.Settle()
	light, dark = aDefault.paletteSet().themes(aDefault.ws.scope)
	if light == nil || dark == nil ||
		light.Background != core.RGBA(0xffffff, materialTerminalOpacity) ||
		dark.Background != core.RGBA(0x1e1e1e, materialTerminalOpacity) {
		t.Fatalf("material-tinted default pair = %+v / %+v", light, dark)
	}
	if viewLight, viewDark := panelTheme(t, aDefault.ws, "term-1", cfg); viewLight != light || viewDark != dark {
		t.Fatalf("material default pane palette = %p/%p, want %p/%p", viewLight, viewDark, light, dark)
	}
}

func TestTerminalThemePairMaterialTint(t *testing.T) {
	cfg := config.Default()
	cfg.Terminal.Theme = "light:Rose Pine Dawn,dark:Rose Pine"
	app, a := start(t, cfg, nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, CanStartDrag: true, WindowMaterial: core.WindowMaterialMica}))
	app.Settle()
	light, dark := a.paletteSet().themes(a.ws.scope)
	if light == nil || dark == nil || light == dark ||
		light.Background != core.RGBA(0xfaf4ed, materialTerminalOpacity) ||
		dark.Background != core.RGBA(0x191724, materialTerminalOpacity) ||
		light.Foreground != core.RGB(0x575279) || dark.Foreground != core.RGB(0xe0def4) {
		t.Fatalf("material-tinted pair = %+v / %+v", light, dark)
	}
	if viewLight, viewDark := panelTheme(t, a.ws, "term-1", cfg); viewLight != light || viewDark != dark {
		t.Fatalf("material pair pane palette = %p/%p, want %p/%p", viewLight, viewDark, light, dark)
	}
}

func TestTerminalThemeCachedAcrossRebuildsAndMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.theme")
	themeFile := "background = #102030\nforeground = #a0b0c0\npalette = 1=#a1b1c1\n"
	if err := os.WriteFile(path, []byte(themeFile), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Terminal.Theme = path
	app, a := start(t, cfg)
	app.Settle()
	beforeLight, beforeDark := a.paletteSet().themes(a.ws.scope)
	if beforeLight == nil || beforeLight.Background != core.RGB(0x102030) || beforeDark != beforeLight {
		t.Fatalf("custom file theme = %+v / %+v", beforeLight, beforeDark)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	if !app.Exists("id:terminal-term-2") {
		t.Fatal("new tab did not mount after the theme file was removed")
	}
	afterLight, afterDark := a.paletteSet().themes(a.ws.scope)
	if afterLight != beforeLight || afterDark != beforeDark {
		t.Fatalf("rebuild changed cached palettes: %p/%p -> %p/%p", beforeLight, beforeDark, afterLight, afterDark)
	}
	// Rejecting a config reload whose theme file vanished keeps the last good
	// palette and never swaps only one half.
	a.Reload(cfg, nil)
	app.Settle()
	keptLight, keptDark := a.paletteSet().themes(a.ws.scope)
	if keptLight != beforeLight || keptDark != beforeDark {
		t.Fatalf("failed reload changed palettes: %p/%p -> %p/%p", beforeLight, beforeDark, keptLight, keptDark)
	}
}

func TestTerminalThemeInvalidRuntimeFallsBackToFullDefault(t *testing.T) {
	if _, err := resolveTerminalPalettes("No Such Theme"); err == nil {
		t.Fatal("invalid runtime theme resolved without error")
	}
	cfg := config.Default()
	cfg.Terminal.Theme = "No Such Theme"
	app, a := start(t, cfg, nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, CanStartDrag: true, WindowMaterial: core.WindowMaterialMica}))
	app.Settle()
	if !app.Exists("id:terminal-term-1") {
		t.Fatal("terminal did not mount with an invalid runtime theme")
	}
	light, dark := a.paletteSet().themes(a.ws.scope)
	if light == nil || dark == nil ||
		light.Background != core.RGBA(0xffffff, materialTerminalOpacity) || light.Foreground != core.RGB(0x333333) ||
		dark.Background != core.RGBA(0x1e1e1e, materialTerminalOpacity) || dark.Foreground != core.RGB(0xcccccc) {
		t.Fatalf("invalid runtime theme = %+v / %+v, want full VS Code default pair", light, dark)
	}
}

func TestTerminalThemeInvalidReloadKeepsLastGood(t *testing.T) {
	cfg := config.Default()
	cfg.Terminal.Theme = "Dracula"
	app, a := start(t, cfg)
	app.Settle()
	bad, err := config.ParseIn([]byte("[terminal]\ntheme = \"No Such Theme\"\n"), "config.toml", config.AppConfigDir())
	if err == nil {
		t.Fatal("invalid config parsed")
	}
	a.Reload(bad, err)
	app.Settle()
	if got := a.cfg.Get().Terminal.Theme; got != "Dracula" {
		t.Fatalf("reload kept theme %q, want Dracula", got)
	}
	if !app.Exists("id:terminal-term-1") {
		t.Fatal("terminal disappeared after invalid reload")
	}
	light, dark := a.paletteSet().themes(a.ws.scope)
	if light == nil || light.Background != core.RGB(0x282a36) || dark != light {
		t.Fatalf("theme after invalid reload = %+v / %+v, want Dracula", light, dark)
	}
}

func TestTerminalThemeInvalidStartupUsesDefaults(t *testing.T) {
	bad, err := config.ParseIn([]byte("[appearance]\ntheme = \"dark\"\n[terminal]\ntheme = \"No Such Theme\"\n"), "config.toml", config.AppConfigDir())
	if err == nil {
		t.Fatal("invalid startup config parsed")
	}
	app, a := start(t, bad)
	app.Settle()
	if !reflect.DeepEqual(a.cfgValue, config.Default()) || a.cfgValue.Terminal.Theme != "" || a.cfgValue.Appearance.Theme != "" {
		t.Fatalf("invalid startup config = %+v, want defaults", a.cfgValue)
	}
	if !app.Exists("id:terminal-term-1") {
		t.Fatal("terminal did not mount with invalid startup config")
	}
	if light, dark := panelTheme(t, a.ws, "term-1", bad); light != nil || dark != nil {
		t.Fatalf("startup invalid theme mounted %v/%v, want NSGo default pair", light, dark)
	}
}

func TestTerminalThemeConfigWatchReloadsOnGraph(t *testing.T) {
	cfg := config.Default()
	app, a := start(t, cfg)
	app.Settle()
	dir := a.configDir
	if dir == "" {
		t.Fatal("app has no config directory")
	}
	path := config.PathIn(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	watch := config.WatchIn(dir, 10*time.Millisecond, a.ReloadAsync)
	defer watch.Stop()
	body := "[terminal]\ntheme = \"Dracula\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	app.WaitUntil(3*time.Second, func() bool { return a.cfg.Get().Terminal.Theme == "Dracula" })
	app.Settle()
	light, dark := panelTheme(t, a.ws, "term-1", a.cfg.Get())
	if light == nil || dark != light || light.Background != core.RGB(0x282a36) {
		t.Fatalf("watch-reloaded pane palette = %+v / %+v, want Dracula", light, dark)
	}
}

func TestAppUsesInjectedConfigDirForThemes(t *testing.T) {
	// The AppDirs directory (from XDG_CONFIG_HOME) holds a different palette
	// under the same name; the injected directory must win.
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", t.TempDir())
	envThemes := filepath.Join(xdg, config.AppID, "themes")
	if err := os.MkdirAll(envThemes, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "background = #203040\nforeground = #a0b0c0\n"
	if err := os.WriteFile(filepath.Join(envThemes, "InjectedAppTheme"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	injected := t.TempDir()
	if err := os.MkdirAll(filepath.Join(injected, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	body = "background = #102030\nforeground = #a0b0c0\n"
	if err := os.WriteFile(filepath.Join(injected, "themes", "InjectedAppTheme"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Terminal.Theme = "InjectedAppTheme"
	a := NewWithConfigDir(cfg, injected)
	if a.configDir != injected {
		t.Fatalf("configDir = %q, want injected %q", a.configDir, injected)
	}
	if light := a.paletteSet().light; light == nil || light.Background != core.RGB(0x102030) {
		t.Fatalf("injected-dir palette = %+v, want #102030 from injected dir, not AppDirs dir", light)
	}

	// Reloads keep resolving against the injected dir.
	a.SetConfig(cfg)
	if light := a.paletteSet().light; light == nil || light.Background != core.RGB(0x102030) {
		t.Fatalf("palette after SetConfig = %+v, want injected #102030", light)
	}

	// New without injection falls back to the scope-free AppDirs directory.
	b := New(cfg)
	if b.configDir != config.AppConfigDir() {
		t.Fatalf("New configDir = %q, want AppConfigDir %q", b.configDir, config.AppConfigDir())
	}
	if light := b.paletteSet().light; light == nil || light.Background != core.RGB(0x203040) {
		t.Fatalf("fallback palette = %+v, want #203040 from AppDirs dir", light)
	}
}
