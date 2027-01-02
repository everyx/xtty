package app

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/dock"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
	xtlaunch "xtty/internal/launch"
	xtterm "xtty/internal/terminal"
)

// TestMain hands the main thread to the platform under nsgo test.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// start mounts the app with cfg at 1000 by 700 in a desktop environment, with
// opts added (a locale, say).
func start(t *testing.T, cfg config.Config, opts ...nsgotest.Option) (*nsgotest.App, *App) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(cfg)
	all := []nsgotest.Option{nsgotest.Size(1000, 700), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, CanStartDrag: true})}
	all = append(all, opts...)
	return nsgotest.Start(t, a.Root, all...), a
}

// startPrepared mounts the app in a desktop environment, running prepare on
// the first build before anything shows: a state that a later change cannot
// capture (see the tab shots) is built there instead.
func startPrepared(t *testing.T, cfg config.Config, prepare func(a *App, cx *core.Scope)) (*nsgotest.App, *App) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(cfg)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		if a.ws == nil {
			a.init(cx)
			if prepare != nil {
				prepare(a, cx)
			}
		}
		return a.windowView(cx, a.ws)
	}, nsgotest.Size(1000, 700), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, CanStartDrag: true}))
	return app, a
}

// quietConfig is the default config with a shell that never prints a prompt
// or OSC title, so tests driving a tab title by hand do not race the shell's
// startup output.
func quietConfig() config.Config {
	cfg := config.Default()
	cfg.Terminal.Shell = []string{"/bin/sh", "-c", "exec sleep 30"}
	return cfg
}

// startScrollTest mounts the app with a quiet shell and instant scroll
// reveals (ReduceMotion) for deterministic sidebar scroll tests.
func startScrollTest(t *testing.T) (*nsgotest.App, *App) {
	return start(t, quietConfig(), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, CanStartDrag: true, ReduceMotion: true}))
}

// startWithWindowsQuiet is startWithWindows with a quiet shell and instant
// reveals for two-window scroll tests.
func startWithWindowsQuiet(t *testing.T, cfg config.Config) (*nsgotest.App, *App) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(cfg)
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.SetAppScope(cx)
		cx.SetMainView(a.Root)
	}, nsgotest.Size(1000, 700), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, CanStartDrag: true, ReduceMotion: true}))
	return app, a
}

// addTabsUntilOverflow adds tabs until the tab scroll view's content exceeds
// its viewport by at least margin points.
func addTabsUntilOverflow(t *testing.T, app *nsgotest.App, a *App, margin core.Points) {
	t.Helper()
	for range 80 {
		sc := app.Find("id:tab-scroll")
		if sc != nil && sc.Content.Height >= sc.Frame.Size.Height+margin {
			return
		}
		a.ws.scope.Post(func() { a.addTab(a.ws, "") })
		app.Settle()
	}
	t.Fatalf("tab list did not overflow by %v points", margin)
}

// addTargetTabsUntilOverflow fills ws's tab list on surface until it
// overflows by margin points.
func addTargetTabsUntilOverflow(t *testing.T, app *nsgotest.App, a *App, s *nsgotest.Surface, ws *Workspace, margin core.Points) {
	t.Helper()
	for range 80 {
		sc := s.Find("id:tab-scroll")
		if sc != nil && sc.Content.Height >= sc.Frame.Size.Height+margin {
			return
		}
		ws.scope.Post(func() { a.addTab(ws, "") })
		app.Settle()
	}
	t.Fatalf("target tab list did not overflow by %v points", margin)
}

// assertTabRowVisible checks key's row lies wholly inside the tab viewport.
func assertTabRowVisible(t *testing.T, app *nsgotest.App, key string) {
	t.Helper()
	list := app.Find("id:tab-list").WindowFrame()
	row := app.Find("id:tab-" + key).WindowFrame()
	if row.Origin.Y < list.Origin.Y-0.5 || row.Origin.Y+row.Size.Height > list.Origin.Y+list.Size.Height+0.5 {
		t.Fatalf("tab %s row %v is not wholly inside viewport %v", key, row, list)
	}
}

// tabIndex returns key's index in tabs, or -1.
func tabIndex(tabs []*Tab, key string) int {
	for i, t := range tabs {
		if t.key == key {
			return i
		}
	}
	return -1
}

// startWithWindows mounts the app as nsgo.Run does, with a Linux desktop
// environment that opens real second windows for multi-window tests.
func startWithWindows(t *testing.T, cfg config.Config) (*nsgotest.App, *App) {
	t.Helper()
	return startWithWindowsLaunch(t, cfg, nil)
}

// startWithWindowsLaunch starts like startWithWindows, applying an initial
// launch request before the main view mounts when req is non-nil.
func startWithWindowsLaunch(t *testing.T, cfg config.Config, req *xtlaunch.Request) (*nsgotest.App, *App) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(cfg)
	if req != nil {
		a.SetInitialLaunch(*req)
	}
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.SetAppScope(cx)
		cx.SetMainView(a.Root)
	}, nsgotest.Size(1000, 700), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, CanStartDrag: true}))
	return app, a
}

// shotDir is where UI screenshots go, one PNG per captured state.
const shotDir = "/tmp/opencode/xtty-shots"

// shot saves the app's pixels as name.png under shotDir. Headless runs have no
// pixels, so it does nothing there: run with NSGO_TEST_TARGET=linux under a
// display (xvfb-run) to capture them. A capture can come out all black while
// the surface redraws, so it retries a few times.
func shot(t *testing.T, app *nsgotest.App, name string) {
	t.Helper()
	if nsgotest.Target() == "" {
		return
	}
	var data []byte
	for try := 0; try < 20; try++ {
		data = app.CapturePNG()
		if !blank(data) {
			break
		}
		time.Sleep(100 * time.Millisecond)
		app.Settle()
	}
	if blank(data) {
		t.Fatalf("screenshot %s stayed blank", name)
	}
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Fatalf("make screenshot directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(shotDir, name+".png"), data, 0o644); err != nil {
		t.Fatalf("write screenshot %s: %v", name, err)
	}
}

// blank reports whether png is one solid black frame, what a capture of a
// surface mid-redraw is.
func blank(data []byte) bool {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return true
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != 0 || g != 0 || bl != 0 {
				return false
			}
		}
	}
	return true
}

// TestRootShowsATerminal mounts the app and checks the dock shows the first
// terminal's tab.
func TestRootShowsATerminal(t *testing.T) {
	app, _ := start(t, config.Default())
	if !app.Exists("label:term-1") {
		t.Fatal("the first terminal's tab is not shown")
	}
}

// TestTerminalFillsMainArea checks the terminal is the main area's content,
// not a narrow dock beside it, and that the default left tab bar sits to its
// left with the terminals stacked vertically.
func TestTerminalFillsMainArea(t *testing.T) {
	app, a := start(t, config.Default())
	term := app.Find("id:terminal-term-1").WindowFrame()
	if term.Size.Width < 700 || term.Size.Height < 600 {
		t.Fatalf("the terminal does not fill the main area: %v", term)
	}
	tab := app.Find("id:tab-term-1").WindowFrame()
	if tab.Origin.X+tab.Size.Width > term.Origin.X {
		t.Fatalf("the left tab bar is not left of the terminal: tab %v, terminal %v", tab, term)
	}
	shot(t, app, "default-left-one-tab")
	// A second tab goes under the first, not beside it: the bar is vertical.
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	first := app.Find("id:tab-term-1").WindowFrame()
	second := app.Find("id:tab-term-2").WindowFrame()
	if second.Origin.Y <= first.Origin.Y || second.Origin.X != first.Origin.X {
		t.Fatalf("left tabs are not stacked vertically: first %v, second %v", first, second)
	}
}

// TestSplitKeepsTerminalInMainArea checks a split puts a second terminal
// beside the first, still in the center, and not in a dock.
func TestSplitKeepsTerminalInMainArea(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	first := app.Find("id:terminal-term-1").WindowFrame()
	second := app.Find("id:terminal-term-2").WindowFrame()
	if first.Size.Width < 200 || second.Size.Width < 200 || first.Size.Height < 600 || second.Size.Height < 600 {
		t.Fatalf("split terminals do not fill the main area: first %v, second %v", first, second)
	}
	if second.Origin.X <= first.Origin.X {
		t.Fatalf("the split is not to the right: first %v, second %v", first, second)
	}
}

// TestTabActiveStyleAndClose checks the selected tab carries the active
// style, an unselected one does not and takes a hover, and a tab closes.
func TestTabActiveStyleAndClose(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()

	if app.Find("role:tab term-1").Props.Selected {
		t.Fatal("the first tab is selected after a second one opened")
	}
	second := app.Find("id:tab-term-2")
	if !app.Find("role:tab term-2").Props.Selected {
		t.Fatal("the new tab is not selected")
	}
	if second.Style.Background == 0 {
		t.Fatal("the selected tab has no active background")
	}
	if app.Find("id:tab-term-1").Style.Background != 0 {
		t.Fatal("the unselected tab has the active background")
	}
	// The close button is on the selected tab, and on an unselected one only
	// under the pointer.
	if !app.Enabled("id:tab-close-term-2") {
		t.Fatal("the selected tab cannot close")
	}
	if app.Enabled("id:tab-close-term-1") {
		t.Fatal("the unselected tab's close button is live at rest")
	}

	before := app.Find("id:tab-term-1").Style.Background
	app.Hover("id:tab-term-1")
	if after := app.Find("id:tab-term-1").Style.Background; after == before {
		t.Fatal("the unselected tab has no hover style")
	}
	if !app.Enabled("id:tab-close-term-1") {
		t.Fatal("the hovered tab's close button is not live")
	}

	// Without shell integration a terminal counts as running, so the close
	// asks first and the tab stays. A real window shows a native alert then,
	// which headless tests only: the target run (with a shell sending OSC 133)
	// takes the prompt path below.
	if nsgotest.Target() == "" {
		if ts, ok := a.Terminal("term-2"); ok {
			ts.SetAtPrompt(false)
		}
		app.Press("id:tab-close-term-2")
		if !app.Exists("id:tab-term-2") {
			t.Fatal("the tab closed without asking while its program counts as running")
		}
	}
	// At a prompt (what an OSC 133 mark reports) it closes without asking.
	if ts, ok := a.Terminal("term-2"); ok {
		ts.SetAtPrompt(true)
	}
	app.Press("id:tab-close-term-2")
	if app.Exists("id:tab-term-2") {
		t.Fatal("the closed tab is still shown")
	}
	if !app.Find("role:tab term-1").Props.Selected {
		t.Fatal("the remaining tab is not selected after the close")
	}
	// Closing the last tab closes the window, so it offers its close button too.
	if !app.Enabled("id:tab-close-term-1") {
		t.Fatal("the last tab offers no close button")
	}
}

// tabItems returns the global tab bar's tab items, the views with the tab
// role named after a tab, not the hidden per-group bars.
func tabItems(app *nsgotest.App) []*nsgotest.View {
	var out []*nsgotest.View
	for _, v := range app.Query("role:tab") {
		if strings.HasPrefix(v.Props.TestID, "tab-") {
			out = append(out, v)
		}
	}
	return out
}

// TestOneGlobalTabBar checks the window has a single tab bar with one item
// per tab, which a split does not repeat.
func TestOneGlobalTabBar(t *testing.T) {
	app, a := start(t, config.Default())
	if n := len(tabItems(app)); n != 1 {
		t.Fatalf("one tab shows %d tab items, want 1", n)
	}
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	if n := len(tabItems(app)); n != 1 {
		t.Fatalf("a split shows %d tab items, want 1 (one global tab bar)", n)
	}
	if !app.Exists("id:terminal-term-1") || !app.Exists("id:terminal-term-2") {
		t.Fatal("the split panes are not both shown")
	}
}

// TestSwitchingTabsShowsOnlyTheActive checks a tab switch shows the active
// tab's split tree only: the others build no terminal view at all, so their
// programs keep running unmounted until their tab is shown again.
func TestSwitchingTabsShowsOnlyTheActive(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	if f := app.Find("id:terminal-term-2").WindowFrame(); f.Size.Width < 700 || f.Size.Height < 600 {
		t.Fatalf("the active tab's terminal is not laid out at the tab's size: %v", f)
	}
	if app.Exists("id:terminal-term-1") {
		t.Fatal("the inactive tab still builds its terminal view")
	}
	app.Press("id:tab-term-1")
	app.Settle()
	if f := app.Find("id:terminal-term-1").WindowFrame(); f.Size.Width < 700 || f.Size.Height < 600 {
		t.Fatalf("the first tab's terminal is not laid out at the tab's size after switching back: %v", f)
	}
	if app.Exists("id:terminal-term-2") {
		t.Fatal("the second tab still builds its terminal view after switching away")
	}
}

// TestNewTabButton checks the + opens a tab at once, with no menu in
// between.
func TestNewTabButton(t *testing.T) {
	app, _ := start(t, config.Default())
	app.Press("id:new-tab")
	app.Settle()
	if n := len(tabItems(app)); n != 2 {
		t.Fatalf("the + button made %d tabs, want 2", n)
	}
	if !app.Exists("id:terminal-term-2") {
		t.Fatal("the new tab's terminal is not shown")
	}
}

// tabTexts returns the text of every view under v, depth first.
func tabTexts(v *nsgotest.View) []string {
	var out []string
	if v.Text != "" {
		out = append(out, v.Text)
	}
	for _, c := range v.Children {
		out = append(out, tabTexts(c)...)
	}
	return out
}

// TestTabTitleStartsFromTheDirectory checks a tab's first frame names its
// directory (~ for the home directory), not the panel's key: the shell has
// not sent a title or OSC 7 yet.
func TestTabTitleStartsFromTheDirectory(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	app, _ := start(t, config.Default())
	texts := tabTexts(app.Find("id:tab-term-1"))
	for _, s := range texts {
		if s == "term-1" {
			t.Fatalf("the first frame shows the panel key: %q", texts)
		}
	}
	want := "~"
	if home == "/" {
		want = "/"
	}
	found := false
	for _, s := range texts {
		if s == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("the tab does not show %q: %q", want, texts)
	}
}

// TestTabTitleUpdates checks the tab follows the program's title and
// directory as they change after the tab was built, instead of keeping the
// name it started with.
func TestTabTitleUpdates(t *testing.T) {
	app, a := start(t, config.Default())
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	ts.Term().Feed([]byte("\x1b]2;my project\a"))
	app.WaitUntil(2*time.Second, func() bool {
		for _, s := range tabTexts(app.Find("id:tab-term-1")) {
			if s == "my project" {
				return true
			}
		}
		return false
	})
	ts.Term().Feed([]byte("\x1b]7;file:///home/everyx/somewhere\a"))
	app.WaitUntil(2*time.Second, func() bool { return ts.Dir() == "/home/everyx/somewhere" })
	// An explicit title still wins over the directory.
	for _, s := range tabTexts(app.Find("id:tab-term-1")) {
		if s == "somewhere" {
			t.Fatalf("the tab switched to the directory over its title: %q", tabTexts(app.Find("id:tab-term-1")))
		}
	}
}

// TestTabTitleTooltip checks a trimmed title shows its whole text in a tip
// on hover, and a title that fits shows none.
func TestTabTitleTooltip(t *testing.T) {
	app, a := start(t, config.Default())
	// The tip mounts in the overlay layer, outside the workspace subtree,
	// so count over the whole model dump.
	count := func(want string) int { return strings.Count(app.Dump(), want) }
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	// A title that fits: hovering shows no tip with it again.
	app.Hover("id:tab-term-1")
	app.Advance(time.Second)
	app.Settle()
	if n := count("~"); n != 1 {
		t.Fatalf("short title appears %d times, want 1 (no tip)", n)
	}
	// A title too long for the row: hovering tips the whole of it.
	long := "a very long tab title that will not fit the tab bar at all"
	ts.Term().Feed([]byte("\x1b]2;" + long + "\a"))
	app.WaitUntil(2*time.Second, func() bool { return ts.Title() == long })
	app.Settle()
	app.Hover("id:tab-term-1")
	app.Advance(time.Second)
	app.Settle()
	if n := count(long); n != 2 {
		t.Fatalf("long title appears %d times (tab + tip), want 2", n)
	}
}

// tabTitleViewIn returns the tab row's title view, or nil while the row is
// not mounted, so polling predicates retry instead of failing the test.
func tabTitleViewIn(app *nsgotest.App, key string) *nsgotest.View {
	rows := app.Query("id:tab-" + key)
	if len(rows) != 1 {
		return nil
	}
	for _, c := range rows[0].Children {
		if c.Kind == nsgotest.KindText {
			return c
		}
	}
	return nil
}

// tabTitleView returns the tab row's title view: its direct text child.
func tabTitleView(t *testing.T, app *nsgotest.App, key string) *nsgotest.View {
	t.Helper()
	title := tabTitleViewIn(app, key)
	if title == nil {
		t.Fatalf("tab %s has no direct text child", key)
	}
	return title
}

// viewMask returns the resolved mask of v, nil when it has none.
func viewMask(v *nsgotest.View) *core.GradientPaint {
	if v.Style.Effects == nil {
		return nil
	}
	return v.Style.Effects.Mask
}

// nearScalar reports whether a and b agree within rounding.
func nearScalar(a, b float32) bool {
	d := a - b
	return d <= 1e-4 && d >= -1e-4
}

// checkTitleFade asserts an overflowing title's mask fades over its last 1em
// from the overflow edge, which is the left edge under RTL, and clears the
// 28pt close-button reservation when closeShown is true.
func checkTitleFade(t *testing.T, title *nsgotest.View, rtl, closeShown bool) {
	t.Helper()
	mask := viewMask(title)
	if mask == nil {
		t.Fatal("overflowing title has no mask")
	}
	if mask.Kind != core.GradientLinear {
		t.Fatalf("mask kind = %v, want linear", mask.Kind)
	}
	x0, x1 := float32(0), float32(1)
	if rtl {
		x0, x1 = 1, 0
	}
	if !nearScalar(mask.X0, x0) || !nearScalar(mask.Y0, 0.5) ||
		!nearScalar(mask.X1, x1) || !nearScalar(mask.Y1, 0.5) {
		t.Fatalf("mask line = (%v,%v)-(%v,%v), want (%v,0.5)-(%v,0.5)",
			mask.X0, mask.Y0, mask.X1, mask.Y1, x0, x1)
	}
	// 1em at the 13pt tab title size, spelled out as the agreed spec.
	const fadeSpan = 13
	const closeReserve = 28
	w := float32(title.Frame.Size.Width)
	visible := w
	if closeShown {
		visible -= closeReserve
	}
	if w <= fadeSpan || visible <= fadeSpan {
		t.Fatalf("title width = %v, visible width = %v, want both > %v", w, visible, fadeSpan)
	}
	if len(mask.Stops) < 2 {
		t.Fatalf("mask has %d stops, want at least 2", len(mask.Stops))
	}
	checkWhite := func(c core.Color, wantAlpha float64) {
		t.Helper()
		r, g, b, a := c.Components()
		if !nearScalar(float32(r), 1) || !nearScalar(float32(g), 1) ||
			!nearScalar(float32(b), 1) || !nearScalar(float32(a), float32(wantAlpha)) {
			t.Fatalf("stop color rgba = (%v,%v,%v,%v), want white with alpha %v", r, g, b, a, wantAlpha)
		}
	}
	// NSGo's resolved paint pads an opaque stop at 0 before the fade starts,
	// so check the opaque stop at the fade start rather than the first stop.
	start := (visible - fadeSpan) / w
	clear := visible / w
	fadeStart, cleared := false, false
	for _, s := range mask.Stops {
		if nearScalar(s.Offset, start) {
			checkWhite(s.Color, 1)
			fadeStart = true
		}
		if nearScalar(s.Offset, clear) {
			r, g, b, a := s.Color.Components()
			if nearScalar(float32(r), 1) && nearScalar(float32(g), 1) &&
				nearScalar(float32(b), 1) && nearScalar(float32(a), 0) {
				cleared = true
			}
		}
		if s.Offset > clear+1e-4 {
			if _, _, _, a := s.Color.Components(); a > 1e-4 {
				t.Fatalf("stop at offset %v has alpha %v after clear %v", s.Offset, a, clear)
			}
		}
	}
	if !fadeStart {
		t.Fatalf("mask has no opaque white stop at fade start %v: %+v", start, mask.Stops)
	}
	if !cleared {
		t.Fatalf("mask has no clear white stop at visible edge %v: %+v", clear, mask.Stops)
	}
	last := mask.Stops[len(mask.Stops)-1]
	if !nearScalar(last.Offset, 1) {
		t.Fatalf("last stop offset = %v, want 1", last.Offset)
	}
	checkWhite(last.Color, 0)
	prev := float64(1)
	for i, s := range mask.Stops {
		_, _, _, a := s.Color.Components()
		if a > prev+1e-4 {
			t.Fatalf("stop %d alpha %v rises above previous %v", i, a, prev)
		}
		prev = a
	}
}

// TestTabTitleFade checks a fitting title stays whole, an overflowing one
// clips and fades its right edge, its full text stays in the model and tip,
// and the fade clears when the title fits again.
func TestTabTitleFade(t *testing.T) {
	app, a := start(t, config.Default())
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	row := app.Find("id:tab-term-1")
	title := tabTitleView(t, app, "term-1")
	if title.MaxLines != 1 {
		t.Fatalf("title MaxLines = %d, want 1", title.MaxLines)
	}
	if title.Ellipsize != core.EllipsizeClip {
		t.Fatalf("title Ellipsize = %v, want clip", title.Ellipsize)
	}
	if viewMask(title) != nil || viewMask(row) != nil {
		t.Fatal("a fitting title has a mask")
	}

	long := "a very long tab title that will not fit the tab bar at all"
	ts.Term().Feed([]byte("\x1b]2;" + long + "\a"))
	app.WaitUntil(2*time.Second, func() bool {
		v := tabTitleViewIn(app, "term-1")
		return v != nil && viewMask(v) != nil
	})
	title = tabTitleView(t, app, "term-1")
	row = app.Find("id:tab-term-1")
	if title.Ellipsize != core.EllipsizeClip {
		t.Fatalf("overflowing title Ellipsize = %v, want clip", title.Ellipsize)
	}
	if viewMask(row) != nil {
		t.Fatal("the tab row itself is masked, want only the title")
	}
	checkTitleFade(t, title, false, true)
	if title.Text != long {
		t.Fatalf("title text = %q, want the full title", title.Text)
	}
	app.Hover("id:tab-term-1")
	app.Advance(time.Second)
	app.Settle()
	if n := strings.Count(app.Dump(), long); n != 2 {
		t.Fatalf("full title appears %d times (tab + tip), want 2", n)
	}

	ts.Term().Feed([]byte("\x1b]2;~\a"))
	app.WaitUntil(2*time.Second, func() bool {
		v := tabTitleViewIn(app, "term-1")
		return v != nil && v.Text == "~" && viewMask(v) == nil
	})
}

// TestTabTitleFadeRTL checks the fade mirrors to the left edge under an RTL
// layout, using NSGo's bidi pseudo-locale.
func TestTabTitleFadeRTL(t *testing.T) {
	app, a := start(t, config.Default(), nsgotest.Locale("ar-XB"))
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	long := "a very long tab title that will not fit the tab bar at all"
	ts.Term().Feed([]byte("\x1b]2;" + long + "\a"))
	app.WaitUntil(2*time.Second, func() bool {
		v := tabTitleViewIn(app, "term-1")
		return v != nil && viewMask(v) != nil
	})
	title := tabTitleView(t, app, "term-1")
	if title.Ellipsize != core.EllipsizeClip {
		t.Fatalf("overflowing title Ellipsize = %v, want clip", title.Ellipsize)
	}
	if viewMask(app.Find("id:tab-term-1")) != nil {
		t.Fatal("the tab row itself is masked, want only the title")
	}
	checkTitleFade(t, title, true, true)
}

// setBoundaryTabTitle feeds key a title whose measured width in the
// inactive 13pt font sits between width-28 and width: it fits the whole tab
// but overflows once the 28pt close-button reservation is taken away.
func setBoundaryTabTitle(t *testing.T, app *nsgotest.App, a *App, key string, width core.Points) string {
	t.Helper()
	ts, ok := a.Terminal(key)
	if !ok || ts.Term() == nil {
		t.Fatalf("no terminal for %s", key)
	}
	var name string
	a.ws.scope.Post(func() {
		font := core.Font{Size: 13}
		for n := 1; n < 1000; n++ {
			cand := strings.Repeat("a", n)
			mw := core.Points(a.ws.scope.MeasureText(cand, font).Width)
			if mw > width-28 && mw <= width {
				name = cand
				return
			}
		}
	})
	app.Settle()
	if name == "" {
		t.Fatalf("no title width fits in (%v, %v]", width-28, width)
	}
	ts.Term().Feed([]byte("\x1b]2;" + name + "\a"))
	app.WaitUntil(2*time.Second, func() bool {
		v := tabTitleViewIn(app, key)
		return v != nil && v.Text == name
	})
	app.Settle()
	return name
}

// assertCloseOverlayFrame checks the close button sits 8pt in from the
// physical trailing edge (the left edge under RTL), 6pt below the row's top,
// and stays 24pt square.
func assertCloseOverlayFrame(t *testing.T, app *nsgotest.App, key string, rtl bool) {
	t.Helper()
	tab := app.Find("id:tab-" + key).WindowFrame()
	btn := app.Find("id:tab-close-" + key).WindowFrame()
	wantX := tab.Origin.X + tab.Size.Width - 8 - 24
	if rtl {
		wantX = tab.Origin.X + 8
	}
	if diff(btn.Origin.X, wantX) > 1 || diff(btn.Origin.Y, tab.Origin.Y+6) > 1 ||
		diff(btn.Size.Width, 24) > 0.5 || diff(btn.Size.Height, 24) > 0.5 {
		t.Fatalf("close overlay frame = %v, want x=%v y=%v 24x24 (tab %v)", btn, wantX, tab.Origin.Y+6, tab)
	}
}

// TestTabTitleFadeInactiveUsesWholeTab checks an inactive tab's title uses
// the full tab width, and hover/selection only masks away the close
// button's room without reflowing the title.
func TestTabTitleFadeInactiveUsesWholeTab(t *testing.T) {
	app, a := start(t, quietConfig())
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	rest := tabTitleView(t, app, "term-1")
	width := rest.Frame.Size.Width
	tab := app.Find("id:tab-term-1").WindowFrame()
	if width != tab.Size.Width-16 {
		t.Fatalf("inactive title width = %v, want tab width %v minus 16pt padding", width, tab.Size.Width)
	}
	name := setBoundaryTabTitle(t, app, a, "term-1", width)
	title := tabTitleView(t, app, "term-1")
	if title.Frame.Size.Width != width {
		t.Fatalf("inactive title frame width = %v, want %v", title.Frame.Size.Width, width)
	}
	if viewMask(title) != nil {
		t.Fatal("an inactive title fitting the whole tab has a mask")
	}
	if app.Enabled("id:tab-close-term-1") {
		t.Fatal("the inactive tab's close button is live at rest")
	}

	// Hovering shows the close button; the boundary title now overflows its
	// narrower visible width, so it fades and tips without changing layout.
	app.Hover("id:tab-term-1")
	app.Advance(time.Second)
	app.Settle()
	title = tabTitleView(t, app, "term-1")
	if title.Frame.Size.Width != width {
		t.Fatalf("hover changed the title frame width from %v to %v", width, title.Frame.Size.Width)
	}
	checkTitleFade(t, title, false, true)
	if !app.Enabled("id:tab-close-term-1") {
		t.Fatal("the hovered tab's close button is not live")
	}
	if n := strings.Count(app.Dump(), name); n != 2 {
		t.Fatalf("boundary title appears %d times on hover (tab + tip), want 2", n)
	}

	// Selecting keeps the close reservation and the title at the same width.
	app.Press("id:tab-term-1")
	app.Settle()
	if !app.Find("role:tab term-1").Props.Selected {
		t.Fatal("term-1 is not selected")
	}
	title = tabTitleView(t, app, "term-1")
	if title.Frame.Size.Width != width {
		t.Fatalf("selection changed the title frame width from %v to %v", width, title.Frame.Size.Width)
	}
	checkTitleFade(t, title, false, true)

	// Selecting the sibling and moving the pointer there clears the mask:
	// the boundary title fits the whole tab again.
	app.Press("id:tab-term-2")
	app.Settle()
	app.Hover("id:tab-term-2")
	app.Advance(time.Second)
	app.Settle()
	title = tabTitleView(t, app, "term-1")
	if viewMask(title) != nil {
		t.Fatal("the inactive title still has a mask after hover and selection leave")
	}
	if app.Enabled("id:tab-close-term-1") {
		t.Fatal("the inactive tab's close button is live after hover leaves")
	}
}

// TestTabTitleFadeInactiveUsesWholeTabRTL checks the same full-width title
// and mirrored close overlay under an RTL layout.
func TestTabTitleFadeInactiveUsesWholeTabRTL(t *testing.T) {
	app, a := start(t, quietConfig(), nsgotest.Locale("ar-XB"))
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	rest := tabTitleView(t, app, "term-1")
	width := rest.Frame.Size.Width
	_ = setBoundaryTabTitle(t, app, a, "term-1", width)
	title := tabTitleView(t, app, "term-1")
	if title.Frame.Size.Width != width || viewMask(title) != nil {
		t.Fatalf("inactive RTL title frame width = %v (want %v), mask = %v (want nil)",
			title.Frame.Size.Width, width, viewMask(title))
	}
	assertCloseOverlayFrame(t, app, "term-1", true)

	// Hovering the inactive tab shows the mirrored close overlay and fades
	// the title's physical left edge without changing the title frame.
	app.Hover("id:tab-term-1")
	app.Advance(time.Second)
	app.Settle()
	title = tabTitleView(t, app, "term-1")
	if title.Frame.Size.Width != width {
		t.Fatalf("RTL hover changed title frame width from %v to %v", width, title.Frame.Size.Width)
	}
	checkTitleFade(t, title, true, true)
	assertCloseOverlayFrame(t, app, "term-1", true)

	// Leaving the hover clears the mask.
	app.Hover("id:tab-term-2")
	app.Settle()
	if viewMask(tabTitleView(t, app, "term-1")) != nil {
		t.Fatal("inactive RTL title still has a mask after hover leaves")
	}

	// The mirrored close slot is at the physical left; pressing it while the
	// inactive close is hidden must fall through to the tab and select it.
	app.PressAt("id:tab-term-1", core.Point{X: 20, Y: 18})
	app.Settle()
	if a.ws.active.Get() != "term-1" {
		t.Fatalf("active after RTL hidden-strip press = %q, want term-1", a.ws.active.Get())
	}
}

// TestTabCloseOverlayHitArea checks the trailing close slot selects an
// inactive tab while hidden, and no longer steals the tab once the close
// button is shown and hovered.
func TestTabCloseOverlayHitArea(t *testing.T) {
	app, a := start(t, quietConfig())
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	tab := app.Find("id:tab-term-1").WindowFrame()
	point := core.Point{X: tab.Size.Width - 20, Y: 18}
	assertCloseOverlayFrame(t, app, "term-1", false)
	if app.Enabled("id:tab-close-term-1") {
		t.Fatal("inactive tab close is live at rest")
	}

	// No hover first: the hidden overlay lets the press reach the tab.
	app.PressAt("id:tab-term-1", point)
	app.Settle()
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after hidden-strip press = %q, want term-1", got)
	}
	if len(tabItems(app)) != 2 {
		t.Fatalf("hidden-strip press closed a tab: %d tabs remain", len(tabItems(app)))
	}

	// Hover the shown button and press the same spot: it closes the tab.
	app.HoverAt("id:tab-term-1", point)
	app.Advance(time.Second)
	app.Settle()
	if !app.Enabled("id:tab-close-term-1") {
		t.Fatal("hovered close button is not live")
	}
	markAtPrompt(t, a, "term-1")
	app.PressAt("id:tab-term-1", point)
	app.Settle()
	if app.Exists("id:tab-term-1") {
		t.Fatal("press on the shown close button did not close the tab")
	}
	if len(tabItems(app)) != 1 {
		t.Fatalf("tabs after close = %d, want 1", len(tabItems(app)))
	}
}

// TestTabTitleFadeDuringDrag checks dragging one tab hides a selected
// sibling's close button and widens the title mask back to the full tab,
// without changing the button's Disabled condition.
func TestTabTitleFadeDuringDrag(t *testing.T) {
	app, a := start(t, quietConfig())
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	ts, ok := a.Terminal("term-2")
	if !ok || ts.Term() == nil {
		t.Fatal("no terminal for term-2")
	}
	long := "a very long tab title that will not fit the tab bar at all"
	ts.Term().Feed([]byte("\x1b]2;" + long + "\a"))
	app.WaitUntil(2*time.Second, func() bool {
		v := tabTitleViewIn(app, "term-2")
		return v != nil && viewMask(v) != nil
	})
	checkTitleFade(t, tabTitleView(t, app, "term-2"), false, true)

	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-2", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	if d == nil {
		t.Fatal("dragging term-1 did not start a value drag")
	}
	app.Advance(time.Second)
	app.Settle()
	title := tabTitleView(t, app, "term-2")
	checkTitleFade(t, title, false, false)
	wrap := app.Find("id:tab-close-term-2").Parent
	if wrap == nil || wrap.Style.Opacity != 0 {
		t.Fatalf("selected sibling's close wrapper opacity = %v, want 0 during drag", wrap)
	}
	if !app.Enabled("id:tab-close-term-2") {
		t.Fatal("Disable condition changed during drag; should stay enabled for the selected tab")
	}
	d.Cancel()
	app.Settle()
	assertNoDragState(t, a)
	checkTitleFade(t, tabTitleView(t, app, "term-2"), false, true)
}

// TestTabListScrollsWhenOverflowing checks the middle tab list scrolls only
// when tabs exceed its viewport, keeps the overlay indicator and configures
// the 24pt (two thirds of a tab row) dynamic edge fade.
func TestTabListScrollsWhenOverflowing(t *testing.T) {
	app, a := startScrollTest(t)
	scroll := func() *nsgotest.View { return app.Find("id:tab-scroll") }
	sc := scroll()
	if sc.Kind != nsgotest.KindScroll {
		t.Fatalf("inner tab view kind = %v, want scroll", sc.Kind)
	}
	if tabScrollFade != 24 {
		t.Fatalf("tabScrollFade = %v, want 24 (two thirds of tabRowHeight)", tabScrollFade)
	}
	if got := sc.Scroll.Behavior.FadingEdge; got != core.FadingEdgeBoth(24) {
		t.Fatalf("tab scroll FadingEdge = %+v, want {24 24}", got)
	}
	if sc.Scroll.HideIndicator {
		t.Fatal("tab scroll hides the NSGo indicator")
	}
	list := app.Find("id:tab-list").WindowFrame()
	controls := app.Find("id:tab-bar-controls").WindowFrame()
	footer := app.Find("id:tab-bar-footer").WindowFrame()
	if diff(sc.Frame.Size.Height, list.Size.Height) > 1 {
		t.Fatalf("scroll viewport height = %v, want tab-list %v", sc.Frame.Size.Height, list.Size.Height)
	}
	// Fitting content cannot scroll.
	app.Wheel("id:tab-list", core.Point{Y: -120}, core.Modifiers{})
	app.Settle()
	if got := scroll().Offset.Y; got != 0 {
		t.Fatalf("fitting tab list wheel offset = %v, want 0", got)
	}

	addTabsUntilOverflow(t, app, a, 160)
	sc = scroll()
	if sc.Content.Height <= sc.Frame.Size.Height {
		t.Fatalf("overflow content height = %v, viewport = %v", sc.Content.Height, sc.Frame.Size.Height)
	}
	app.ScrollTo("id:tab-scroll", core.Point{Y: 0})
	app.Settle()
	firstKey := a.ws.tabs.Get()[0].key
	firstBefore := app.Find("id:tab-" + firstKey).WindowFrame().Origin.Y
	app.Wheel("id:tab-list", core.Point{Y: -100}, core.Modifiers{})
	app.Settle()
	off := scroll().Offset.Y
	if off <= 0 {
		t.Fatalf("overflowing tab list wheel offset = %v, want > 0", off)
	}
	firstAfter := app.Find("id:tab-" + firstKey).WindowFrame().Origin.Y
	if d := diff(firstBefore-firstAfter, off); d > 1 {
		t.Fatalf("row moved by %v, scroll offset by %v", firstBefore-firstAfter, off)
	}
	if got := app.Find("id:tab-bar-controls").WindowFrame(); got != controls {
		t.Fatalf("controls moved during scroll: %v, want %v", got, controls)
	}
	if got := app.Find("id:tab-bar-footer").WindowFrame(); got != footer {
		t.Fatalf("footer moved during scroll: %v, want %v", got, footer)
	}
	app.ScrollTo("id:tab-scroll", core.Point{Y: 0})
	app.Settle()
	if got := scroll().Offset.Y; got != 0 {
		t.Fatalf("offset after ScrollTo(0) = %v, want 0", got)
	}
}

// TestTabSelectionRevealsOffscreenTab checks selecting and newly inserting a
// tab scrolls the viewport just enough to show it, and already visible tabs
// do not move the list.
func TestTabSelectionRevealsOffscreenTab(t *testing.T) {
	app, a := startScrollTest(t)
	addTabsUntilOverflow(t, app, a, 160)
	tabs := a.ws.tabs.Get()
	scroll := func() *nsgotest.View { return app.Find("id:tab-scroll") }

	app.ScrollTo("id:tab-scroll", core.Point{Y: 0})
	app.Settle()
	last := tabs[len(tabs)-1]
	a.ws.scope.Post(func() { a.ws.selectTab(last) })
	app.Settle()
	sc := scroll()
	maxScroll := sc.Content.Height - sc.Frame.Size.Height
	if d := diff(sc.Offset.Y, maxScroll); d > 1 {
		t.Fatalf("offset selecting last tab = %v, want %v", sc.Offset.Y, maxScroll)
	}
	assertTabRowVisible(t, app, last.key)

	first := tabs[0]
	a.ws.scope.Post(func() { a.ws.selectTab(first) })
	app.Settle()
	if got := scroll().Offset.Y; got != 0 {
		t.Fatalf("offset selecting first tab = %v, want 0", got)
	}
	assertTabRowVisible(t, app, first.key)

	// A visible tab's activation leaves the offset alone.
	app.ScrollTo("id:tab-scroll", core.Point{Y: 40})
	app.Settle()
	second := tabs[1]
	a.ws.scope.Post(func() { a.ws.selectTab(second) })
	app.Settle()
	if got := scroll().Offset.Y; got != 40 {
		t.Fatalf("offset selecting visible tab = %v, want 40", got)
	}

	// Inserting after the active first tab while scrolled far down reveals
	// the new row (now the active tab) instead of staying at the bottom.
	app.ScrollTo("id:tab-scroll", core.Point{Y: 0})
	app.Settle()
	a.ws.scope.Post(func() { a.ws.selectTab(first) })
	app.Settle()
	app.ScrollTo("id:tab-scroll", core.Point{Y: maxScroll})
	app.Settle()
	a.ws.scope.Post(func() { a.newTabAfterActive(a.ws) })
	app.Settle()
	inserted := a.ws.activeTab()
	if inserted == nil || inserted == first {
		t.Fatal("no new active tab after newTabAfterActive")
	}
	if idx := tabIndex(a.ws.tabs.Get(), inserted.key); idx != 1 {
		t.Fatalf("new tab index = %d, want 1 after the active first tab", idx)
	}
	assertTabRowVisible(t, app, inserted.key)
}

// TestTabListGeometryWithoutBuiltRows pins the fixed-pitch geometry helpers
// used for lazy/unbuilt rows and verifies reveal works with an empty
// tabBounds map.
func TestTabListGeometryWithoutBuiltRows(t *testing.T) {
	if got := tabContentHeight(0); got != 0 {
		t.Fatalf("tabContentHeight(0) = %v, want 0", got)
	}
	if got := tabContentHeight(3); got != 116 {
		t.Fatalf("tabContentHeight(3) = %v, want 116", got)
	}
	for _, tc := range []struct {
		y    core.Points
		want int
	}{{-5, 0}, {18, 0}, {18.1, 1}, {58.1, 2}, {1000, 3}} {
		if got := tabSlotAtContentY(tc.y, 3); got != tc.want {
			t.Errorf("tabSlotAtContentY(%v, 3) = %d, want %d", tc.y, got, tc.want)
		}
	}
	for _, tc := range []struct {
		slot, count int
		want        core.Points
	}{{0, 3, 0}, {1, 3, 37}, {3, 3, 117}, {9, 3, 117}, {0, 0, 0}} {
		if got := tabSlotTop(tc.slot, tc.count); got != tc.want {
			t.Errorf("tabSlotTop(%d, %d) = %v, want %v", tc.slot, tc.count, got, tc.want)
		}
	}
	for _, tc := range []struct {
		index, count     int
		offset, viewport core.Points
		want             core.Points
	}{
		{0, 10, 100, 200, 0},
		{9, 10, 0, 200, 196},
		{1, 10, 100, 200, 40},
		{2, 10, 84, 200, 80},
		{2, 10, 0, 20, 96},
		{5, 10, 0, 500, 0},
	} {
		if got := tabRevealOffset(tc.index, tc.count, tc.offset, tc.viewport); diff(got, tc.want) > 0.5 {
			t.Errorf("tabRevealOffset(%d,%d,%v,%v) = %v, want %v", tc.index, tc.count, tc.offset, tc.viewport, got, tc.want)
		}
	}

	app, a := startScrollTest(t)
	addTabsUntilOverflow(t, app, a, 160)
	tabs := a.ws.tabs.Get()
	app.ScrollTo("id:tab-scroll", core.Point{Y: 0})
	app.Settle()
	last := tabs[len(tabs)-1]
	a.ws.scope.Post(func() {
		clear(a.ws.tabBounds)
		a.ws.selectTab(last)
	})
	app.Settle()
	if got := app.Find("id:tab-scroll").Offset.Y; got <= 0 {
		t.Fatalf("reveal with empty tabBounds offset = %v, want > 0", got)
	}
	assertTabRowVisible(t, app, last.key)
	// Slot lookup does not depend on tabBounds.
	if got := a.ws.slotAtContentY(core.Points(3*tabPitch) + tabRowHeight/2); got != 3 {
		t.Fatalf("slotAtContentY with empty tabBounds = %d, want 3", got)
	}
}

// TestTabDragAccountsForScrollOffset checks source reorder, source
// indicator geometry and a cross-window drop on scrolled lists all use
// content coordinates (viewport Y + scroll offset).
func TestTabDragAccountsForScrollOffset(t *testing.T) {
	app, a := startScrollTest(t)
	addTabsUntilOverflow(t, app, a, 160)
	tabs := a.ws.tabs.Get()
	const off core.Points = 80
	app.ScrollTo("id:tab-scroll", core.Point{Y: off})
	app.Settle()
	listFrame := app.Find("id:tab-list").WindowFrame()

	dragTab := tabs[3]
	nextTab := tabs[6] // becomes dragOthers[5] after dragTab leaves at index 3
	app.MouseDownAt("id:tab-"+dragTab.key, core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-"+dragTab.key, core.Point{X: 30, Y: 18})
	d := app.ValueDrag()
	if d == nil {
		t.Fatal("dragging tab did not start a value drag")
	}
	// Content Y 240 = viewport Y 160 after offset 80: below F (index 5)
	// centre 218 and above G (index 6, nextTab) centre 258.
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: 240 - off})
	app.Settle()
	if got := a.ws.dragSlot.Get(); got != 5 {
		t.Fatalf("drag slot = %d, want 5", got)
	}
	ind := app.Find("id:tab-drag-indicator")
	if ind == nil {
		t.Fatal("source drag indicator is missing")
	}
	wantIndY := app.Find("id:tab-"+nextTab.key).WindowFrame().Origin.Y - 3
	if got := ind.WindowFrame().Origin.Y; diff(got, wantIndY) > 1 {
		t.Fatalf("source indicator Y = %v, want sibling row top - 3 = %v", got, wantIndY)
	}
	if got := ind.WindowFrame().Origin.Y - listFrame.Origin.Y; diff(got, wantIndY-listFrame.Origin.Y) > 1 {
		t.Fatalf("source indicator viewport Y = %v, want %v", got, wantIndY-listFrame.Origin.Y)
	}
	res := d.DropAt(nil, "id:tab-list", core.Point{X: 20, Y: 240 - off})
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragMoved, Reason: desktop.DragEndCompleted}) {
		t.Fatalf("source drop result = %+v, want moved/completed", res)
	}
	got := tabOrder(app)
	want := make([]string, 0, len(tabs))
	for i, tab := range tabs {
		if i == 3 {
			continue
		}
		if i == 6 {
			want = append(want, dragTab.key)
		}
		want = append(want, tab.key)
	}
	if !equalStrings(got, want) {
		t.Fatalf("order after scrolled drop = %v, want %v", got, want)
	}
	assertNoDragState(t, a)

	t.Run("cross-window scrolled target", func(t *testing.T) {
		app, a := startWithWindowsQuiet(t, quietConfig())
		a.ws.scope.Post(func() { a.addTab(a.ws, "") })
		app.Settle()
		app.Post(func() { a.newWindow() })
		app.Settle()
		ws2 := a.workspaces[1]
		target := app.Surface("index:1")
		addTargetTabsUntilOverflow(t, app, a, target, ws2, 160)
		const targetOff core.Points = 100
		target.ScrollTo("id:tab-scroll", core.Point{Y: targetOff})
		app.Settle()
		if got := target.Find("id:tab-scroll").Offset.Y; got != targetOff {
			t.Fatalf("target offset = %v, want %v", got, targetOff)
		}
		src := a.ws.tabs.Get()[0]
		app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
		app.HoverAt("id:tab-term-2", core.Point{X: 20, Y: 18})
		d := app.ValueDrag()
		if d == nil {
			t.Fatal("source drag did not start")
		}
		dropY := core.Points(45)
		contentY := dropY + targetOff
		wantSlot := tabSlotAtContentY(contentY, len(ws2.tabs.Get()))
		d.MoveToPoint(target, "id:tab-list", core.Point{X: 20, Y: dropY})
		app.Settle()
		if got := ws2.dragInSlot.Get(); got != wantSlot {
			t.Fatalf("target slot = %d, want %d (contentY %v)", got, wantSlot, contentY)
		}
		ghost := ws2.dragGhost.Get()
		if ghost == nil || ghost.pos != (core.Point{X: 20, Y: dropY}) {
			t.Fatalf("target ghost = %+v, want viewport pointer %v", ghost, core.Point{X: 20, Y: dropY})
		}
		listFrame := target.Find("id:tab-list").WindowFrame()
		ind := target.Find("id:tab-drag-in-indicator")
		if ind == nil {
			t.Fatal("target drag indicator is missing")
		}
		wantTop := min(max(tabSlotTop(wantSlot, len(ws2.tabs.Get()))-targetOff, 0), listFrame.Size.Height-2)
		if got := ind.WindowFrame().Origin.Y - listFrame.Origin.Y; diff(got, wantTop) > 1 {
			t.Fatalf("target indicator viewport Y = %v, want %v", got, wantTop)
		}
		res := d.DropAt(target, "id:tab-list", core.Point{X: 20, Y: dropY})
		app.Settle()
		if res != (desktop.DragResult{Operation: desktop.DragMoved, Reason: desktop.DragEndCompleted}) {
			t.Fatalf("target drop result = %+v, want moved/completed", res)
		}
		if got := workspaceOfTab(a, src); got != ws2 {
			t.Fatal("dragged tab did not land in target window")
		}
		if got := tabIndex(ws2.tabs.Get(), src.key); got != wantSlot {
			t.Fatalf("moved tab index = %d, want %d", got, wantSlot)
		}
		if ws2.dragGhost.Get() != nil || ws2.dragInSlot.Get() != -1 {
			t.Fatalf("target hover survived drop: ghost=%v slot=%d", ws2.dragGhost.Get(), ws2.dragInSlot.Get())
		}
		assertNoDragState(t, a)
	})
}

// TestTabDragAutoScrollsAtEdges checks edge auto-scroll in both the source
// and a cross-window target, one timer per tick, stopping in the middle and
// at content ends, and cleanup on cancel.
func TestTabDragAutoScrollsAtEdges(t *testing.T) {
	app, a := startScrollTest(t)
	addTabsUntilOverflow(t, app, a, 160)
	scroll := func() *nsgotest.View { return app.Find("id:tab-scroll") }
	app.ScrollTo("id:tab-scroll", core.Point{Y: 0})
	app.Settle()
	listFrame := app.Find("id:tab-list").WindowFrame()
	listH := listFrame.Size.Height

	app.MouseDownAt("id:tab-term-2", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-2", core.Point{X: 30, Y: 18})
	d := app.ValueDrag()
	if d == nil {
		t.Fatal("dragging tab did not start a value drag")
	}
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: listH / 2})
	app.Settle()
	if got := scroll().Offset.Y; got != 0 {
		t.Fatalf("offset before edge = %v, want 0", got)
	}

	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: listH - 2})
	app.Advance(tabDragScrollTick)
	firstTick := scroll().Offset.Y
	if firstTick <= 0 {
		t.Fatalf("bottom edge first tick offset = %v, want > 0", firstTick)
	}
	if firstTick > tabDragScrollMax+0.5 {
		t.Fatalf("first tick moved %v, want <= %v (one timer)", firstTick, tabDragScrollMax)
	}
	app.Advance(tabDragScrollTick * 3)
	afterTicks := scroll().Offset.Y
	if afterTicks <= firstTick {
		t.Fatalf("offset after more bottom ticks = %v, want > %v", afterTicks, firstTick)
	}
	row := app.Find("id:tab-term-2").WindowFrame()
	wantRowY := listFrame.Origin.Y + listH - 2 - 18
	if diff(row.Origin.Y, wantRowY) > 2 {
		t.Fatalf("dragged row viewport top = %v, want pointer-following %v", row.Origin.Y, wantRowY)
	}

	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: listH / 2})
	app.Settle()
	mid := scroll().Offset.Y
	app.Advance(tabDragScrollTick * 3)
	if got := scroll().Offset.Y; diff(got, mid) > 0.5 {
		t.Fatalf("offset moved in middle zone: %v -> %v", mid, got)
	}
	if a.ws.dragScrollStop != nil {
		t.Fatal("auto-scroll timer stayed armed in middle zone")
	}

	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: 2})
	app.Advance(tabDragScrollTick)
	topTick := scroll().Offset.Y
	if topTick >= mid {
		t.Fatalf("top edge offset = %v, want < %v", topTick, mid)
	}
	if mid-topTick > tabDragScrollMax+0.5 {
		t.Fatalf("top tick moved %v, want <= %v", mid-topTick, tabDragScrollMax)
	}

	// At the bottom content edge the timer stops until the pointer moves.
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: listH / 2})
	app.Settle()
	maxScroll := scroll().Content.Height - scroll().Frame.Size.Height
	app.ScrollTo("id:tab-scroll", core.Point{Y: maxScroll})
	app.Settle()
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: listH - 2})
	app.Advance(tabDragScrollTick)
	if got := scroll().Offset.Y; diff(got, maxScroll) > 0.5 {
		t.Fatalf("offset at content end = %v, want %v", got, maxScroll)
	}
	if a.ws.dragScrollStop != nil {
		t.Fatal("auto-scroll timer re-armed at content end")
	}
	d.Cancel()
	app.Settle()
	assertNoDragState(t, a)
	if a.ws.dragHover || a.ws.dragScrollStop != nil {
		t.Fatalf("drag scroll state survived cancel: hover=%v timer=%v", a.ws.dragHover, a.ws.dragScrollStop != nil)
	}
	atCancel := scroll().Offset.Y
	app.Advance(tabDragScrollTick * 3)
	if got := scroll().Offset.Y; diff(got, atCancel) > 0.5 {
		t.Fatalf("offset changed after cancel: %v -> %v", atCancel, got)
	}

	t.Run("cross-window target", func(t *testing.T) {
		app, a := startWithWindowsQuiet(t, quietConfig())
		a.ws.scope.Post(func() { a.addTab(a.ws, "") })
		app.Settle()
		app.Post(func() { a.newWindow() })
		app.Settle()
		ws2 := a.workspaces[1]
		target := app.Surface("index:1")
		addTargetTabsUntilOverflow(t, app, a, target, ws2, 160)
		target.ScrollTo("id:tab-scroll", core.Point{Y: 0})
		app.Settle()
		app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
		app.HoverAt("id:tab-term-2", core.Point{X: 20, Y: 18})
		d := app.ValueDrag()
		if d == nil {
			t.Fatal("source drag did not start")
		}
		listH := target.Find("id:tab-list").WindowFrame().Size.Height
		d.MoveToPoint(target, "id:tab-list", core.Point{X: 20, Y: listH / 2})
		app.Settle()
		d.MoveToPoint(target, "id:tab-list", core.Point{X: 20, Y: listH - 2})
		app.Advance(tabDragScrollTick)
		firstTick := target.Find("id:tab-scroll").Offset.Y
		if firstTick <= 0 || firstTick > tabDragScrollMax+0.5 {
			t.Fatalf("target first tick offset = %v, want (0, %v]", firstTick, tabDragScrollMax)
		}
		d.MoveToPoint(target, "id:tab-list", core.Point{X: 20, Y: listH / 2})
		app.Settle()
		mid := target.Find("id:tab-scroll").Offset.Y
		app.Advance(tabDragScrollTick * 2)
		if got := target.Find("id:tab-scroll").Offset.Y; diff(got, mid) > 0.5 {
			t.Fatalf("target offset moved in middle zone: %v -> %v", mid, got)
		}
		d.Cancel()
		app.Settle()
		if ws2.dragHover || ws2.dragScrollStop != nil || ws2.dragGhost.Get() != nil || ws2.dragInSlot.Get() != -1 {
			t.Fatal("target drag scroll state survived cancel")
		}
		assertNoDragState(t, a)
	})
}

// TestTabBarBlankAreaWindowDrag checks the content view covers the whole tab
// viewport with WindowDragOn, so NSGo's WindowDrag walk hits it before the
// press-taking Scroll and blank room still moves the window.
func TestTabBarBlankAreaWindowDrag(t *testing.T) {
	app, a := startScrollTest(t)
	assertCovered := func() {
		t.Helper()
		list := app.Find("id:tab-list").WindowFrame()
		content := app.Find("id:tab-list-content").WindowFrame()
		if content.Origin.X > list.Origin.X+0.5 || content.Origin.X+content.Size.Width < list.Origin.X+list.Size.Width-0.5 ||
			content.Origin.Y > list.Origin.Y+0.5 || content.Origin.Y+content.Size.Height < list.Origin.Y+list.Size.Height-0.5 {
			t.Fatalf("tab content %v does not cover tab viewport %v", content, list)
		}
	}
	assertCovered()
	if got := app.Find("id:tab-list").Props.WindowDrag; got != core.WindowDragOn {
		t.Fatalf("tab-list WindowDrag = %v, want On", got)
	}
	if got := app.Find("id:tab-list-content").Props.WindowDrag; got != core.WindowDragOn {
		t.Fatalf("tab-list-content WindowDrag = %v, want On", got)
	}
	for _, row := range tabItems(app) {
		if row.Props.WindowDrag != core.WindowDragOff {
			t.Fatalf("row %s WindowDrag = %v, want Off", row.Props.TestID, row.Props.WindowDrag)
		}
	}
	listH := app.Find("id:tab-list").WindowFrame().Size.Height
	blank := core.Point{X: 20, Y: listH - 20}
	app.MouseDownAt("id:tab-list-content", blank, core.MouseButtonLeft)
	app.HoverAt("id:tab-list-content", core.Point{X: 20, Y: blank.Y - 4})
	app.Settle()
	if a.ws.dragTab != nil || a.ws.dragActive {
		t.Fatal("pressing blank tab list room started a tab drag")
	}
	app.MouseUpAt("id:tab-list-content", core.Point{X: 20, Y: blank.Y - 4}, core.MouseButtonLeft)
	app.Settle()

	addTabsUntilOverflow(t, app, a, 160)
	assertCovered()
	for _, row := range tabItems(app) {
		if row.Props.WindowDrag != core.WindowDragOff {
			t.Fatalf("overflow row %s WindowDrag = %v, want Off", row.Props.TestID, row.Props.WindowDrag)
		}
	}
}

// TestStaleScrollReportIgnored checks a stale offset report cannot regress
// tabScrollY while an app-requested scroll is in flight.
func TestStaleScrollReportIgnored(t *testing.T) {
	app, a := startScrollTest(t)
	w := a.ws
	w.scope.Post(func() {
		w.tabScrollY.Set(42)
		w.tabScrollChanged(core.ScrollEvent{Offset: core.Point{Y: 7}, Stale: true})
	})
	app.Settle()
	if got := w.tabScrollY.Get(); got != 42 {
		t.Fatalf("tabScrollY after stale report = %v, want 42", got)
	}
	w.scope.Post(func() { w.tabScrollChanged(core.ScrollEvent{Offset: core.Point{Y: 9}}) })
	app.Settle()
	if got := w.tabScrollY.Get(); got != 9 {
		t.Fatalf("tabScrollY after fresh report = %v, want 9", got)
	}
}

// TestSizeHUDShowsGridSize checks the resize pill names the active
// terminal's grid size and hides again once the resize settles.
func TestSizeHUDShowsGridSize(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.ws.showSizeHUD() })
	app.Settle()
	if !app.Exists("id:size-hud") {
		t.Fatal("the size pill is not showing")
	}
	if got := app.Find("id:size-hud").Text; !regexp.MustCompile(`^\d+×\d+$`).MatchString(got) {
		t.Fatalf("the size pill says %q, want cols×rows", got)
	}
	app.Advance(1200 * time.Millisecond)
	app.Settle()
	if app.Exists("id:size-hud") {
		t.Fatal("the size pill stayed after the resize settled")
	}
}

// TestSizeHUDHiddenOnFirstOpen checks the grid-size pill is a resize
// affordance: it stays hidden when a window first opens and appears only
// after an actual window resize.
func TestSizeHUDHiddenOnFirstOpen(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	if got := a.ws.hudText.Get(); got != "" {
		t.Fatalf("size pill showed on first open: %q", got)
	}
	if app.Exists("id:size-hud") {
		t.Fatal("size pill view exists on first open")
	}
	if len(app.Announced) != 0 {
		t.Fatalf("first open announced %q, want none", app.Announced)
	}
	app.Post(func() { a.newWindow() })
	app.Settle()
	if got := len(a.workspaces); got != 2 {
		t.Fatalf("workspaces = %d after opening a second window, want 2", got)
	}
	for i, ws := range a.workspaces {
		if got := ws.hudText.Get(); got != "" {
			t.Fatalf("window %d showed size pill on first open: %q", i, got)
		}
	}
	if len(app.Announced) != 0 {
		t.Fatalf("new window first open announced %q, want none", app.Announced)
	}
	app.Resize(1200, 800)
	app.Settle()
	want := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != want {
		t.Fatalf("size pill after window resize = %q, want %q", got, want)
	}
	if !testAnnounced(app, want) {
		t.Fatalf("window resize announced %q, want %q", app.Announced, want)
	}
}

// testGridText is the active grid formatted the way the size pill shows it.
func testGridText(t *testing.T, a *App, panel string) string {
	t.Helper()
	ts, ok := a.Terminal(panel)
	if !ok || ts.Term() == nil {
		t.Fatalf("terminal %q is not running", panel)
	}
	cols, rows := ts.Term().Size()
	return fmt.Sprintf("%d×%d", cols, rows)
}

// testAnnounced reports whether a screen-reader announcement matched want.
func testAnnounced(app *nsgotest.App, want string) bool {
	for _, got := range app.Announced {
		if got == want {
			return true
		}
	}
	return false
}

// TestSidebarSizeHUDAnimated checks animated sidebar toggles flash the
// settled post-draw grid on hide and show and announce it to screen readers.
func TestSidebarSizeHUDAnimated(t *testing.T) {
	app, a := start(t, config.Default())
	app.Settle()
	a.ws.scope.Post(func() { a.ws.collapsed.Set(true) })
	app.Settle()
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if a.ws.barMode.Get() != sidebarRest || a.ws.sizeHUDPending {
		t.Fatalf("after hidden slide: sliding=%v pending=%v, want settled", a.ws.barMode.Get() != sidebarRest, a.ws.sizeHUDPending)
	}
	hidden := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != hidden {
		t.Fatalf("hidden sidebar HUD = %q, want %q", got, hidden)
	}
	if !testAnnounced(app, hidden) {
		t.Fatalf("hidden sidebar announced %q, want %q", app.Announced, hidden)
	}

	a.ws.scope.Post(func() { a.ws.collapsed.Set(false) })
	app.Settle()
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if a.ws.barMode.Get() != sidebarRest || a.ws.sizeHUDPending {
		t.Fatalf("after shown slide: sliding=%v pending=%v, want settled", a.ws.barMode.Get() != sidebarRest, a.ws.sizeHUDPending)
	}
	shown := testGridText(t, a, "term-1")
	if shown == hidden {
		t.Fatalf("terminal grid stayed %q after showing the sidebar", shown)
	}
	if got := a.ws.hudText.Get(); got != shown {
		t.Fatalf("shown sidebar HUD = %q, want %q", got, shown)
	}
	if !testAnnounced(app, shown) {
		t.Fatalf("shown sidebar announced %q, want %q", app.Announced, shown)
	}
}

// TestSidebarSizeHUDReducedMotion checks the instant sidebar toggle reports
// the new grid after layout, not the pre-toggle value.
func TestSidebarSizeHUDReducedMotion(t *testing.T) {
	app, a := start(t, config.Default(), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Settle()
	a.ws.scope.Post(func() { a.ws.collapsed.Set(true) })
	app.Settle()
	if a.ws.sizeHUDPending {
		t.Fatal("reduced-motion hide left a pending HUD")
	}
	hidden := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != hidden {
		t.Fatalf("reduced-motion hidden HUD = %q, want %q", got, hidden)
	}
	if !testAnnounced(app, hidden) {
		t.Fatalf("reduced-motion hide announced %q, want %q", app.Announced, hidden)
	}

	a.ws.scope.Post(func() { a.ws.collapsed.Set(false) })
	app.Settle()
	if a.ws.sizeHUDPending {
		t.Fatal("reduced-motion show left a pending HUD")
	}
	shown := testGridText(t, a, "term-1")
	if shown == hidden {
		t.Fatalf("terminal grid stayed %q after showing the sidebar", shown)
	}
	if got := a.ws.hudText.Get(); got != shown {
		t.Fatalf("reduced-motion shown HUD = %q, want %q", got, shown)
	}
	if !testAnnounced(app, shown) {
		t.Fatalf("reduced-motion show announced %q, want %q", app.Announced, shown)
	}
}

// TestSidebarSizeHUDRapidReversal checks quick hide/show toggles that end
// at the starting grid do not flash or announce, and leave no slide state
// stuck, both before and during the animation.
func TestSidebarSizeHUDRapidReversal(t *testing.T) {
	for _, tc := range []struct {
		name string
		wait time.Duration
	}{
		{"before first frame", 0},
		{"mid slide", 80 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, a := start(t, config.Default())
			app.Settle()
			before := testGridText(t, a, "term-1")
			a.ws.scope.Post(func() { a.ws.collapsed.Set(true) })
			app.Settle()
			if tc.wait > 0 {
				app.Advance(tc.wait)
				app.Settle()
			}
			a.ws.scope.Post(func() { a.ws.collapsed.Set(false) })
			app.Settle()
			app.Advance(500 * time.Millisecond)
			app.Settle()
			if a.ws.barMode.Get() != sidebarRest || a.ws.sizeHUDPending {
				t.Fatalf("after reversal: sliding=%v pending=%v, want settled", a.ws.barMode.Get() != sidebarRest, a.ws.sizeHUDPending)
			}
			if after := testGridText(t, a, "term-1"); after != before {
				t.Fatalf("grid after reversal = %q, want %q", after, before)
			}
			if got := a.ws.hudText.Get(); got != "" {
				t.Fatalf("reversal flashed size HUD %q, want none", got)
			}
			if len(app.Announced) != 0 {
				t.Fatalf("reversal announced %q, want none", app.Announced)
			}
		})
	}
}

// TestSidebarSizeHUDDuringWindowResize checks a window resize while a
// sidebar slide is in flight still reports the final grid once the slide
// and layout settle.
func TestSidebarSizeHUDDuringWindowResize(t *testing.T) {
	app, a := start(t, config.Default())
	app.Settle()
	a.ws.scope.Post(func() { a.ws.collapsed.Set(true) })
	app.Settle()
	app.Advance(80 * time.Millisecond)
	app.Settle()
	app.Resize(1200, 800)
	app.Settle()
	app.Advance(500 * time.Millisecond)
	app.Settle()
	if a.ws.barMode.Get() != sidebarRest || a.ws.sizeHUDPending {
		t.Fatalf("after slide+resize: sliding=%v pending=%v, want settled", a.ws.barMode.Get() != sidebarRest, a.ws.sizeHUDPending)
	}
	want := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != want {
		t.Fatalf("slide+resize HUD = %q, want %q", got, want)
	}
	if !testAnnounced(app, want) {
		t.Fatalf("slide+resize announced %q, want %q", app.Announced, want)
	}
}

// TestSidebarSizeHUDTabSwitchMidSlide checks switching tabs during a slide
// drops the old panel's pending size flash instead of announcing it.
func TestSidebarSizeHUDTabSwitchMidSlide(t *testing.T) {
	app, a := start(t, config.Default())
	app.Settle()
	a.ws.scope.Post(func() { a.ws.collapsed.Set(true) })
	app.Settle()
	app.Advance(80 * time.Millisecond)
	app.Settle()
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	app.Advance(500 * time.Millisecond)
	app.Settle()
	if a.ws.barMode.Get() != sidebarRest || a.ws.sizeHUDPending {
		t.Fatalf("after tab switch+slide: sliding=%v pending=%v, want settled", a.ws.barMode.Get() != sidebarRest, a.ws.sizeHUDPending)
	}
	if got := a.ws.hudText.Get(); got != "" {
		t.Fatalf("tab switch mid-slide flashed size HUD %q, want none", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("tab switch mid-slide announced %q, want none", app.Announced)
	}
}

// TestTabLabelFallbacks checks the tab's name chain: title, then the
// directory's name, then the shell's, then the key.
func TestTabLabelFallbacks(t *testing.T) {
	for _, c := range []struct{ title, dir, shell, key, want string }{
		{"vim", "/tmp", "bash", "term-1", "vim"},
		{"", "/tmp/project", "bash", "term-1", "project"},
		{"", "/tmp/", "bash", "term-1", "tmp"},
		{"", "", "zsh", "term-1", "zsh"},
		{"", "", "", "term-1", "term-1"},
	} {
		if got := tabLabel(c.title, c.dir, c.shell, c.key); got != c.want {
			t.Errorf("tabLabel(%q, %q, %q, %q) = %q, want %q", c.title, c.dir, c.shell, c.key, got, c.want)
		}
	}
}

// TestTerminalContextMenu checks the terminal's context menu has the four
// split directions in its first row, then the editing items, and that a split
// icon targets the pane it was opened on.
func TestTerminalContextMenu(t *testing.T) {
	app, _ := start(t, config.Default())
	if app.Exists("id:split-right-menu-term-1") {
		t.Fatal("the context menu shows without a right click")
	}
	app.RightClick("id:terminal-term-1")
	app.Settle()
	time.Sleep(250 * time.Millisecond)
	app.Settle()
	for _, id := range []string{"split-left-menu-term-1", "split-up-menu-term-1", "split-down-menu-term-1", "split-right-menu-term-1",
		"copy-menu-term-1", "paste-menu-term-1", "select-all-menu-term-1", "clear-menu-term-1"} {
		if !app.Exists("id:" + id) {
			t.Fatalf("the context menu has no %s", id)
		}
	}
	time.Sleep(250 * time.Millisecond)
	app.Settle()
	shot(t, app, "terminal-context-menu")
	app.Press("id:split-right-menu-term-1")
	app.Settle()
	if app.Exists("id:split-right-menu-term-1") {
		t.Fatal("the context menu stayed open after a split")
	}
	first := app.Find("id:terminal-term-1").WindowFrame()
	second := app.Find("id:terminal-term-2").WindowFrame()
	if second.Origin.X <= first.Origin.X {
		t.Fatalf("Split right did not split to the right: first %v, second %v", first, second)
	}

}

// TestFooterSearchAtLeft checks the tab bar's footer holds the search
// button at its left edge.
func TestFooterSearchAtLeft(t *testing.T) {
	app, _ := start(t, config.Default())
	footer := app.Find("id:tab-bar-footer").WindowFrame()
	search := app.Find("id:search-toggle").WindowFrame()
	if search.Origin.X != footer.Origin.X {
		t.Fatalf("search is not at the footer's left: %v in %v", search, footer)
	}
	if app.Exists("id:settings-toggle") {
		t.Fatal("the footer still has a settings button")
	}
}

// TestTabBarControls checks the toggle and the new-tab button sit in the
// tab bar's own control row, not over the terminal.
func TestTabBarControls(t *testing.T) {
	app, _ := start(t, config.Default())
	controls := app.Find("id:tab-bar-controls").WindowFrame()
	newTab := app.Find("id:new-tab").WindowFrame()
	toggle := app.Find("id:tab-bar-toggle").WindowFrame()
	name := app.Find("id:app-name").WindowFrame()
	if got := app.Find("id:app-name").Text; got != "xTTY" {
		t.Fatalf("the expanded sidebar title is %q, want xTTY", got)
	}
	if controls.Origin.X != tabBarPadding || controls.Origin.Y != 0 {
		t.Fatalf("the controls are not at the bar's top left: %v", controls)
	}
	if name.Origin.X != controls.Origin.X {
		t.Fatalf("the app name is not left-aligned in the controls row: %v in %v", name, controls)
	}
	if !(name.Origin.X < toggle.Origin.X && toggle.Origin.X < newTab.Origin.X) {
		t.Fatalf("the title and buttons are not centered-then-right-aligned: %v, %v, %v", name, toggle, newTab)
	}
	if end, right := newTab.Origin.X+newTab.Size.Width, controls.Origin.X+controls.Size.Width; end != right-(resizeStripWidth-tabBarPadding) {
		t.Fatalf("the + is not clear of the resize strip: %v, controls %v", newTab, controls)
	}
}

// diff is the absolute difference of two point lengths, as a window's real
// content size can land on a fraction of a point.
func diff(a, b core.Points) core.Points {
	if a < b {
		return b - a
	}
	return a - b
}

// TestSinglePaneFillsWindow checks a tab with one pane fills the content area
// beside the tab bar, with no card margin or rounded edge.
func TestSinglePaneFillsWindow(t *testing.T) {
	app, _ := start(t, config.Default())
	term := app.Find("id:terminal-term-1").WindowFrame()
	cards := app.Find("id:terminal-area").WindowFrame()
	win := app.Find("id:workspace").WindowFrame()
	if cards.Origin.X != tabBarWidth || cards.Origin.Y != 0 || diff(cards.Size.Width, win.Size.Width-tabBarWidth) > 1 || cards.Size.Height <= 0 {
		t.Fatalf("the terminal area is %v, want the content area beside the tab bar in %v", cards, win)
	}
	if term.Origin != cards.Origin || term.Size != cards.Size {
		t.Fatalf("the single terminal %v does not fill the area %v", term, cards)
	}
	shot(t, app, "terminal-full-bleed")
}

// TestTabFillsTabBarWidth checks each tab takes the whole width of the bar's
// tab list, not just the width of its text.
func TestTabFillsTabBarWidth(t *testing.T) {
	app, _ := start(t, config.Default())
	list := app.Find("id:tab-list").WindowFrame()
	tab := app.Find("id:tab-term-1").WindowFrame()
	if tab.Size.Width != list.Size.Width {
		t.Fatalf("the tab is %v wide, want the tab list's %v", tab.Size.Width, list.Size.Width)
	}
	if tab.Origin.X != list.Origin.X {
		t.Fatalf("the tab starts at %v, want the tab list's %v", tab.Origin.X, list.Origin.X)
	}
}

// TestTabBarToggle checks the toggle hides the bar completely, the buttons
// staying at the window's top left, and shows it again.
func TestTabBarToggle(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("Animations are not driven under Xvfb, so the width never settles in time; see AGENTS.md. Run headless instead.")
	}
	app, _ := start(t, config.Default(), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	full := app.Find("id:tab-bar").WindowFrame().Size.Width
	if !app.Exists("id:tab-term-1") {
		t.Fatal("the tab bar shows no tab at first")
	}
	app.Press("id:tab-bar-toggle")
	app.WaitUntil(2*time.Second, func() bool {
		return !app.Exists("id:tab-bar") || app.Find("id:tab-bar").WindowFrame().Size.Width <= 1
	})
	app.Settle()
	if app.Exists("id:tab-bar") {
		if got := app.Find("id:tab-bar").WindowFrame().Size.Width; got > 1 {
			t.Fatalf("the hidden bar still takes %v points", got)
		}
	}
	if !app.Exists("id:titlebar-hot-zone") {
		t.Fatal("the folded window has no top hot zone")
	}
	if app.Exists("id:new-tab") {
		t.Fatal("the new-tab button stayed without its tab bar")
	}
	win := app.Find("id:workspace").WindowFrame()
	if term := app.Find("id:terminal-term-1").WindowFrame(); term.Origin.X != 0 || diff(term.Size.Width, win.Size.Width) > 1 {
		t.Fatalf("the hidden title bar still takes room from the terminal: %v in %v", term, win)
	}
	shot(t, app, "collapsed-hot-zone")
	app.Hover("id:titlebar-hot-zone")
	app.Settle()
	if !app.Exists("id:titlebar") || !app.Exists("id:tab-bar-toggle") {
		t.Fatal("hovering the top edge did not reveal the title bar")
	}
	if got := app.Find("id:window-title").Text; got == "xTTY" {
		t.Fatal("the collapsed title bar shows the app name, want the active tab's title")
	}
	if got := app.Find("id:tab-bar-toggle").WindowFrame(); diff(got.Origin.X, 6) > 1 || diff(got.Origin.Y, 4) > 1 {
		t.Fatalf("the toggle is not at the title bar's start: %v", got.Origin)
	}
	time.Sleep(300 * time.Millisecond)
	app.Settle()
	shot(t, app, "collapsed-titlebar")
	app.Press("id:tab-bar-toggle")
	app.WaitUntil(2*time.Second, func() bool {
		return app.Exists("id:tab-bar") && app.Find("id:tab-bar").WindowFrame().Size.Width == full
	})
	app.Settle()
	if got := app.Find("id:tab-bar").WindowFrame().Size.Width; got != full {
		t.Fatalf("the expanded bar is %v wide, want %v", got, full)
	}
}

// TestTabBarToggleShortcut checks Ctrl+Shift+B toggles the tab bar folded
// state the same way the toggle button does.
func TestTabBarToggleShortcut(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("state assertions run headless; target tests use the view tree")
	}
	app, a := start(t, config.Default(), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	if a.ws.collapsed.Get() {
		t.Fatal("the tab bar starts collapsed")
	}
	app.Key("ctrl+shift+b")
	app.Settle()
	if !a.ws.collapsed.Get() {
		t.Fatal("Ctrl+Shift+B did not collapse the tab bar")
	}
	app.Key("ctrl+shift+b")
	app.Settle()
	if a.ws.collapsed.Get() {
		t.Fatal("Ctrl+Shift+B did not expand the tab bar")
	}
}

// TestModAliasFollowsPlatformKeyboard checks app bindings declared with
// NSGo's mod alias use Command on Apple keyboards and leave Control alone,
// while the Linux tests above keep matching Ctrl.
func TestModAliasFollowsPlatformKeyboard(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("state assertions run headless; target tests use the view tree")
	}
	app, a := start(t, config.Default(), nsgotest.Environment(core.Environment{
		OS: core.OSMacOS, Idiom: core.IdiomDesktop, CanStartDrag: true, ReduceMotion: true}))
	app.Key("mod+shift+t")
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 2 {
		t.Fatalf("mod+shift+t on an Apple keyboard made %d tabs, want 2", got)
	}
	app.Key("ctrl+shift+b")
	app.Settle()
	if a.ws.collapsed.Get() {
		t.Fatal("Control+Shift+B collapsed the tab bar on an Apple keyboard, want mod to be Command")
	}
	app.Key("mod+shift+b")
	app.Settle()
	if !a.ws.collapsed.Get() {
		t.Fatal("mod+shift+b on an Apple keyboard did not collapse the tab bar")
	}
}

// TestSplitShortcutsRemoved checks Ctrl+Shift+E/D no longer split while a
// command palette (#49) replaces direct split shortcuts.
func TestSplitShortcutsRemoved(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("state assertions run headless; target tests use the view tree")
	}
	app, a := start(t, config.Default())
	for _, key := range []string{"ctrl+shift+e", "ctrl+shift+d"} {
		app.Key(key)
		app.Settle()
		if got := len(a.ws.activeTab().panels); got != 1 {
			t.Fatalf("%s split the active tab into %d panes, want 1 (see #49)", key, got)
		}
	}
}

// TestFoldedTitlebarSwallowsPresses checks the folded title bar and its hot
// strip take presses themselves, so a click there cannot land in the
// terminal underneath: the views must register press events, and the bar
// must stay out of the keyboard stops.
func TestFoldedTitlebarSwallowsPresses(t *testing.T) {
	app, _ := start(t, config.Default(), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Press("id:tab-bar-toggle")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:titlebar-hot-zone") })
	app.Hover("id:titlebar-hot-zone")
	app.Settle()
	if !app.Exists("id:titlebar") {
		t.Fatal("hovering the top edge did not reveal the title bar")
	}
	for _, id := range []string{"titlebar", "titlebar-hot-zone"} {
		v := app.Find("id:" + id)
		if v == nil {
			t.Fatalf("%s is not shown", id)
		}
		if !v.Events.Pressable() {
			t.Errorf("%s does not take presses: a click there reaches the terminal below", id)
		}
		if !v.Props.NoFocus {
			t.Errorf("%s is a keyboard stop: pressing it would take the keys from the terminal", id)
		}
	}
}

// TestSplitShowsOneContextMenu checks a right click after a split opens only
// the menu of the pane under the pointer, not one per pane.
func TestSplitShowsOneContextMenu(t *testing.T) {
	app, _ := start(t, config.Default())
	app.RightClick("id:terminal-term-1")
	app.Settle()
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:split-right-menu-term-1") })
	app.Press("id:split-right-menu-term-1")
	app.Settle()
	time.Sleep(250 * time.Millisecond)
	app.Settle()
	app.RightClick("id:terminal-term-2")
	app.Settle()
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:copy-menu-term-2") })
	app.Settle()
	if !app.Exists("id:copy-menu-term-2") {
		t.Fatal("the second pane has no context menu")
	}
	if app.Exists("id:copy-menu-term-1") {
		t.Fatal("the first pane's context menu opened too")
	}
}

// TestSearchBarWidthFollowsText checks the find bar grows with its query and
// stops at its container, not at a fixed 420-point box.
func TestSearchBarWidthFollowsText(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() {
		a.ws.searchOpen.Set(true)
		a.ws.searchText.Set("hello")
	})
	app.Settle()
	short := app.Find("id:search-bar").WindowFrame()
	a.ws.scope.Post(func() { a.ws.searchText.Set(strings.Repeat("wide ", 40)) })
	app.Settle()
	long := app.Find("id:search-bar").WindowFrame()
	area := app.Find("id:terminal-area").WindowFrame()
	if long.Size.Width <= short.Size.Width {
		t.Fatalf("the long query is %v wide, the short one %v", long.Size, short.Size)
	}
	if long.Origin.X+long.Size.Width > area.Origin.X+area.Size.Width {
		t.Fatalf("the search bar ends at %v, past its container's %v", long.Origin.X+long.Size.Width, area.Origin.X+area.Size.Width)
	}
}

// TestNewTabInsertAfterActiveTab checks sidebar + and Ctrl+Shift+T insert
// the new tab immediately after the active tab, or at the end when the
// active tab is last.
func TestNewTabInsertAfterActiveTab(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)

	app.Press("id:tab-term-1")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after selecting term-1 = %q", got)
	}
	app.Press("id:new-tab")
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-4", "term-2", "term-3"}) {
		t.Fatalf("order after + = %v, want term-1,term-4,term-2,term-3", got)
	}
	if got := a.ws.active.Get(); got != "term-4" {
		t.Fatalf("active after + = %q, want inserted term-4", got)
	}

	app.Press("id:tab-term-2")
	app.Settle()
	app.Key("ctrl+shift+t")
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-4", "term-2", "term-5", "term-3"}) {
		t.Fatalf("order after Ctrl+Shift+T = %v, want new tab after term-2", got)
	}
	if got := a.ws.active.Get(); got != "term-5" {
		t.Fatalf("active after Ctrl+Shift+T = %q, want inserted term-5", got)
	}

	app.Press("id:tab-term-3")
	app.Settle()
	app.Press("id:new-tab")
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-4", "term-2", "term-5", "term-3", "term-6"}) {
		t.Fatalf("order after + on last tab = %v, want term-6 appended", got)
	}
	if got := a.ws.active.Get(); got != "term-6" {
		t.Fatalf("active after + on last tab = %q, want term-6", got)
	}
}

// TestLaunchNewTabStillAppends checks --new-tab has no current-tab context
// and continues to append the new tab at the end of the target window.
func TestLaunchNewTabStillAppends(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after selecting term-1 = %q", got)
	}
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "--new-tab")})
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3", "term-4"}) {
		t.Fatalf("order after --new-tab = %v, want appended term-4", got)
	}
	if got := a.ws.active.Get(); got != "term-4" {
		t.Fatalf("active after --new-tab = %q, want term-4", got)
	}
}

// assertTabMRU checks w's activation history against want, most recent first.
func assertTabMRU(t *testing.T, w *Workspace, want []string) {
	t.Helper()
	if !equalStrings(w.tabMRU, want) {
		t.Fatalf("tabMRU = %v, want %v", w.tabMRU, want)
	}
}

// markAtPrompt reports a prompt for key's terminal, so its close asks nothing.
func markAtPrompt(t *testing.T, a *App, key string) {
	t.Helper()
	if ts, ok := a.Terminal(key); ok {
		ts.SetAtPrompt(true)
	} else {
		t.Fatalf("no terminal %s", key)
	}
}

// closeTabByButton closes key through its tab-bar close button.
func closeTabByButton(t *testing.T, app *nsgotest.App, a *App, key string) {
	t.Helper()
	markAtPrompt(t, a, key)
	app.Press("id:tab-close-" + key)
	app.Settle()
}

// TestClosingNewTabReturnsToPreviousActive checks the reported bug: a tab
// created after term-1 sits between term-1 and term-2, but closing it
// returns to term-1, the tab active before it, not the one after it.
func TestClosingNewTabReturnsToPreviousActive(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	app.Press("id:new-tab")
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-4", "term-2", "term-3"}) {
		t.Fatalf("order after + = %v, want term-1,term-4,term-2,term-3", got)
	}
	if got := a.ws.active.Get(); got != "term-4" {
		t.Fatalf("active after + = %q, want term-4", got)
	}
	closeTabByButton(t, app, a, "term-4")
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after closing term-4 = %q, want term-1", got)
	}
	if !app.Find("role:tab term-1").Props.Selected {
		t.Fatal("term-1 is not selected after term-4 closes")
	}
	assertTabMRU(t, a.ws, []string{"term-1", "term-3", "term-2"})
}

// TestLaunchNewTabCloseReturnsToPreviousActive checks the appended CLI
// tab closes back to the tab active before it, not its neighbour.
func TestLaunchNewTabCloseReturnsToPreviousActive(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "--new-tab")})
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3", "term-4"}) {
		t.Fatalf("order after --new-tab = %v, want appended term-4", got)
	}
	if got := a.ws.active.Get(); got != "term-4" {
		t.Fatalf("active after --new-tab = %q, want term-4", got)
	}
	closeTabByButton(t, app, a, "term-4")
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after closing term-4 = %q, want term-1, not its positional neighbour", got)
	}
}

// TestCloseNewTabAfterSwitchAwayAndBackReturnsToLastActive switches away
// from a new tab and back before closing it: the tab active just before
// the close is the tab shown next.
func TestCloseNewTabAfterSwitchAwayAndBackReturnsToLastActive(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	app.Press("id:new-tab")
	app.Settle()
	app.Press("id:tab-term-2")
	app.Settle()
	app.Press("id:tab-term-4")
	app.Settle()
	closeTabByButton(t, app, a, "term-4")
	if got := a.ws.active.Get(); got != "term-2" {
		t.Fatalf("active after closing term-4 = %q, want term-2, the last active before it", got)
	}
	if len(a.ws.tabMRU) == 0 || a.ws.tabMRU[0] != "term-2" {
		t.Fatalf("tabMRU after close = %v, want term-2 first", a.ws.tabMRU)
	}
}

// TestClosingChainedNewTabsReturnsInTurn closes two tabs created in a
// chain: each close returns to the tab whose creation activated it.
func TestClosingChainedNewTabsReturnsInTurn(t *testing.T) {
	app, a := start(t, config.Default())
	app.Press("id:new-tab")
	app.Settle()
	app.Press("id:new-tab")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("active after two + presses = %q, want term-3", got)
	}
	closeTabByButton(t, app, a, "term-3")
	if got := a.ws.active.Get(); got != "term-2" {
		t.Fatalf("active after closing term-3 = %q, want term-2", got)
	}
	closeTabByButton(t, app, a, "term-2")
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after closing term-2 = %q, want term-1", got)
	}
}

// TestClosingActiveTabUsesMRUForExistingTabs checks a plain tab that was
// visited earlier wins over the positional neighbour at the end of the bar.
func TestClosingActiveTabUsesMRUForExistingTabs(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	app.Press("id:tab-term-3")
	app.Settle()
	assertTabMRU(t, a.ws, []string{"term-3", "term-1", "term-2"})
	closeTabByButton(t, app, a, "term-3")
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after closing term-3 = %q, want term-1 (positional would pick term-2)", got)
	}
}

// TestRepeatedClosesWalkMRUHistory checks the history shrinks as tabs
// close, so backtracking keeps going through earlier tabs.
func TestRepeatedClosesWalkMRUHistory(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:new-tab")
	app.Settle()
	for _, key := range []string{"term-1", "term-3", "term-2", "term-4"} {
		app.Press("id:tab-" + key)
		app.Settle()
	}
	assertTabMRU(t, a.ws, []string{"term-4", "term-2", "term-3", "term-1"})
	closeTabByButton(t, app, a, "term-4")
	if got := a.ws.active.Get(); got != "term-2" {
		t.Fatalf("active after closing term-4 = %q, want term-2", got)
	}
	assertTabMRU(t, a.ws, []string{"term-2", "term-3", "term-1"})
	closeTabByButton(t, app, a, "term-2")
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("active after closing term-2 = %q, want term-3", got)
	}
	assertTabMRU(t, a.ws, []string{"term-3", "term-1"})
}

// TestClosingInactiveTabPrunesMRU checks closing a background tab leaves
// the active tab alone and drops the closed key, so a later active close
// picks the next surviving tab in history.
func TestClosingInactiveTabPrunesMRU(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:new-tab")
	app.Settle()
	for _, key := range []string{"term-1", "term-4", "term-2"} {
		app.Press("id:tab-" + key)
		app.Settle()
	}
	assertTabMRU(t, a.ws, []string{"term-2", "term-4", "term-1", "term-3"})
	a.ws.scope.Post(func() { a.ws.closeTabNow(a.ws.tab("term-1")) })
	app.Settle()
	if got := a.ws.active.Get(); got != "term-2" {
		t.Fatalf("active after closing inactive term-1 = %q, want term-2 unchanged", got)
	}
	assertTabMRU(t, a.ws, []string{"term-2", "term-4", "term-3"})
	closeTabByButton(t, app, a, "term-2")
	if got := a.ws.active.Get(); got != "term-4" {
		t.Fatalf("active after closing term-2 = %q, want term-4 from history (positional would pick term-3)", got)
	}
}

// TestStartupTabsSeedOnlyFirstTabInMRU checks a fresh multi-tab workspace:
// only the first tab was ever shown, so only it is in the history, and
// closing it falls back to the tab at its index.
func TestStartupTabsSeedOnlyFirstTabInMRU(t *testing.T) {
	t.Run("no prior active falls back positionally", func(t *testing.T) {
		app, a := start(t, config.Default())
		_ = app
		ws := a.newWorkspaceWithTabs(a.ws.scope, config.Default(), []xtterm.StartOptions{{}, {}, {}})
		tabs := ws.tabs.Get()
		if len(tabs) != 3 {
			t.Fatalf("seed tabs = %d, want 3", len(tabs))
		}
		assertTabMRU(t, ws, []string{tabs[0].key})
		first := tabs[0]
		a.ws.scope.Post(func() { ws.closeTabNow(first) })
		app.Settle()
		if got, want := ws.active.Get(), tabs[1].key; got != want {
			t.Fatalf("active after closing first seed = %q, want positional %q", got, want)
		}
		assertTabMRU(t, ws, []string{tabs[1].key})
	})
	t.Run("selecting second then closing it returns to first", func(t *testing.T) {
		app, a := start(t, config.Default())
		_ = app
		ws := a.newWorkspaceWithTabs(a.ws.scope, config.Default(), []xtterm.StartOptions{{}, {}, {}})
		tabs := ws.tabs.Get()
		if len(tabs) != 3 {
			t.Fatalf("seed tabs = %d, want 3", len(tabs))
		}
		second := tabs[1]
		a.ws.scope.Post(func() { ws.selectTab(second) })
		app.Settle()
		assertTabMRU(t, ws, []string{tabs[1].key, tabs[0].key})
		a.ws.scope.Post(func() { ws.closeTabNow(second) })
		app.Settle()
		if got, want := ws.active.Get(), tabs[0].key; got != want {
			t.Fatalf("active after closing second seed = %q, want history %q, not positional %q", got, want, tabs[2].key)
		}
		assertTabMRU(t, ws, []string{tabs[0].key})
	})
}

// TestConfirmCloseCancelAndConfirmFollowMRU checks the confirm dialog:
// cancelling changes neither the active tab nor the history, confirming
// uses the tab active at confirmation time.
func TestConfirmCloseCancelAndConfirmFollowMRU(t *testing.T) {
	t.Run("cancel keeps tab and history, confirm returns to previous", func(t *testing.T) {
		app, a := start(t, config.Default(), nsgotest.PendingAlerts())
		app.Press("id:new-tab")
		app.Settle()
		if ts, ok := a.Terminal("term-2"); ok {
			ts.SetAtPrompt(false)
		}
		before := append([]string(nil), a.ws.tabMRU...)
		app.Press("id:tab-close-term-2")
		app.Settle()
		if len(app.Alerts()) != 1 {
			t.Fatalf("alerts = %d, want 1 pending confirm", len(app.Alerts()))
		}
		app.Answer(0)
		if got := a.ws.active.Get(); got != "term-2" {
			t.Fatalf("active after cancel = %q, want term-2", got)
		}
		assertTabMRU(t, a.ws, before)
		app.Press("id:tab-close-term-2")
		app.Settle()
		if len(app.Alerts()) != 1 {
			t.Fatalf("alerts = %d, want 1 pending confirm on retry", len(app.Alerts()))
		}
		app.Answer(1)
		if app.Exists("id:tab-term-2") {
			t.Fatal("term-2 survived a confirmed close")
		}
		if got := a.ws.active.Get(); got != "term-1" {
			t.Fatalf("active after confirmed close = %q, want term-1", got)
		}
	})
	t.Run("switching away while pending makes the close inactive", func(t *testing.T) {
		app, a := start(t, config.Default(), nsgotest.PendingAlerts())
		app.Press("id:new-tab")
		app.Settle()
		if ts, ok := a.Terminal("term-2"); ok {
			ts.SetAtPrompt(false)
		}
		app.Press("id:tab-close-term-2")
		app.Settle()
		if len(app.Alerts()) != 1 {
			t.Fatalf("alerts = %d, want 1 pending confirm", len(app.Alerts()))
		}
		// A pending alert may block row input; switch through the helper
		// the row would call, so the confirmation-time state is what is
		// asserted either way.
		a.ws.scope.Post(func() { a.ws.selectTab(a.ws.tab("term-1")) })
		app.Settle()
		if got := a.ws.active.Get(); got != "term-1" {
			t.Fatalf("active before answering = %q, want term-1", got)
		}
		app.Answer(1)
		if app.Exists("id:tab-term-2") {
			t.Fatal("term-2 survived a confirmed close")
		}
		if got := a.ws.active.Get(); got != "term-1" {
			t.Fatalf("active after confirmed inactive close = %q, want term-1 unchanged", got)
		}
	})
}

// TestShellExitOfNewTabReturnsToPreviousActive checks a shell exit that
// closes the active new tab through closePanelNow.
func TestShellExitOfNewTabReturnsToPreviousActive(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	app.Press("id:new-tab")
	app.Settle()
	a.ws.scope.Post(func() { a.exited("term-4", 0) })
	app.Settle()
	if app.Exists("id:tab-term-4") {
		t.Fatal("term-4 stayed after its shell exited")
	}
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after term-4 shell exit = %q, want term-1", got)
	}
}

// TestPanelGoneLastPanelReturnsToPreviousActive checks the dock-dropped
// last panel path reaching the same close rule.
func TestPanelGoneLastPanelReturnsToPreviousActive(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	app.Press("id:new-tab")
	app.Settle()
	a.ws.scope.Post(func() { a.ws.panelGone(a.ws.tab("term-4"), "term-4") })
	app.Settle()
	if app.Exists("id:tab-term-4") {
		t.Fatal("term-4 stayed after its last panel went")
	}
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after term-4 panel gone = %q, want term-1", got)
	}
}

// TestClosingOnlyTabClearsActiveAndMRU checks closing a workspace's sole
// tab clears the active tab and the whole history.
func TestClosingOnlyTabClearsActiveAndMRU(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.ws.closeTabNow(a.ws.activeTab()) })
	app.Settle()
	if got := a.ws.active.Get(); got != "" {
		t.Fatalf("active after closing the only tab = %q, want empty", got)
	}
	if a.ws.tabMRU != nil {
		t.Fatalf("tabMRU after closing the only tab = %v, want nil", a.ws.tabMRU)
	}
}

// TestMoveActiveTabUsesMRUInSourceAndDestination checks moving the active
// tab out: the source returns to its most recent survivor, the moved tab
// leads the destination history, and closing it there returns to the
// destination tab active before the move.
func TestMoveActiveTabUsesMRUInSourceAndDestination(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	a.ws.scope.Post(func() { a.addTab(ws2, "") })
	app.Settle()
	a.ws.scope.Post(func() { a.addTab(ws2, "") })
	app.Settle()
	destFirst := ws2.tabs.Get()[0]
	ws2.selectTab(destFirst)
	app.Settle()
	for _, key := range []string{"term-2", "term-4", "term-2"} {
		app.Press("id:tab-" + key)
		app.Settle()
	}
	moved := a.ws.tab("term-2")
	if !a.moveTabTo(moved, a.ws, ws2, 1) {
		t.Fatal("moveTabTo refused moving the active tab")
	}
	app.Settle()
	if got := a.ws.active.Get(); got != "term-4" {
		t.Fatalf("source active after move = %q, want term-4 from history (positional would pick term-3)", got)
	}
	assertTabMRU(t, a.ws, []string{"term-4", "term-3", "term-1"})
	if got := ws2.active.Get(); got != "term-2" {
		t.Fatalf("destination active after move = %q, want term-2", got)
	}
	if len(ws2.tabMRU) == 0 || ws2.tabMRU[0] != "term-2" || ws2.tabMRU[1] != destFirst.key {
		t.Fatalf("destination tabMRU = %v, want moved term-2 ahead of %s", ws2.tabMRU, destFirst.key)
	}
	ws2.scope.Post(func() { ws2.closeTabNow(moved) })
	app.Settle()
	if got, want := ws2.active.Get(), destFirst.key; got != want {
		t.Fatalf("destination active after closing moved tab = %q, want %q from history", got, want)
	}
}

// TestMoveInactiveTabKeepsSourceActiveAndPrunesMRU checks moving a
// background tab out leaves the source active tab alone.
func TestMoveInactiveTabKeepsSourceActiveAndPrunesMRU(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:new-tab")
	app.Settle()
	app.Press("id:tab-term-2")
	app.Settle()
	app.Press("id:tab-term-4")
	app.Settle()
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	destFirst := ws2.tabs.Get()[0]
	moved := a.ws.tab("term-2")
	if !a.moveTabTo(moved, a.ws, ws2, 0) {
		t.Fatal("moveTabTo refused moving the inactive tab")
	}
	app.Settle()
	if got := a.ws.active.Get(); got != "term-4" {
		t.Fatalf("source active after inactive move = %q, want term-4 unchanged", got)
	}
	assertTabMRU(t, a.ws, []string{"term-4", "term-3", "term-1"})
	if got := ws2.active.Get(); got != "term-2" {
		t.Fatalf("destination active after inactive move = %q, want term-2", got)
	}
	assertTabMRU(t, ws2, []string{"term-2", destFirst.key})
}

// TestRefusedMoveLeavesActiveAndMRU checks a refused transfer changes
// neither window's active tab nor history.
func TestRefusedMoveLeavesActiveAndMRU(t *testing.T) {
	app, a := start(t, config.Default())
	_ = app
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	if a.moveTabTo(a.ws.tab("term-2"), a.ws, a.ws, 0) {
		t.Fatal("moveTabTo accepted a same-window move")
	}
	if a.moveTabTo(a.ws.tab("term-2"), ws2, a.ws, 0) {
		t.Fatal("moveTabTo accepted a tab its source does not hold")
	}
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("source active after refused moves = %q, want term-1", got)
	}
	assertTabMRU(t, a.ws, []string{"term-1", "term-3", "term-2"})
	if len(ws2.tabMRU) != 1 || ws2.tabMRU[0] != ws2.tabs.Get()[0].key {
		t.Fatalf("destination tabMRU after refused moves = %v, want only its first tab", ws2.tabMRU)
	}
}

// TestDetachTabToNewWindowLeavesOnlyMovedTabInMRU checks detaching: the
// new window's initial tab is already gone from its history, leaving
// only the moved tab.
func TestDetachTabToNewWindowLeavesOnlyMovedTabInMRU(t *testing.T) {
	app, a := start(t, config.Default())
	a.openWindowFn = func(_ *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
		content(a.ws.scope)
		return &core.Window{}
	}
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	app.Press("id:tab-term-1")
	app.Settle()
	moved := a.ws.tab("term-1")
	if !a.detachTabToNewWindow(moved, a.ws) {
		t.Fatal("detach refused")
	}
	app.Settle()
	var newWS *Workspace
	for _, ws := range a.workspaces {
		if ws != a.ws && len(ws.tabs.Get()) == 1 && ws.tabs.Get()[0] == moved {
			newWS = ws
		}
	}
	if newWS == nil {
		t.Fatal("no detached workspace holds exactly the moved tab")
	}
	assertTabMRU(t, newWS, []string{"term-1"})
	if got := newWS.active.Get(); got != "term-1" {
		t.Fatalf("detached active = %q, want term-1", got)
	}
	if got := a.ws.active.Get(); got != "term-2" {
		t.Fatalf("source active after detach = %q, want term-2", got)
	}
	assertTabMRU(t, a.ws, []string{"term-2"})
}

// TestReorderTabPreservesActiveAndMRU checks reordering the bar changes
// neither the shown tab nor its history, and the next close still uses it.
func TestReorderTabPreservesActiveAndMRU(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	app.Press("id:tab-term-3")
	app.Settle()
	app.Press("id:tab-term-1")
	app.Settle()
	assertTabMRU(t, a.ws, []string{"term-1", "term-3", "term-2"})
	a.ws.scope.Post(func() { a.ws.reorderTab(a.ws.tab("term-3"), 0) })
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-3", "term-1", "term-2"}) {
		t.Fatalf("order after reorder = %v, want term-3,term-1,term-2", got)
	}
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active after reorder = %q, want term-1 unchanged", got)
	}
	assertTabMRU(t, a.ws, []string{"term-1", "term-3", "term-2"})
	closeTabByButton(t, app, a, "term-1")
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("active after closing term-1 = %q, want term-3 from history (positional would pick term-2)", got)
	}
}

// TestTabSwitchShortcuts checks Alt+number jumps to a tab (Alt+9 the last,
// overshoot clamping to it) and Ctrl+PageUp/PageDown cycle, while the
// terminal keeps the keyboard focus.
func TestTabSwitchShortcuts(t *testing.T) {
	app, a := start(t, config.Default())
	app.Press("id:new-tab")
	app.Settle()
	app.Press("id:new-tab")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("active = %q, want term-3", got)
	}
	app.Key("alt+1")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("Alt+1: active = %q, want term-1", got)
	}
	app.Key("alt+9")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("Alt+9: active = %q, want the last tab term-3", got)
	}
	app.Key("alt+2")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-2" {
		t.Fatalf("Alt+2: active = %q, want term-2", got)
	}
	app.Key("ctrl+pagedown")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("Ctrl+PageDown: active = %q, want term-3", got)
	}
	app.Key("ctrl+pageup")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-2" {
		t.Fatalf("Ctrl+PageUp: active = %q, want term-2", got)
	}
	app.Key("alt+8")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("Alt+8 past the end: active = %q, want the last tab term-3", got)
	}
}

// TestSearchBar checks the search button opens the find field, Enter searches
// the active terminal, and Escape closes it.
func TestSearchBar(t *testing.T) {
	app, a := start(t, config.Default())
	if app.Exists("id:search-bar") {
		t.Fatal("the search bar shows at rest")
	}
	// Give the terminal a line the search can find.
	if ts, ok := a.Terminal("term-1"); ok && ts.Term() != nil {
		ts.Term().Feed([]byte("hello from xtty\r\n"))
	}
	app.Press("id:search-toggle")
	app.Settle()
	if !app.Exists("id:search-bar") || !app.Exists("id:search-input") {
		t.Fatal("the search button did not open the search bar")
	}
	if got := app.Find("id:search-input").Input.Placeholder; got != "Search the terminal" {
		t.Fatalf("the search placeholder is %q", got)
	}
	app.Type("id:search-input", "hello")
	if got := app.Find("id:search-input").Text; got != "hello" {
		t.Fatalf("the search field holds %q after typing", got)
	}
	app.Submit("id:search-input")
	app.Settle()
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:search-count") })
	if !app.Exists("id:search-count") {
		t.Fatal("the search bar shows no match count")
	}
	if ts, ok := a.Terminal("term-1"); ok {
		app.WaitUntil(time.Second, func() bool { return ts.Term().SearchStatus().Total > 0 })
	}
	shot(t, app, "search-open")
	app.Key("escape")
	// The bar fades out before it unmounts.
	app.WaitForGone("id:search-bar", 2*time.Second)
	if app.Exists("id:search-bar") {
		t.Fatal("Escape did not close the search bar")
	}
}

// TestSearchInChinese checks the search bar's messages follow the locale.
func TestSearchInChinese(t *testing.T) {
	app, _ := start(t, config.Default(), nsgotest.Locale("zh-CN"))
	app.Press("id:search-toggle")
	app.Settle()
	if got := app.Find("id:search-input").Input.Placeholder; got != "搜索终端内容" {
		t.Fatalf("the Chinese search placeholder is %q", got)
	}
	shot(t, app, "search-zh")
}

// TestNativeWindowControls checks the app draws none of the window's
// caption buttons itself: the platform draws them in the title bar area
// main.go gives it.
func TestNativeWindowControls(t *testing.T) {
	app, _ := start(t, config.Default())
	for _, id := range []string{"window-minimize", "window-maximize", "window-close", "window-controls"} {
		if app.Exists("id:" + id) {
			t.Fatalf("the app draws its own %s control", id)
		}
	}
}

// TestTwoTabsShot captures two tabs, built before the first frame: on the
// Linux target a terminal view that mounts or unmounts after it makes the
// screenshot black (see the report), so a state is built first.
func TestTwoTabsShot(t *testing.T) {
	app, _ := startPrepared(t, config.Default(), func(a *App, cx *core.Scope) {
		a.ws.newTab(config.Default(), "")
	})
	if n := len(tabItems(app)); n != 2 {
		t.Fatalf("two tabs show %d tab items, want 2", n)
	}
	if !app.Exists("id:terminal-term-2") {
		t.Fatal("the second tab's terminal is not shown")
	}
	shot(t, app, "two-tabs")
}

// TestSplitShot captures a split, built before the first frame for the
// same reason.
func TestSplitShot(t *testing.T) {
	app, _ := startPrepared(t, config.Default(), func(a *App, cx *core.Scope) {
		a.split(cx, a.ws, true)
	})
	first := app.Find("id:terminal-term-1").WindowFrame()
	second := app.Find("id:terminal-term-2").WindowFrame()
	if second.Origin.X <= first.Origin.X {
		t.Fatalf("the split is not to the right: first %v, second %v", first, second)
	}
	shot(t, app, "split-right")
}

// TestStartupFailureShowsTheError checks a terminal that cannot start shows
// its error with a restart button instead of a blank pane.
func TestStartupFailureShowsTheError(t *testing.T) {
	cfg := config.Default()
	cfg.Terminal.Shell = []string{"/nonexistent/xtty-no-such-shell"}
	app, _ := start(t, cfg)
	app.Find("id:terminal-error-term-1")
	if !app.Exists("id:restart-terminal-term-1") {
		t.Fatal("the failed terminal has no restart button")
	}
	if !app.Exists("text:The terminal failed to start") {
		t.Fatal("the failed terminal does not say it failed to start")
	}
	shot(t, app, "startup-failure")
}

// TestNewTabStaysOpen checks a new tab, and its shell, are still there after
// a while: a shell that exits would close the tab with the default
// exit_action.
func TestNewTabStaysOpen(t *testing.T) {
	app, _ := start(t, config.Default())
	app.Press("id:new-tab")
	app.Settle()
	time.Sleep(1500 * time.Millisecond)
	app.Settle()
	if n := len(tabItems(app)); n != 2 {
		t.Fatalf("the new tab closed itself: %d tabs left", n)
	}
	if !app.Exists("id:terminal-term-2") {
		t.Fatal("the new tab's terminal is gone")
	}
}

// TestSplitPaneExitKeepsTheOther checks a split's shell exiting closes only
// its pane: the other keeps the tab, as a lone terminal's exit closes its.
func TestSplitPaneExitKeepsTheOther(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	if _, ok := a.Terminal("term-2"); !ok {
		t.Fatal("no second terminal")
	}
	a.ws.scope.Post(func() { a.exited("term-2", 0) })
	app.Settle()
	if app.Exists("id:terminal-term-2") {
		t.Fatal("the exited pane stayed")
	}
	if !app.Exists("id:terminal-term-1") {
		t.Fatal("the other pane went with it")
	}
	if n := len(tabItems(app)); n != 1 {
		t.Fatalf("%d tabs, want 1", n)
	}
}

// TestShortcutsWhileTerminalFocused checks the window's shortcuts pass the
// terminal's own key bindings: with the terminal focused, Ctrl+Shift+T opens
// a tab and Ctrl+Tab moves to the next one.
func TestShortcutsWhileTerminalFocused(t *testing.T) {
	app, _ := start(t, config.Default())
	app.Key("ctrl+shift+t")
	app.Settle()
	if n := len(tabItems(app)); n != 2 {
		t.Fatalf("Ctrl+Shift+T made %d tabs, want 2", n)
	}
	app.Key("ctrl+tab")
	app.Settle()
	if !app.Find("role:tab term-1").Props.Selected {
		t.Fatal("Ctrl+Tab did not move to the first tab")
	}
}

// TestClosingTabEndsItsShell checks closing a tab closes its terminal and
// ends the shell process, not just its view.
func TestClosingTabEndsItsShell(t *testing.T) {
	app, a := start(t, config.Default())
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("the first terminal has no program")
	}
	pid := ts.Term().Pid()
	if pid <= 0 {
		t.Skip("the terminal reports no pid")
	}
	a.ws.scope.Post(func() { a.ws.closeTabNow(a.ws.activeTab()) })
	app.Settle()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the shell process %d outlived its closed tab", pid)
}

// TestCollapsedTitlebar checks the folded window keeps the whole content area
// for the terminal, and a top hover reveals a title bar across the window.
func TestCollapsedTitlebar(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("Same animation timing issue under Xvfb; see AGENTS.md. Run headless instead.")
	}
	app, _ := start(t, config.Default(), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Press("id:tab-bar-toggle")
	app.WaitUntil(2*time.Second, func() bool {
		return !app.Exists("id:tab-bar") || app.Find("id:tab-bar").WindowFrame().Size.Width <= 1
	})
	app.Settle()
	term := app.Find("id:terminal-term-1").WindowFrame()
	win := app.Find("id:workspace").WindowFrame()
	if term.Origin.X != 0 || term.Size.Width != win.Size.Width {
		t.Fatalf("the terminal lost width to hidden chrome: %v in %v", term, win)
	}
	app.Hover("id:titlebar-hot-zone")
	app.Settle()
	bar := app.Find("id:titlebar").WindowFrame()
	if bar.Origin.X != 0 || bar.Origin.Y != 0 || diff(bar.Size.Width, win.Size.Width) > 1 || diff(bar.Size.Height, TitleBarHeight) > 1 {
		t.Fatalf("title bar %v in window %v", bar, win)
	}
	if bg := app.Find("id:titlebar").Style.Background; bg == core.Transparent {
		t.Fatal("the folded title bar is transparent over the terminal")
	}
	app.Hover("id:terminal-term-1")
	app.Settle()
	if app.Exists("id:titlebar") {
		t.Fatal("the title bar stayed after the pointer left the top")
	}
}

// TestSplitPaneCtrlDClosesPane checks the shell's Ctrl+D in a split removes
// that pane, rather than leaving its "[Process exited]" screen in place.
func TestSplitPaneCtrlDClosesPane(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	ts, ok := a.Terminal("term-2")
	if !ok || ts.Term() == nil {
		t.Fatal("no second terminal")
	}
	time.Sleep(1 * time.Second)
	app.Settle()
	if !ts.Term().SendKey("ctrl+d") {
		t.Fatal("the terminal did not encode Ctrl+D")
	}
	time.Sleep(500 * time.Millisecond)
	app.Settle()
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:terminal-term-2") })
	if app.Exists("id:terminal-term-2") {
		t.Fatal("the exited split pane stayed")
	}
}

// TestInactiveSplitPaneExitClosesIt checks a split pane that is not the
// active one still closes when its shell exits.
func TestInactiveSplitPaneExitClosesIt(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	time.Sleep(500 * time.Millisecond)
	ts.Term().SendKey("ctrl+d")
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:terminal-term-1") })
	if app.Exists("id:terminal-term-1") {
		t.Fatal("the exited inactive pane stayed")
	}
	if !app.Exists("id:terminal-term-2") {
		t.Fatal("the other pane went with it")
	}
}

// TestLastPaneCtrlDClosesTab checks the last pane's shell exit closes its
// tab and window instead of leaving "[Process exited]" on screen.
func TestLastPaneCtrlDClosesTab(t *testing.T) {
	app, a := start(t, config.Default())
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	time.Sleep(500 * time.Millisecond)
	ts.Term().SendKey("ctrl+d")
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:terminal-term-1") })
	if app.Exists("id:terminal-term-1") {
		t.Fatal("the exited last pane stayed")
	}
}

// TestContextMenuSplitPaneExitClosesIt checks a pane created from the
// context menu is in its tab's panel map, so its exit closes it like any
// other pane.
func TestContextMenuSplitPaneExitClosesIt(t *testing.T) {
	app, a := start(t, config.Default())
	app.RightClick("id:terminal-term-1")
	app.Settle()
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:split-right-menu-term-1") })
	app.Press("id:split-right-menu-term-1")
	app.Settle()
	if _, ok := a.Terminal("term-2"); !ok {
		t.Fatal("no second terminal")
	}
	a.ws.scope.Post(func() { a.exited("term-2", 0) })
	app.Settle()
	if app.Exists("id:terminal-term-2") {
		t.Fatal("the exited hover-created pane stayed")
	}
}

// TestSplitDownPaneCtrlDClosesPane reproduces Ctrl+D in a pane split down:
// the exited pane must disappear, not keep its "[Process exited]" screen.
func TestSplitDownPaneCtrlDClosesPane(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, false) })
	app.Settle()
	ts, ok := a.Terminal("term-2")
	if !ok || ts.Term() == nil {
		t.Fatal("no second terminal")
	}
	time.Sleep(1 * time.Second)
	app.Settle()
	if !ts.Term().SendKey("ctrl+d") {
		t.Fatal("the terminal did not encode Ctrl+D")
	}
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:terminal-term-2") })
	if app.Exists("id:terminal-term-2") {
		t.Fatal("the exited split-down pane stayed")
	}
}

// TestContextMenuSplitDownCtrlDClosesPane follows the reported steps: split
// down from the context menu, then Ctrl+D in the new pane.
func TestContextMenuSplitDownCtrlDClosesPane(t *testing.T) {
	app, a := start(t, config.Default())
	app.RightClick("id:terminal-term-1")
	app.Settle()
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:split-down-menu-term-1") })
	app.Press("id:split-down-menu-term-1")
	app.Settle()
	ts, ok := a.Terminal("term-2")
	if !ok || ts.Term() == nil {
		t.Fatal("no second terminal")
	}
	time.Sleep(1 * time.Second)
	app.Settle()
	if !ts.Term().SendKey("ctrl+d") {
		t.Fatal("the terminal did not encode Ctrl+D")
	}
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:terminal-term-2") })
	if app.Exists("id:terminal-term-2") {
		t.Fatal("the exited split-down pane stayed")
	}
}

// TestQuickFailureFollowsClose checks a program that exits right away with a
// failure follows exit_action=close: the old quick-failure guard kept it, so
// Ctrl+D at a prompt could leave "[Process exited]" on screen.
func TestQuickFailureFollowsClose(t *testing.T) {
	cfg := config.Default()
	cfg.Terminal.Shell = []string{"/bin/sh", "-c", "exit 7"}
	app, _ := start(t, cfg)
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:terminal-term-1") })
	if app.Exists("id:terminal-term-1") {
		t.Fatal("the quick failure stayed although exit_action is close")
	}
}

// TestSplitDirections checks the four context-menu directions place the new
// pane on the named side of the pane they were opened on.
func TestSplitDirections(t *testing.T) {
	for _, c := range []struct {
		place core.Placement
		ok    func(first, second core.Bounds) bool
		name  string
	}{
		{core.PlaceLeft, func(first, second core.Bounds) bool { return second.Origin.X < first.Origin.X }, "left"},
		{core.PlaceRight, func(first, second core.Bounds) bool { return second.Origin.X > first.Origin.X }, "right"},
		{core.PlaceTop, func(first, second core.Bounds) bool { return second.Origin.Y < first.Origin.Y }, "top"},
		{core.PlaceBottom, func(first, second core.Bounds) bool { return second.Origin.Y > first.Origin.Y }, "bottom"},
	} {
		t.Run(c.name, func(t *testing.T) {
			app, a := start(t, config.Default())
			a.ws.scope.Post(func() { a.splitPaneAt(a.ws.scope, a.ws, a.ws.activeTab(), "term-1", c.place) })
			app.Settle()
			first := app.Find("id:terminal-term-1").WindowFrame()
			second := app.Find("id:terminal-term-2").WindowFrame()
			if !c.ok(first, second) {
				t.Fatalf("%s split: first %v, second %v", c.name, first, second)
			}
		})
	}
}

// TestProgramNotification checks OSC 9 reaches the system's notifications
// with the terminal's title when the program names none.
func TestProgramNotification(t *testing.T) {
	app, a := start(t, config.Default())
	app.GrantPermission(core.PermissionNotifications)
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	ts.Term().Feed([]byte("\x1b]9;build finished\x07"))
	app.WaitUntil(2*time.Second, func() bool { return len(app.Notifications) > 0 })
	if len(app.Notifications) == 0 {
		t.Fatal("the notification did not reach the system")
	}
	n := app.Notifications[0]
	if n.Title != "~" || n.Body != "build finished" {
		t.Fatalf("notification = %+v, want title ~ and body", n)
	}
}

// TestMaterialClearsOpaqueChrome checks that an active window material leaves
// the workspace and pane clear, so the material can show through.
func TestMaterialClearsOpaqueChrome(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("Xvfb has no compositor, so the platform reports no material")
	}
	app, _ := start(t, config.Default(), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, WindowMaterial: core.WindowMaterialMica,
	}))
	if bg := app.Find("id:workspace").Style.Background; bg != core.Transparent {
		t.Fatalf("the workspace background is %v, want transparent", bg)
	}
	if bg := app.Find("id:pane-term-1").Style.Background; bg != core.Transparent {
		t.Fatalf("the pane background is %v, want transparent", bg)
	}
}

// TestSplitCards checks a split has no pane header and that closing back to
// one pane returns the terminal to the full area.
func TestSplitCards(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	if app.Exists("id:pane-header-term-1") {
		t.Fatal("the first pane has a header")
	}
	if app.Find("id:pane-term-1").Style.Clip == false {
		t.Fatal("the split card does not clip its terminal")
	}
	first := app.Find("id:terminal-term-1").WindowFrame()
	second := app.Find("id:terminal-term-2").WindowFrame()
	if gap := second.Origin.X - (first.Origin.X + first.Size.Width); gap < 6 {
		t.Fatalf("the split cards have no gap: first %v, second %v", first, second)
	}
	shot(t, app, "split-cards")
	a.ws.scope.Post(func() { a.exited("term-2", 0) })
	app.Settle()
	term := app.Find("id:terminal-term-1").WindowFrame()
	cards := app.Find("id:terminal-area").WindowFrame()
	if term.Origin != cards.Origin || term.Size != cards.Size {
		t.Fatalf("the last pane %v does not fill the area %v", term, cards)
	}
}

// TestCursorStyleHotSwitch checks applying a new cursor_style changes live
// terminals in place: output from before the switch stays on screen (the
// terminal was not restarted), and the shell still answers afterwards.
func TestCursorStyleHotSwitch(t *testing.T) {
	app, a := start(t, config.Default())
	ts, ok := a.sessions.Get("term-1")
	if !ok {
		t.Fatal("no session term-1")
	}
	typeLine := func(s string) {
		for _, r := range s {
			k := string(r)
			if r == ' ' {
				k = "space"
			}
			if !ts.Term().SendKey(k) {
				t.Fatalf("SendKey(%q) refused", k)
			}
		}
		if !ts.Term().SendKey("enter") {
			t.Fatal("SendKey(enter) refused")
		}
	}
	typeLine("echo BEFORE42")
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(ts.Term().Text(), "BEFORE42") })
	cfg := a.cfgValue
	cfg.Terminal.CursorStyle = "bar"
	a.SetConfig(cfg)
	app.Settle()
	if !strings.Contains(ts.Term().Text(), "BEFORE42") {
		t.Fatal("the switch restarted the terminal: earlier output is gone")
	}
	typeLine("echo AFTER42")
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(ts.Term().Text(), "AFTER42") })
}

// TestSearchBarReducedMotion checks the bar appears and goes at once when
// the user prefers reduced motion: no slide, no fade-out tail.
func TestSearchBarReducedMotion(t *testing.T) {
	app, _ := start(t, config.Default(), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Press("id:search-toggle")
	app.Settle()
	if !app.Exists("id:search-bar") {
		t.Fatal("the search bar did not open")
	}
	app.Press("id:search-close")
	app.Settle()
	if app.Exists("id:search-bar") {
		t.Fatal("the search bar lingered after close under reduced motion")
	}
}

// TestSplitPaneAcceptsInputAtOnce checks the new split pane takes the
// keyboard immediately, while it is still fading in: what is typed lands in
// the new terminal and runs there.
func TestSplitPaneAcceptsInputAtOnce(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	ts, ok := a.Terminal("term-2")
	if !ok {
		t.Fatal("the split made no term-2")
	}
	for _, r := range "echo SPLIT42" {
		k := string(r)
		if r == ' ' {
			k = "space"
		}
		if !ts.Term().SendKey(k) {
			t.Fatalf("SendKey(%q) refused", k)
		}
	}
	if !ts.Term().SendKey("enter") {
		t.Fatal("SendKey(enter) refused")
	}
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(ts.Term().Text(), "SPLIT42") })
}

// TestSplitFocusReturnsToCreator checks a split pane that exits hands the
// keyboard to the pane it was split from: term-3 was split from term-2, so
// term-3's exit activates term-2, not the layout's first pane.
func TestSplitFocusReturnsToCreator(t *testing.T) {
	app, a := start(t, config.Default())
	split := func() {
		a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
		app.Settle()
	}
	split() // term-2, split from term-1
	split() // term-3, split from term-2
	tab := a.ws.activeTab()
	if got := tab.activePanel.Get(); got != "term-3" {
		t.Fatalf("active = %q, want term-3 after the second split", got)
	}
	exit := func(key string) {
		a.ws.scope.Post(func() { a.exited(key, 0) })
		app.Settle()
	}
	exit("term-3")
	if got := tab.activePanel.Get(); got != "term-2" {
		t.Fatalf("after term-3 exits active = %q, want its creator term-2", got)
	}
	exit("term-2")
	if got := tab.activePanel.Get(); got != "term-1" {
		t.Fatalf("after term-2 exits active = %q, want its creator term-1", got)
	}
}

// TestSplitFocusClimbsPastExitedCreator checks the best-effort climb: when
// term-2 (term-3's creator) exits first, term-3's later exit lands on
// term-1, the nearest surviving ancestor.
func TestSplitFocusClimbsPastExitedCreator(t *testing.T) {
	app, a := start(t, config.Default())
	for range 2 {
		a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
		app.Settle()
	}
	tab := a.ws.activeTab()
	exit := func(key string) {
		a.ws.scope.Post(func() { a.exited(key, 0) })
		app.Settle()
	}
	exit("term-2")
	if got := tab.activePanel.Get(); got != "term-3" {
		t.Fatalf("after inactive term-2 exits active = %q, want term-3 kept", got)
	}
	exit("term-3")
	if got := tab.activePanel.Get(); got != "term-1" {
		t.Fatalf("after term-3 exits active = %q, want term-1 past its dead creator", got)
	}
}

// TestSplitFocusFallbackWhenChainGone checks that with every creator gone,
// the layout's first surviving pane takes the keyboard instead of a stale
// or empty key.
func TestSplitFocusFallbackWhenChainGone(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) }) // term-2 from term-1
	app.Settle()
	tab := a.ws.activeTab()
	// term-3 split from term-1 while term-2 holds the focus.
	a.ws.scope.Post(func() { a.splitPaneAt(a.ws.scope, a.ws, tab, "term-1", core.PlaceRight) })
	app.Settle()
	exit := func(key string) {
		a.ws.scope.Post(func() { a.exited(key, 0) })
		app.Settle()
	}
	exit("term-1")
	exit("term-3")
	if got := tab.activePanel.Get(); got != "term-2" {
		t.Fatalf("active = %q, want the only survivor term-2", got)
	}
}

// TestNearestInDirection checks the geometric ranking on synthetic rects:
// overlapping panes beat nearer disjoint ones, then gap, then centre
// distance; at the edge there is no wrap.
func TestNearestInDirection(t *testing.T) {
	rect := func(x, y, w, h float32) core.Bounds {
		return core.Bounds{Origin: core.Point{X: core.Points(x), Y: core.Points(y)}, Size: core.Size{Width: core.Points(w), Height: core.Points(h)}}
	}
	frames := map[string]core.Bounds{
		"cur":           rect(0, 100, 100, 100),
		"near-disjoint": rect(100, 260, 100, 40),
		"far-overlap":   rect(200, 100, 100, 100),
		"near-overlap":  rect(100, 0, 100, 300),
	}
	if got := nearestInDirection(frames, "cur", 1, 0); got != "near-overlap" {
		t.Fatalf("right = %q, want near-overlap", got)
	}
	delete(frames, "near-overlap")
	if got := nearestInDirection(frames, "cur", 1, 0); got != "far-overlap" {
		t.Fatalf("right without near-overlap = %q, want far-overlap (overlap beats the nearer disjoint pane)", got)
	}
	if got := nearestInDirection(frames, "cur", 0, 1); got != "near-disjoint" {
		t.Fatalf("down = %q, want near-disjoint", got)
	}
	if got := nearestInDirection(frames, "far-overlap", 1, 0); got != "" {
		t.Fatalf("right of the rightmost = %q, want none (no wrap)", got)
	}
	if got := nearestInDirection(frames, "cur", -1, 0); got != "" {
		t.Fatalf("left of the leftmost = %q, want none", got)
	}
	// Exact ties go to the smaller key, never to map order.
	delete(frames, "far-overlap")
	delete(frames, "near-disjoint")
	frames["bbb"] = rect(100, 100, 100, 100)
	frames["aaa"] = rect(100, 100, 100, 100)
	if got := nearestInDirection(frames, "cur", 1, 0); got != "aaa" {
		t.Fatalf("tied right = %q, want aaa", got)
	}
}

// TestDirectionalFocusMovesGeometrically checks Alt+arrows walk a real
// split layout by geometry: up and down inside the right column, left to
// the tall pane, and no wrap at the edges.
func TestDirectionalFocusMovesGeometrically(t *testing.T) {
	app, a := start(t, config.Default())
	tab := a.ws.activeTab()
	a.ws.scope.Post(func() { a.splitPaneAt(a.ws.scope, a.ws, tab, "term-1", core.PlaceRight) })
	app.Settle()
	a.ws.scope.Post(func() { a.splitPaneAt(a.ws.scope, a.ws, tab, "term-2", core.PlaceBottom) })
	app.Settle()
	active := func() string { return tab.activePanel.Get() }
	if got := active(); got != "term-3" {
		t.Fatalf("active = %q, want term-3 after splitting it", got)
	}
	key := func(name, want string) {
		app.Key(name)
		app.Settle()
		if got := active(); got != want {
			t.Fatalf("%s: active = %q, want %q", name, got, want)
		}
	}
	key("ctrl+alt+up", "term-2")
	key("ctrl+alt+left", "term-1")
	// Both right neighbours are equidistant from the tall pane; the
	// smaller key wins the tie.
	key("ctrl+alt+right", "term-2")
	key("ctrl+alt+down", "term-3")
	// No wrap at the right edge, and nothing below the tall pane.
	key("ctrl+alt+right", "term-3")
	key("ctrl+alt+left", "term-1")
	key("ctrl+alt+down", "term-1")
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestSidebarInnerFadeResting checks the sliding contents' fade at rest:
// fully shown while the bar is open, faded out once folded (reduced motion
// makes the fold instant, so the end states are exact).
func TestSidebarInnerFadeResting(t *testing.T) {
	app, _ := start(t, config.Default(), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	inner := func() *nsgotest.View { return app.Find("id:tab-bar-inner") }
	if got := inner().Style.Opacity; got != 1 {
		t.Fatalf("open bar inner opacity = %v, want 1", got)
	}
	if got := inner().Style.Transform.TranslateX; got != 0 {
		t.Fatalf("open bar inner drift = %v, want 0", got)
	}
	// The folded end of the fade cannot be queried (a zero-width bar's
	// views are not mounted), so the curve itself is checked directly.
	for _, tc := range []struct {
		frac    float32
		opacity float32
		drift   core.Points
	}{
		{0, 0, -20},
		{0.5, 0.625, -10},
		{0.8, 1, -4},
		{1, 1, 0},
	} {
		o, d := sidebarInnerFade(tc.frac)
		if absf(o-tc.opacity) > 0.001 || absf(float32(d-tc.drift)) > 0.01 {
			t.Errorf("sidebarInnerFade(%v) = (%v, %v), want (%v, %v)", tc.frac, o, d, tc.opacity, tc.drift)
		}
	}
}

// TestClampBarWidth checks a dragged sidebar width stays between its
// usable minimum and its sane maximum.
func TestClampBarWidth(t *testing.T) {
	for _, tc := range []struct {
		in   core.Points
		want core.Points
	}{
		{0, tabBarMinWidth},
		{100, tabBarMinWidth},
		{180, 180},
		{400, 400},
		{900, tabBarMaxWidth},
	} {
		if got := clampBarWidth(tc.in); got != tc.want {
			t.Errorf("clampBarWidth(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// TestSidebarWidthDragAndReset checks dragging the sidebar's edge handle
// resizes it live, and double-clicking the handle restores the default
// width.
func TestSidebarWidthDragAndReset(t *testing.T) {
	app, a := start(t, config.Default())
	if got := a.ws.barWidthSig.Get(); got != tabBarWidth {
		t.Fatalf("initial width = %v, want %v", got, core.Points(tabBarWidth))
	}
	before := app.Find("id:tab-bar").WindowFrame().Size.Width
	// Press the handle (its right edge, 8pt wide) and pull 88pt right into
	// the terminal area, then let go.
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.HoverAt("id:terminal-area", core.Point{X: 84, Y: 100})
	app.MouseUpAt("id:terminal-area", core.Point{X: 84, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if got := a.ws.barWidthSig.Get(); got != tabBarWidth+88 {
		t.Fatalf("after drag width = %v, want %v", got, float32(tabBarWidth)+88)
	}
	if got := app.Find("id:tab-bar").WindowFrame().Size.Width; got-before != 88 {
		t.Fatalf("tab bar grew by %v, want 88", got-before)
	}
	if got := a.ws.hudText.Get(); got != "" {
		t.Fatalf("sidebar drag flashed size HUD %q, want none", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("sidebar drag announced %q, want none", app.Announced)
	}
	// A double click on the handle puts the default width back.
	for range 2 {
		app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
		app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	}
	app.Settle()
	if got := a.ws.barWidthSig.Get(); got != tabBarWidth {
		t.Fatalf("after double click width = %v, want %v", got, core.Points(tabBarWidth))
	}
	if got := a.ws.hudText.Get(); got != "" {
		t.Fatalf("sidebar reset flashed size HUD %q, want none", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("sidebar reset announced %q, want none", app.Announced)
	}
}

// TestPaneFadeSurvivesThemeFlip checks the first pane still fades in when
// the theme flips right after startup, rebuilding the window in the same
// breath: the fade-in is queued on the workspace scope, which the rebuild
// does not discard, so the pane does not stay invisible.
func TestPaneFadeSurvivesThemeFlip(t *testing.T) {
	cfg := config.Default()
	cfg.Appearance.Theme = "dark"
	app, a := start(t, cfg)
	app.Settle()
	if got := app.Find("id:pane-term-1").Style.Opacity; got != 1 {
		t.Fatalf("first pane opacity = %v, want 1 after its fade-in", got)
	}
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	if got := app.Find("id:pane-term-2").Style.Opacity; got != 1 {
		t.Fatalf("split pane opacity = %v, want 1 after its fade-in", got)
	}
	if got := app.Find("id:pane-term-1").Style.Opacity; got != unfocusedOpacity {
		t.Fatalf("unfocused pane opacity = %v, want %v", got, unfocusedOpacity)
	}
}

// TestSplitSpacingUnified checks the split geometry shares the sidebar's
// spacing (tabBarPadding) end to end: cards sit that far from the window
// edge and that far from each other, on both axes.
func TestSplitSpacingUnified(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	area := app.Find("id:terminal-area").WindowFrame()
	p1 := app.Find("id:pane-term-1").WindowFrame()
	p2 := app.Find("id:pane-term-2").WindowFrame()
	want := core.Points(tabBarPadding)
	gaps := map[string]core.Points{
		"left":    p1.Origin.X - area.Origin.X,
		"between": p2.Origin.X - (p1.Origin.X + p1.Size.Width),
		"right":   area.Origin.X + area.Size.Width - (p2.Origin.X + p2.Size.Width),
		"top":     p1.Origin.Y - area.Origin.Y,
		"bottom":  area.Origin.Y + area.Size.Height - (p1.Origin.Y + p1.Size.Height),
	}
	for name, got := range gaps {
		if got != want {
			t.Errorf("%s spacing = %v, want %v (tabBarPadding)", name, got, want)
		}
	}
}

// tabOrder returns the tab keys in bar order.
func tabOrder(app *nsgotest.App) []string {
	var out []string
	for _, v := range tabItems(app) {
		out = append(out, v.Props.Label)
	}
	return out
}

// threeTabs opens two more tabs so the bar holds term-1..term-3.
func threeTabs(t *testing.T, app *nsgotest.App, a *App) {
	t.Helper()
	for range 2 {
		a.ws.scope.Post(func() { a.addTab(a.ws, "") })
		app.Settle()
	}
}

// assertNoDragState checks the main window has no press snapshot, live
// session, ghost row or insertion state left after a drag ends.
func assertNoDragState(t *testing.T, a *App) {
	t.Helper()
	if a.ws.dragTab != nil || a.ws.dragActive || a.ws.dragSess != nil || a.ws.dragKey.Get() != "" {
		t.Fatalf("drag state remains: tab=%v active=%v sess=%v key=%q", a.ws.dragTab, a.ws.dragActive, a.ws.dragSess, a.ws.dragKey.Get())
	}
}

// workspaceOfTab returns the live workspace currently owning tab, or nil.
func workspaceOfTab(a *App, tab *Tab) *Workspace {
	for _, ws := range a.workspaces {
		if ws.tab(tab.key) == tab {
			return ws
		}
	}
	return nil
}

// mustLaunchPayload parses and encodes CLI arguments as a LaunchData payload.
func mustLaunchPayload(t *testing.T, args ...string) []byte {
	t.Helper()
	req, ok, err := xtlaunch.Parse(args)
	if err != nil || !ok {
		t.Fatalf("Parse(%q) = %+v, %v, %v", args, req, ok, err)
	}
	data, err := req.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// tabWantedDir returns the directory the tab's first terminal was started in.
func tabWantedDir(t *testing.T, a *App, tab *Tab) string {
	t.Helper()
	ts, ok := a.Terminal(tab.activePanel.Get())
	if !ok {
		t.Fatalf("no terminal for tab %s", tab.key)
	}
	return ts.WantedDir()
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTabDragReorders checks dragging a tab past its neighbour starts the
// desktop drag session past the threshold, reorders the bar through the
// value-drop path, leaves the active tab alone, and clears all drag state.
func TestTabDragReorders(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order before drag = %v", got)
	}
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	if d.Type() != tabDragType || string(d.Data()) != "term-1" || d.Actions() != core.DragActionMove {
		t.Fatalf("drag metadata = %q %q %v, want %q term-1 move", d.Type(), d.Data(), d.Actions(), tabDragType)
	}
	// Below term-2's centre (58), above term-3's (98): lands between them.
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: 80})
	res := d.DropAt(nil, "id:tab-list", core.Point{X: 20, Y: 80})
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragMoved, Reason: desktop.DragEndCompleted}) {
		t.Fatalf("drop result = %+v, want moved/completed", res)
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-2", "term-1", "term-3"}) {
		t.Fatalf("order after drag = %v, want term-1 swapped with term-2", got)
	}
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("active = %q, want term-3 (the drop must not select the dragged tab)", got)
	}
	assertNoDragState(t, a)
	// A click after the drop selects normally (the desktop drag consumed
	// the old press, so no synthetic press needs swallowing).
	app.Press("id:tab-term-1")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active = %q after click, want term-1", got)
	}
}

// TestTabDragMovesToAnotherWindow drives a real two-window desktop drag:
// moving over the target shows its mirror ghost and insertion slot, and
// dropping moves the tab there while clearing source and target state.
func TestTabDragMovesToAnotherWindow(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	threeTabs(t, app, a)
	app.Post(func() { a.newWindow() })
	app.Settle()
	if len(a.workspaces) != 2 {
		t.Fatalf("workspaces = %d after newWindow, want 2", len(a.workspaces))
	}
	srcTab := a.ws.tabs.Get()[0]
	ws2 := a.workspaces[1]
	target := app.Surface("index:1")
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	d.MoveToPoint(target, "id:tab-list", core.Point{X: 20, Y: 40})
	app.Settle()
	if ws2.dragGhost.Get() == nil || ws2.dragInSlot.Get() < 0 {
		t.Fatalf("target hover state = ghost %v slot %d, want both set", ws2.dragGhost.Get(), ws2.dragInSlot.Get())
	}
	if a.ws.dragGhost.Get() != nil {
		t.Fatal("source window showed a target ghost")
	}
	res := d.DropAt(target, "id:tab-list", core.Point{X: 20, Y: 40})
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragMoved, Reason: desktop.DragEndCompleted}) {
		t.Fatalf("cross-window drop result = %+v, want moved/completed", res)
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-2", "term-3"}) {
		t.Fatalf("source order after move = %v, want term-2,term-3", got)
	}
	if workspaceOfTab(a, srcTab) != ws2 {
		t.Fatal("dragged tab did not land in the target window")
	}
	if got := ws2.active.Get(); got != srcTab.key {
		t.Fatalf("target active = %q, want %q", got, srcTab.key)
	}
	if ws2.dragGhost.Get() != nil || ws2.dragInSlot.Get() != -1 {
		t.Fatalf("target hover survived drop: ghost=%v slot=%d", ws2.dragGhost.Get(), ws2.dragInSlot.Get())
	}
	assertNoDragState(t, a)
}

// TestTabDragLoneTabClosesSourceWindow drives moving a window's only tab
// to another real window and checks the emptied source window is asked to
// close.
func TestTabDragLoneTabClosesSourceWindow(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	app.Post(func() { a.newWindow() })
	app.Settle()
	if len(a.workspaces) != 2 {
		t.Fatalf("workspaces = %d after newWindow, want 2", len(a.workspaces))
	}
	srcSurface := app.Surface("index:0")
	tab := a.ws.tabs.Get()[0]
	target := app.Surface("index:1")
	ws2 := a.workspaces[1]
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-1", core.Point{X: 30, Y: 18})
	d := app.ValueDrag()
	d.MoveToPoint(target, "id:tab-list", core.Point{X: 20, Y: 20})
	res := d.DropAt(target, "id:tab-list", core.Point{X: 20, Y: 20})
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragMoved, Reason: desktop.DragEndCompleted}) {
		t.Fatalf("drop result = %+v, want moved/completed", res)
	}
	if got := len(a.ws.tabs.Get()); got != 0 {
		t.Fatalf("source tabs = %d after moving its only tab, want 0", got)
	}
	if got := workspaceOfTab(a, tab); got != ws2 {
		t.Fatal("moved tab did not land in the target window")
	}
	closed := false
	for _, req := range srcSurface.Window() {
		if req.Action == nsgotest.WindowClose {
			closed = true
		}
	}
	if !closed {
		t.Fatal("emptied source window was not asked to close")
	}
	assertNoDragState(t, a)
}

// TestTabDragThreshold checks a press starts the desktop drag only once it
// moves past the threshold in any direction (horizontal counts too), and a
// cancel ends the session without moving the tab.
func TestTabDragThreshold(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-1", core.Point{X: 23, Y: 18})
	if app.ActiveValueDrag() != nil {
		t.Fatal("drag started below the threshold")
	}
	app.HoverAt("id:tab-term-1", core.Point{X: 30, Y: 18})
	d := app.ValueDrag()
	d.Cancel()
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after cancel = %v, want unchanged", got)
	}
	assertNoDragState(t, a)
}

// TestStaleDragEndIgnored checks an old drag session's OnEnd cannot clear
// a newer drag on the same tab: the finish token must match.
func TestStaleDragEndIgnored(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	app.ValueDrag()
	w := a.ws
	tab, token := w.dragTab, w.dragSeq
	if tab == nil || token == 0 {
		t.Fatal("setup: drag did not start")
	}
	w.finishTabDrag(tab, token+1, desktop.DragResult{Operation: desktop.DragCancelled, Reason: desktop.DragEndNoTarget})
	if w.dragTab != tab || !w.dragActive || w.dragSeq != token {
		t.Fatalf("stale OnEnd cleared current drag: tab=%v active=%v seq=%d want %d", w.dragTab, w.dragActive, w.dragSeq, token)
	}
	app.ValueDrag().Cancel()
	app.Settle()
	assertNoDragState(t, a)
}

// TestTabDragEscapeCancels checks the window's Escape binding cancels a
// live drag session through the app-level teardown path without moving the
// tab.
func TestTabDragEscapeCancels(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	// With the search field focused, headless Escape reaches the window key
	// binding (a focused terminal consumes it before the binding in tests).
	app.Press("id:search-toggle")
	app.Settle()
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: 80})
	app.Key("escape")
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after Escape = %v, want unchanged", got)
	}
	assertNoDragState(t, a)
	if app.ActiveValueDrag() != nil {
		t.Fatal("Escape left the desktop drag session active")
	}
	if !app.Exists("id:search-bar") {
		t.Fatal("Escape closed the search bar before handling the drag")
	}
}

// TestTabDragCloseZoneNoSnapshot checks a press on the close button area
// never snapshots a drag (it is the close button's own press).
func TestTabDragCloseZoneNoSnapshot(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.MouseDownAt("id:tab-term-1", core.Point{X: 150, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	app.MouseUpAt("id:tab-term-3", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after close-zone press = %v, want unchanged", got)
	}
	assertNoDragState(t, a)
}

// TestTabClickStillSelects checks a below-threshold press on a tab is a
// click, not a drag: it selects without reordering.
func TestTabClickStillSelects(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.Press("id:tab-term-1")
	app.Settle()
	if got := a.ws.active.Get(); got != "term-1" {
		t.Fatalf("active = %q, want term-1 after click", got)
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after click = %v, want unchanged", got)
	}
}

// TestTabMiddleClickCloses checks middle-clicking a tab closes it without
// selecting it, and a focus-loss synthetic release (Clicks 0) does not.
func TestTabMiddleClickCloses(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)

	// Confirm_close already covers running programs, so a middle click on
	// one asks first instead of closing it directly.
	for _, key := range []string{"term-1", "term-2", "term-3"} {
		if ts, ok := a.Terminal(key); ok {
			ts.SetAtPrompt(false)
		}
	}
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonMiddle)
	app.MouseUpAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonMiddle)
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after middle-clicking a running tab = %v, want unchanged", got)
	}

	for _, key := range []string{"term-1", "term-2", "term-3"} {
		if ts, ok := a.Terminal(key); ok {
			ts.SetAtPrompt(true)
		}
	}

	// A middle press followed by focus loss synthesizes a release with
	// Clicks 0; it is not a click and must leave the tab alone.
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonMiddle)
	app.BlurWindow()
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after focus loss = %v, want unchanged", got)
	}

	// Moving off the row before release cancels the click, as it does
	// for a left-button tab drag.
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonMiddle)
	app.MouseUpAt("id:terminal-area", core.Point{X: 300, Y: 500}, core.MouseButtonMiddle)
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after off-tab release = %v, want unchanged", got)
	}

	// Middle-clicking a background tab closes it without making it active.
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonMiddle)
	app.MouseUpAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonMiddle)
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-2", "term-3"}) {
		t.Fatalf("order after middle click = %v, want term-1 closed", got)
	}
	if got := a.ws.active.Get(); got != "term-3" {
		t.Fatalf("active = %q after middle click, want term-3", got)
	}
	if a.ws.dragTab != nil || a.ws.dragActive {
		t.Fatal("middle click started a tab drag")
	}
}

// TestTabRowOptsOutOfWindowDrag pins the tab row's WindowDragOff: the tab
// list is WindowDragOn (its blank room drags the window), so a row that
// loses this declaration lets a press on a tab move the window and kills
// tab dragging.
func TestTabRowOptsOutOfWindowDrag(t *testing.T) {
	app, _ := start(t, config.Default())
	items := tabItems(app)
	if len(items) == 0 {
		t.Fatal("no tab items")
	}
	for _, v := range items {
		if v.Props.WindowDrag != core.WindowDragOff {
			t.Errorf("tab row %s: WindowDrag = %v, want WindowDragOff", v.Props.TestID, v.Props.WindowDrag)
		}
	}
}

// TestTabDragCancelKeepsOrder checks cancelling a live drag (for example
// Escape at the platform level) clears every drag state without moving
// the tab.
func TestTabDragCancelKeepsOrder(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: 80})
	res := d.Cancel()
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragCancelled, Reason: desktop.DragEndCancelled}) {
		t.Fatalf("cancel result = %+v, want cancelled", res)
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after cancel = %v, want unchanged", got)
	}
	assertNoDragState(t, a)
}

// TestNewWindowUsesPreviousActiveWindowSize reproduces issue #21 and checks
// new windows take the live size of the previously active window, overriding
// a different persisted startup size.
func TestNewWindowUsesPreviousActiveWindowSize(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(config.Default())
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.SetAppScope(cx)
		a.RestoreFrame(cx)
		cx.SetMainView(a.Root)
	}, nsgotest.Size(1000, 700),
		nsgotest.Storage(map[string]string{"window": `{"version":1,"value":{"Width":1400,"Height":900}}`}),
		nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	if got := app.Surface("index:0").Config(); got.Width != 1400 || got.Height != 900 {
		t.Fatalf("main window size = %vx%v, want restored 1400x900", got.Width, got.Height)
	}
	// Resize the main window live after the restored startup size; the new
	// window must follow the live size, not the stored 1400x900.
	app.SetWindowEnvironment("", func(env *core.Environment) {
		env.WindowFrame = core.WindowFrame{Width: 1200, Height: 800}
	})
	app.Post(func() { a.newWindow() })
	app.Settle()
	if got := len(a.workspaces); got != 2 {
		t.Fatalf("workspaces = %d after newWindow, want 2", got)
	}
	if got := app.Surface("index:1").Config(); got.Width != 1200 || got.Height != 800 {
		t.Fatalf("new window size = %vx%v, want live 1200x800", got.Width, got.Height)
	}
	// Resize the second window live and make it the active one; a second
	// launch asking for a new window inherits that live size.
	app.SetWindowEnvironment("xTTY", func(env *core.Environment) { env.Lifecycle = core.LifecycleInactive })
	app.SetWindowEnvironment("xTTY", func(env *core.Environment) {
		env.Lifecycle = core.LifecycleActive
		env.WindowFrame = core.WindowFrame{Width: 960, Height: 640}
	})
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "--new-window")})
	app.Settle()
	if got := len(a.workspaces); got != 3 {
		t.Fatalf("workspaces = %d after --new-window, want 3", got)
	}
	if got := app.Surface("index:2").Config(); got.Width != 960 || got.Height != 640 {
		t.Fatalf("launched window size = %vx%v, want live 960x640", got.Width, got.Height)
	}
}

// TestNewWindowFallsBackToSavedSizeWithoutLiveFrame checks a new window uses
// the remembered size when its source window has no reported live frame yet.
func TestNewWindowFallsBackToSavedSizeWithoutLiveFrame(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(config.Default())
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.SetAppScope(cx)
		a.RestoreFrame(cx)
		cx.SetMainView(a.Root)
	}, nsgotest.Size(1000, 700),
		nsgotest.Storage(map[string]string{"window": `{"version":1,"value":{"Width":1400,"Height":900}}`}),
		nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	if w, h := a.windowSizeFor(nil); w != 1400 || h != 900 {
		t.Fatalf("nil source fallback = %vx%v, want saved 1400x900", w, h)
	}
	app.Post(func() { a.newWindow() })
	app.Settle()
	if got := len(a.workspaces); got != 2 {
		t.Fatalf("workspaces = %d after newWindow, want 2", got)
	}
	if got := app.Surface("index:1").Config(); got.Width != 1400 || got.Height != 900 {
		t.Fatalf("fallback new window size = %vx%v, want saved 1400x900", got.Width, got.Height)
	}
}

// TestNewWindowDefaultsWithoutSavedSize checks the default size stays in
// place before any window size is remembered or reported live.
func TestNewWindowDefaultsWithoutSavedSize(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	app.Post(func() { a.newWindow() })
	app.Settle()
	if got := len(a.workspaces); got != 2 {
		t.Fatalf("workspaces = %d after newWindow, want 2", got)
	}
	cfg := app.Surface("index:1").Config()
	if cfg.Width != DefaultWindowWidth || cfg.Height != DefaultWindowHeight {
		t.Fatalf("new window size = %vx%v, want default %vx%v", cfg.Width, cfg.Height, DefaultWindowWidth, DefaultWindowHeight)
	}
}

// TestSaveBarWidthLastWriterWins checks the persisted sidebar width is
// whichever workspace saved last (in production: whichever window was
// disposed last), not permanently the main window's.
func TestSaveBarWidthLastWriterWins(t *testing.T) {
	_, a := start(t, config.Default())
	a.RestoreFrame(a.scope)
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	a.ws.barWidthSig.Set(210)
	ws2.barWidthSig.Set(260)
	a.saveBarWidth(a.ws)
	if got := a.frame.GetUntracked().BarWidth; got != 210 {
		t.Fatalf("after main save = %v, want 210", got)
	}
	a.saveBarWidth(ws2)
	if got := a.frame.GetUntracked().BarWidth; got != 260 {
		t.Fatalf("after second save = %v, want 260 (last writer wins)", got)
	}
}

// TestFileDropInsertsQuotedPaths checks files dropped on a pane land at
// the cursor as shell-quoted paths (the paste Ghostty/xterm perform),
// so shells and agents receive them as typed input.
func TestFileDropInsertsQuotedPaths(t *testing.T) {
	app, a := start(t, config.Default())
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no terminal term-1")
	}
	dir := t.TempDir()
	plain := filepath.Join(dir, "shot.png")
	spaced := filepath.Join(dir, "my shot.png")
	for _, p := range []string{plain, spaced} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	uri := func(p string) string {
		return "file://" + strings.ReplaceAll(p, " ", "%20")
	}
	app.DropFiles("id:pane-term-1", uri(plain), uri(spaced))
	want := plain + " '" + spaced + "'"
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(ts.Term().Text(), want) })
	if got := ts.Term().Text(); !strings.Contains(got, want) {
		t.Fatalf("terminal does not show dropped paths %q:\n%s", want, got)
	}
}

func TestShellQuotePath(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/tmp/shot.png", "/tmp/shot.png"},
		{"/tmp/my shot.png", "'/tmp/my shot.png'"},
		{"/tmp/it's.png", `'/tmp/it'\''s.png'`},
		{"/tmp/a$b.png", "'/tmp/a$b.png'"},
		{"/tmp/a;b.png", "'/tmp/a;b.png'"},
	} {
		if got := shellQuotePath(tc.in); got != tc.want {
			t.Errorf("shellQuotePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDropFilePath(t *testing.T) {
	for _, tc := range []struct {
		in   string
		path string
		ok   bool
	}{
		{"file:///tmp/a.png", "/tmp/a.png", true},
		{"file:///tmp/my%20shot.png", "/tmp/my shot.png", true},
		{"file:///tmp/a%20b/c.png", "/tmp/a b/c.png", true},
		{"https://example.com/a.png", "", false},
		{"file://remotehost/tmp/a.png", "", false},
		{"file:///tmp/a.png?x=1", "", false},
		{"", "", false},
	} {
		p, ok := dropFilePath(tc.in)
		if ok != tc.ok || (ok && p != tc.path) {
			t.Errorf("dropFilePath(%q) = (%q, %v), want (%q, %v)", tc.in, p, ok, tc.path, tc.ok)
		}
	}
}

// TestResizeStripSpansSidebarAndClearsControls checks the sidebar resize
// strip spans the sidebar's full height (its visual line reaches the top)
// while the new-tab button stays clear of its hit area.
func TestResizeStripSpansSidebarAndClearsControls(t *testing.T) {
	app, _ := start(t, config.Default())
	strip := app.Find("id:tab-bar-resize").WindowFrame()
	bar := app.Find("id:tab-bar").WindowFrame()
	if strip.Origin.Y != bar.Origin.Y || strip.Origin.Y+strip.Size.Height != bar.Origin.Y+bar.Size.Height {
		t.Fatalf("resize strip y=%v..%v, want the full sidebar %v..%v", strip.Origin.Y, strip.Origin.Y+strip.Size.Height, bar.Origin.Y, bar.Origin.Y+bar.Size.Height)
	}
	plus := app.Find("id:new-tab").WindowFrame()
	if plus.Origin.X+plus.Size.Width > strip.Origin.X {
		t.Fatalf("new-tab button %v overlaps resize strip %v", plus, strip)
	}
}

// TestDividerHUDShowsShares checks a divider drag reports the two
// neighbouring panes' live shares in the centre pill, and the pill
// fades away shortly after the drag ends.
func TestDividerHUDShowsShares(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	a.ws.onDividerDrag(dock.DividerDrag{Index: 0, Sizes: []core.Points{42, 58}, Phase: core.GestureChanged})
	app.Settle()
	if got := a.ws.hudText.Get(); got != "42% · 58%" {
		t.Fatalf("hud text = %q, want 42%% · 58%%", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("divider shares announced %q, want none", app.Announced)
	}
	// The pill sits at the window's centre.
	hud := app.Find("id:size-hud").WindowFrame()
	area := app.Find("id:terminal-area").WindowFrame()
	hc := hud.Origin.Y + hud.Size.Height/2
	ac := area.Origin.Y + area.Size.Height/2
	if diff := hc - ac; diff < -2 || diff > 2 {
		t.Fatalf("hud centre y = %v, terminal area centre = %v", hc, ac)
	}
	a.ws.onDividerDrag(dock.DividerDrag{Index: 0, Sizes: []core.Points{42, 58}, Phase: core.GestureEnded})
	app.WaitUntil(3*time.Second, func() bool { return a.ws.hudText.Get() == "" })
	if got := a.ws.hudText.Get(); got != "" {
		t.Fatalf("hud text after linger = %q, want empty", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("divider end announced %q, want none", app.Announced)
	}
	// A dock-edge drag has no share pair and must not flash a size HUD.
	a.ws.onDividerDrag(dock.DividerDrag{ID: 0, Index: 0, Sizes: []core.Points{500}, Phase: core.GestureChanged})
	app.Settle()
	if got := a.ws.hudText.Get(); got != "" {
		t.Fatalf("dock-edge drag flashed %q, want none", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("dock-edge drag announced %q, want none", app.Announced)
	}
}

// TestDividerEndedDoesNotStealSizeFlash checks a divider drag's
// Ended/Cancelled only lingers the pill when it owns it: a foreign
// Ended (e.g. a dock-edge drag, ID 0) must not cut into a size flash.
func TestDividerEndedDoesNotStealSizeFlash(t *testing.T) {
	app, a := start(t, config.Default())
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	a.ws.flashHUD("99×33", hudDwell)
	if got := a.ws.hudText.Get(); got != "99×33" {
		t.Fatalf("hud = %q after size flash, want 99×33", got)
	}
	gen := a.ws.hudGen
	a.ws.onDividerDrag(dock.DividerDrag{ID: 0, Index: 0, Sizes: []core.Points{500}, Phase: core.GestureEnded})
	app.Settle()
	if a.ws.hudGen != gen {
		t.Fatal("foreign Ended bumped hudGen (it stole the size flash)")
	}
	if got := a.ws.hudText.Get(); got != "99×33" {
		t.Fatalf("hud = %q after foreign Ended, want 99×33 untouched", got)
	}
}

// TestAltArrowsReachTheProgram checks bare Alt+direction is not stolen
// by split-focus navigation: it goes to the terminal (programs like Pi
// bind Alt+Up themselves), while Ctrl+Alt+direction moves focus.
func TestAltArrowsReachTheProgram(t *testing.T) {
	app, a := start(t, config.Default())
	tab := a.ws.activeTab()
	a.ws.scope.Post(func() { a.splitPaneAt(a.ws.scope, a.ws, tab, "term-1", core.PlaceBottom) })
	app.Settle()
	if got := tab.activePanel.Get(); got != "term-2" {
		t.Fatalf("active = %q after split, want term-2", got)
	}
	app.Key("alt+up")
	app.Settle()
	if got := tab.activePanel.Get(); got != "term-2" {
		t.Fatalf("active = %q after bare Alt+Up, want term-2 (the key belongs to the program)", got)
	}
	app.Key("ctrl+alt+up")
	app.Settle()
	if got := tab.activePanel.Get(); got != "term-1" {
		t.Fatalf("active = %q after Ctrl+Alt+Up, want term-1", got)
	}
}

// TestWorkspaceRegistryResolvesPanels checks the app-level registry knows
// the live workspace and resolves a panel to it (the lookup terminal
// callbacks use at fire time, so a tab's exit lands in its current home
// even after moving windows).
func TestWorkspaceRegistryResolvesPanels(t *testing.T) {
	app, a := start(t, config.Default())
	_ = app
	if len(a.workspaces) != 1 || a.workspaces[0] != a.ws {
		t.Fatalf("workspaces = %v, want just the started one", a.workspaces)
	}
	if got := a.wsOfPanel("term-1"); got != a.ws {
		t.Fatalf("wsOfPanel(term-1) = %v, want the started workspace", got)
	}
	if got := a.wsOfPanel("term-nope"); got != nil {
		t.Fatalf("wsOfPanel(term-nope) = %v, want nil", got)
	}
	if a.anchorScope() == nil {
		t.Fatal("anchor scope is nil after init")
	}
}

// TestMoveTabToOtherWorkspace checks the cross-window transfer itself:
// the tab object (and its sessions) move to the target workspace, active
// follows it there, and a later panel exit lands in the new home via the
// registry instead of being discarded against the dead source.
func TestMoveTabToOtherWorkspace(t *testing.T) {
	app, a := start(t, config.Default())
	// Source holds two tabs so moving one out is allowed.
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	tab := a.ws.tabs.Get()[0]
	panel := tab.activePanel.Get()
	if !a.moveTabTo(tab, a.ws, ws2, 1) {
		t.Fatal("moveTabTo refused a legal transfer")
	}
	if got := len(a.ws.tabs.Get()); got != 1 {
		t.Fatalf("source tabs = %d after move, want 1", got)
	}
	if got := ws2.tabs.Get(); len(got) != 2 || got[1] != tab {
		t.Fatalf("target tabs = %v, want moved tab second", got)
	}
	if got := a.wsOfPanel(panel); got != ws2 {
		t.Fatalf("wsOfPanel(%s) after move = %v, want target workspace", panel, got)
	}
	if got := ws2.active.Get(); got != tab.key {
		t.Fatalf("target active = %q, want migrated %q", got, tab.key)
	}
	// The moved tab's only panel exits: with the default exit action it
	// closes the migrated tab in its new workspace (not a discard).
	a.exited(panel, 0)
	app.Settle()
	for _, x := range ws2.tabs.Get() {
		if x == tab {
			t.Fatal("migrated tab survived its only panel's exit")
		}
	}
}

// TestMoveLastTabEmptiesSourceWindow checks the Firefox semantics this app
// follows: a window's last tab may move out, and the emptied source window
// closes. The window close itself is a platform command (no-op headless),
// so the source ending empty and the tab landing in the target are asserted.
func TestMoveLastTabEmptiesSourceWindow(t *testing.T) {
	app, a := start(t, config.Default())
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	tab := a.ws.tabs.Get()[0]
	if !a.moveTabTo(tab, a.ws, ws2, 0) {
		t.Fatal("moveTabTo refused moving the only tab out")
	}
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 0 {
		t.Fatalf("source tabs = %d after move, want 0 (emptied)", got)
	}
	found := false
	for _, x := range ws2.tabs.Get() {
		if x == tab {
			found = true
		}
	}
	if !found {
		t.Fatal("last tab did not land in the target window")
	}
	if got := ws2.active.Get(); got != tab.key {
		t.Fatalf("target active = %q after move, want %q", got, tab.key)
	}
}

// TestCloseDraggedTabMidDrag checks closing the dragged tab (keyboard)
// tears the drag down: no snapshot/session, and no claims or ghosts left
// in other windows for a later click to hijack.
func TestCloseDraggedTabMidDrag(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	if !a.ws.dragActive || a.ws.dragSess == nil {
		t.Fatal("drag did not activate a session")
	}
	ws2.dragInSlot.Set(0) // a stale claim from the "other window"
	tab := a.ws.tabs.Get()[0]
	ws2.dragGhost.Set(&tabDragGhost{tab: tab, from: a.ws, pos: core.Point{X: 20, Y: 40}})
	a.ws.scope.Post(func() { a.ws.closeTabNow(tab) })
	app.Settle()
	if a.ws.dragTab != nil || a.ws.dragActive || a.ws.dragSess != nil {
		t.Fatalf("drag state survived tab close: tab=%v active=%v sess=%v", a.ws.dragTab, a.ws.dragActive, a.ws.dragSess)
	}
	if got := ws2.dragInSlot.Get(); got != -1 {
		t.Fatalf("other window claim = %d after tab close, want -1", got)
	}
	if got := ws2.dragGhost.Get(); got != nil {
		t.Fatalf("other window ghost = %+v after tab close, want nil", got)
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-2", "term-3"}) {
		t.Fatalf("order after close = %v, want term-1 gone only", got)
	}
}

// TestCloseSiblingTabMidDragForgetsGeometry checks closing a non-dragged
// tab while another drag is live removes its bounds and sibling entry so
// slot math cannot count a tab that no longer exists.
func TestCloseSiblingTabMidDragForgetsGeometry(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	a.ws.scope.Post(func() { a.ws.closeTabNow(a.ws.tab("term-2")) })
	app.Settle()
	if _, ok := a.ws.dragBounds["term-2"]; ok {
		t.Fatal("closed sibling stayed in dragBounds")
	}
	if len(a.ws.dragOthers) != 1 || a.ws.dragOthers[0].key != "term-3" {
		t.Fatalf("dragOthers = %v, want only term-3", a.ws.dragOthers)
	}
	d.Cancel()
	app.Settle()
	assertNoDragState(t, a)
}

// TestDetachTabToNewWindow checks releasing a tab outside every window
// moves it into a fresh window of its own (the new workspace holds
// exactly the detached tab, its initial tab already removed).
func TestDetachTabToNewWindow(t *testing.T) {
	app, a := start(t, config.Default())
	// The headless driver cannot open a real second window; stand in
	// one that builds the workspace the same way (mount is sync).
	a.openWindowFn = func(_ *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
		content(a.ws.scope)
		return &core.Window{}
	}
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	tab := a.ws.tabs.Get()[0]
	if !a.detachTabToNewWindow(tab, a.ws) {
		t.Fatal("detach refused")
	}
	app.Settle()
	found := false
	for _, ws := range a.workspaces {
		if ws == a.ws {
			continue
		}
		if tabs := ws.tabs.Get(); len(tabs) == 1 && tabs[0] == tab {
			found = true
		}
	}
	if !found {
		t.Fatalf("no detached workspace holds exactly the tab (workspaces=%d, source tabs=%v)", len(a.workspaces), tabOrder(app))
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-2"}) {
		t.Fatalf("source order = %v, want only term-2 left", got)
	}
}

// TestDetachOnlyTabToNewWindow checks detaching a window's only tab: the
// new window opens, the tab lands there, and the source ends empty.
func TestDetachOnlyTabToNewWindow(t *testing.T) {
	app, a := start(t, config.Default())
	a.openWindowFn = func(_ *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
		content(a.ws.scope)
		return &core.Window{}
	}
	tab := a.ws.tabs.Get()[0]
	if !a.detachTabToNewWindow(tab, a.ws) {
		t.Fatal("detach of the only tab refused")
	}
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 0 {
		t.Fatalf("source tabs = %d after detach, want 0", got)
	}
	found := false
	for _, ws := range a.workspaces {
		if ws == a.ws {
			continue
		}
		if tabs := ws.tabs.Get(); len(tabs) == 1 && tabs[0] == tab {
			found = true
		}
	}
	if !found {
		t.Fatal("detached only-tab did not land alone in the new window")
	}
}

// TestTabDragDropOutsideDetaches checks a desktop drag released where no
// tab-list accepted it (DragEndNoTarget) detaches the tab to a new window.
func TestTabDragDropOutsideDetaches(t *testing.T) {
	app, a := start(t, config.Default())
	a.openWindowFn = func(_ *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
		content(a.ws.scope)
		return &core.Window{}
	}
	threeTabs(t, app, a)
	tab := a.ws.tabs.Get()[0]
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-3", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	res := d.DropOutside()
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragCancelled, Reason: desktop.DragEndNoTarget}) {
		t.Fatalf("drop outside result = %+v, want no-target", res)
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-2", "term-3"}) {
		t.Fatalf("source order after drop outside = %v, want term-1 detached", got)
	}
	if got := workspaceOfTab(a, tab); got == nil || got == a.ws {
		t.Fatal("tab dropped outside did not move to a new window")
	}
}

// TestExternalDropIgnored checks a payload-only drop from another process
// (SessionID 0, no in-process Value) never moves or reorders a tab.
func TestExternalDropIgnored(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	before := a.ws.active.Get()
	app.DropValue("id:tab-list", tabDragType, []byte("term-1"), core.DragActionMove)
	app.Settle()
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-2", "term-3"}) {
		t.Fatalf("order after external drop = %v, want unchanged", got)
	}
	if got := a.ws.active.Get(); got != before {
		t.Fatalf("active after external drop = %q, want %q", got, before)
	}
	assertNoDragState(t, a)
}

// TestClickThenDragOtherTab pins the press snapshot lifecycle: a click
// (press and release below threshold) must leave no snapshot behind, so
// a later drag of a different tab uses that tab's own geometry.
func TestClickThenDragOtherTab(t *testing.T) {
	app, a := start(t, config.Default())
	threeTabs(t, app, a)
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.MouseUpAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.Settle()
	if a.ws.dragTab != nil {
		t.Fatalf("click left a drag snapshot behind: %v", a.ws.dragTab)
	}
	app.MouseDownAt("id:tab-term-3", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-2", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	d.MoveToPoint(nil, "id:tab-list", core.Point{X: 20, Y: 58})
	res := d.DropAt(nil, "id:tab-list", core.Point{X: 20, Y: 58})
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragMoved, Reason: desktop.DragEndCompleted}) {
		t.Fatalf("drop result = %+v, want moved/completed", res)
	}
	if got := tabOrder(app); !equalStrings(got, []string{"term-1", "term-3", "term-2"}) {
		t.Fatalf("order = %v, want term-1,term-3,term-2", got)
	}
}

// TestValueDropSplitTabFirstPanelClosed checks a split tab whose first
// panel has exited still drops cross-window by its tab key (the payload
// names the tab, not a surviving panel).
func TestValueDropSplitTabFirstPanelClosed(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	// A second tab keeps the source window alive after the move.
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	tab := a.ws.tabs.Get()[0]
	a.ws.scope.Post(func() { a.splitPaneAt(a.ws.scope, a.ws, tab, "term-1", core.PlaceBottom) })
	app.Settle()
	// Close the tab's first panel; the tab survives on its second panel.
	a.exited("term-1", 0)
	app.Settle()
	if len(tab.panels) != 1 {
		t.Fatalf("panels after first exit = %v, want 1 surviving", tab.panels)
	}
	app.Post(func() { a.newWindow() })
	app.Settle()
	ws2 := a.workspaces[1]
	target := app.Surface("index:1")
	app.MouseDownAt("id:tab-term-1", core.Point{X: 20, Y: 18}, core.MouseButtonLeft)
	app.HoverAt("id:tab-term-2", core.Point{X: 20, Y: 18})
	d := app.ValueDrag()
	d.MoveToPoint(target, "id:tab-list", core.Point{X: 20, Y: 20})
	res := d.DropAt(target, "id:tab-list", core.Point{X: 20, Y: 20})
	app.Settle()
	if res != (desktop.DragResult{Operation: desktop.DragMoved, Reason: desktop.DragEndCompleted}) {
		t.Fatalf("drop result = %+v, want moved/completed", res)
	}
	if got := workspaceOfTab(a, tab); got != ws2 {
		t.Fatal("split tab with closed first panel did not land in target window")
	}
}

// TestInitialLaunchUsesWorkingDirectory checks a first launch with -d starts
// the main window's first terminal in that directory, consumes its queued
// LaunchData payload without opening another window, and then handles a
// later second-launch payload.
func TestInitialLaunchUsesWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	req, ok, err := xtlaunch.Parse([]string{"--working-directory", dir})
	if err != nil || !ok {
		t.Fatalf("Parse = %+v, %v, %v", req, ok, err)
	}
	app, a := startWithWindowsLaunch(t, config.Default(), &req)
	if got := len(a.workspaces); got != 1 {
		t.Fatalf("workspaces = %d after initial launch, want 1", got)
	}
	tab := a.ws.tabs.Get()[0]
	if got := tabWantedDir(t, a, tab); got != dir {
		t.Fatalf("initial terminal dir = %q, want %q", got, dir)
	}
	// The backend delivers the first-launch payload too; it must be consumed
	// rather than handled as a second launch.
	initialPayload, err := req.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	app.Launch(nsgotest.Launch{Data: initialPayload})
	app.Settle()
	if got := len(a.workspaces); got != 1 {
		t.Fatalf("workspaces = %d after initial payload, want 1 (no extra window)", got)
	}
	if got := len(a.ws.tabs.Get()); got != 1 {
		t.Fatalf("tabs = %d after initial payload, want 1", got)
	}
	// A real second launch now adds a tab in its directory.
	dir2 := t.TempDir()
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "-d", dir2, "--new-tab")})
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 2 {
		t.Fatalf("tabs after second launch = %d, want 2", got)
	}
	if got := tabWantedDir(t, a, a.ws.activeTab()); got != dir2 {
		t.Fatalf("new tab dir = %q, want %q", got, dir2)
	}
}

// TestInitialLaunchWithActionStillOpensOneMainWindow checks --new-tab on a
// cold launch does not add anything beyond the main window.
func TestInitialLaunchWithActionStillOpensOneMainWindow(t *testing.T) {
	req, ok, err := xtlaunch.Parse([]string{"--new-tab"})
	if err != nil || !ok {
		t.Fatalf("Parse = %+v, %v, %v", req, ok, err)
	}
	_, a := startWithWindowsLaunch(t, config.Default(), &req)
	if len(a.workspaces) != 1 || len(a.ws.tabs.Get()) != 1 {
		t.Fatalf("initial launch = %d workspaces, %d tabs; want 1 and 1", len(a.workspaces), len(a.ws.tabs.Get()))
	}
}

// TestInitialLaunchCommandAndHold checks an explicit command runs in the
// first tab, in the requested directory, and --hold keeps the tab after the
// command exits even though exit_action is close.
func TestInitialLaunchCommandAndHold(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'XTTY_COMMAND_%s\\n' \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	req, ok, err := xtlaunch.Parse([]string{"-d", dir, "--hold", "-e", "./run.sh", "OK"})
	if err != nil || !ok {
		t.Fatalf("Parse = %+v, %v, %v", req, ok, err)
	}
	if req.Command[0] != script || req.Command[1] != "OK" {
		t.Fatalf("resolved command = %q, want %q with OK", req.Command, script)
	}
	app, a := startWithWindowsLaunch(t, config.Default(), &req)
	if got := len(a.workspaces); got != 1 {
		t.Fatalf("workspaces = %d after initial command launch, want 1", got)
	}
	tab := a.ws.tabs.Get()[0]
	if got := tabWantedDir(t, a, tab); got != dir {
		t.Fatalf("command terminal dir = %q, want %q", got, dir)
	}
	ts, ok := a.Terminal(tab.activePanel.Get())
	if !ok {
		t.Fatal("no terminal for command tab")
	}
	if !ts.HoldsOnExit() {
		t.Fatal("command terminal does not hold on exit")
	}
	app.WaitUntil(5*time.Second, func() bool {
		return ts.Term() != nil && strings.Contains(ts.Term().Text(), "XTTY_COMMAND_OK")
	})
	app.WaitUntil(5*time.Second, func() bool { return ts.Exited() })
	app.Settle()
	if len(a.workspaces) != 1 || len(a.ws.tabs.Get()) != 1 {
		t.Fatalf("held command closed its tab: workspaces=%d tabs=%d", len(a.workspaces), len(a.ws.tabs.Get()))
	}
	if !app.Exists("id:terminal-" + tab.activePanel.Get()) {
		t.Fatal("held command's terminal disappeared")
	}
	// The backend delivers the first-launch payload too; it must compare the
	// command and hold fields and consume the payload rather than open another
	// window.
	payload, err := req.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	app.Launch(nsgotest.Launch{Data: payload})
	app.Settle()
	if len(a.workspaces) != 1 || len(a.ws.tabs.Get()) != 1 {
		t.Fatalf("initial command payload opened another window or tab: workspaces=%d tabs=%d", len(a.workspaces), len(a.ws.tabs.Get()))
	}
}

// TestRestartCommandPreservesCommandAndHold checks restarting a command
// session runs the same resolved command and keeps hold on its next exit.
func TestRestartCommandPreservesCommandAndHold(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	count := filepath.Join(dir, "count")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf x >> \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	req, ok, err := xtlaunch.Parse([]string{"-d", dir, "--hold", "-e", "./run.sh", count})
	if err != nil || !ok {
		t.Fatalf("Parse = %+v, %v, %v", req, ok, err)
	}
	app, a := startWithWindowsLaunch(t, config.Default(), &req)
	tab := a.ws.tabs.Get()[0]
	key := tab.activePanel.Get()
	ts, ok := a.Terminal(key)
	if !ok || !ts.HoldsOnExit() {
		t.Fatal("command terminal missing or does not hold on exit")
	}
	readCount := func() string {
		b, _ := os.ReadFile(count)
		return string(b)
	}
	app.WaitUntil(5*time.Second, func() bool { return ts.Exited() && readCount() == "x" })
	app.Post(func() { a.restartPanel(key) })
	app.WaitUntil(5*time.Second, func() bool { return ts.Exited() && readCount() == "xx" })
	app.Settle()
	if len(a.ws.tabs.Get()) != 1 || !ts.HoldsOnExit() {
		t.Fatalf("restarted command did not keep hold or tab: tabs=%d hold=%v", len(a.ws.tabs.Get()), ts.HoldsOnExit())
	}
}

// TestSecondLaunchCommandUsesLaunchData checks a later launch with a command
// starts it in a new tab and keeps it when --hold is set.
func TestSecondLaunchCommandUsesLaunchData(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	dir := t.TempDir()
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "-d", dir, "--new-tab", "--hold", "-e", "/bin/sh", "-c", "printf 'XTTY_TAB_COMMAND\\n'")})
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 2 {
		t.Fatalf("tabs after command launch = %d, want 2", got)
	}
	tab := a.ws.activeTab()
	if got := tabWantedDir(t, a, tab); got != dir {
		t.Fatalf("command tab dir = %q, want %q", got, dir)
	}
	ts, ok := a.Terminal(tab.activePanel.Get())
	if !ok {
		t.Fatal("no terminal for command tab")
	}
	app.WaitUntil(5*time.Second, func() bool {
		return ts.Term() != nil && strings.Contains(ts.Term().Text(), "XTTY_TAB_COMMAND")
	})
	app.WaitUntil(5*time.Second, func() bool { return ts.Exited() })
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 2 {
		t.Fatalf("held second-launch command closed its tab: tabs=%d", got)
	}
}

// TestSecondLaunchNewTabTargetsLastUsedWindow switches window lifecycles to
// verify --new-tab lands in the last-used window with the requested dir.
func TestSecondLaunchNewTabTargetsLastUsedWindow(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	app.Post(func() { a.newWindow() })
	app.Settle()
	if len(a.workspaces) != 2 {
		t.Fatalf("workspaces = %d, want 2", len(a.workspaces))
	}
	mainWS, secondWS := a.workspaces[0], a.workspaces[1]
	dirMain, dirSecond := t.TempDir(), t.TempDir()

	// Headless starts both windows active; toggle main inactive then active
	// to exercise the real focus transition that records it as last used.
	app.SetWindowEnvironment("", func(env *core.Environment) { env.Lifecycle = core.LifecycleInactive })
	app.SetWindowEnvironment("", func(env *core.Environment) { env.Lifecycle = core.LifecycleActive })
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "-d", dirMain, "--new-tab")})
	app.Settle()
	if len(a.workspaces) != 2 {
		t.Fatalf("workspaces after new-tab = %d, want 2", len(a.workspaces))
	}
	if got := len(mainWS.tabs.Get()); got != 2 {
		t.Fatalf("main window tabs = %d, want 2", got)
	}
	if got := len(secondWS.tabs.Get()); got != 1 {
		t.Fatalf("second window tabs = %d, want 1", got)
	}
	firstNew := mainWS.activeTab()
	if got := tabWantedDir(t, a, firstNew); got != dirMain {
		t.Fatalf("new tab dir = %q, want %q", got, dirMain)
	}

	app.SetWindowEnvironment("xTTY", func(env *core.Environment) { env.Lifecycle = core.LifecycleInactive })
	app.SetWindowEnvironment("xTTY", func(env *core.Environment) { env.Lifecycle = core.LifecycleActive })
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "-d", dirSecond, "--new-tab")})
	app.Settle()
	if len(a.workspaces) != 2 {
		t.Fatalf("workspaces after second new-tab = %d, want 2", len(a.workspaces))
	}
	if got := len(secondWS.tabs.Get()); got != 2 {
		t.Fatalf("second window tabs = %d, want 2", got)
	}
	if got := len(mainWS.tabs.Get()); got != 2 {
		t.Fatalf("main window tabs changed to %d, want 2", got)
	}
	secondNew := secondWS.activeTab()
	if got := tabWantedDir(t, a, secondNew); got != dirSecond {
		t.Fatalf("second new tab dir = %q, want %q", got, dirSecond)
	}
}

// TestSecondLaunchNewTabWithoutDirUsesActiveDir checks --new-tab without
// --working-directory opens in the target window's active terminal dir.
func TestSecondLaunchNewTabWithoutDirUsesActiveDir(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	dir := t.TempDir()
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	ts.Term().Feed([]byte("\x1b]7;file://" + dir + "\x07"))
	app.WaitUntil(2*time.Second, func() bool { return a.ws.panelDir("term-1") == dir })
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "--new-tab")})
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 2 {
		t.Fatalf("tabs after --new-tab = %d, want 2", got)
	}
	if got := tabWantedDir(t, a, a.ws.activeTab()); got != dir {
		t.Fatalf("new tab dir = %q, want active dir %q", got, dir)
	}
}

// TestLaunchFallbackUsesMostRecentlyActiveWorkspace checks that when the
// last-used workspace is gone, fallback picks the highest activation stamp
// rather than simple creation order.
func TestLaunchFallbackUsesMostRecentlyActiveWorkspace(t *testing.T) {
	_, a := start(t, config.Default())
	ws1 := a.ws
	ws2 := a.NewWorkspace(a.ws.scope, config.Default())
	ws3 := a.NewWorkspace(a.ws.scope, config.Default())
	ws1.activeSeq = 5
	ws2.activeSeq = 7
	ws3.activeSeq = 6
	a.lastUsed = nil
	if got := a.lastUsedWorkspace(); got != ws2 {
		t.Fatalf("lastUsedWorkspace = %v, want most recently active ws2", got)
	}
}

// TestInitialPayloadMismatchStillHandled checks the pending initial payload
// only consumes a matching payload, so an earlier different launch is not lost.
func TestInitialPayloadMismatchStillHandled(t *testing.T) {
	dir := t.TempDir()
	req, ok, err := xtlaunch.Parse([]string{"--working-directory", dir})
	if err != nil || !ok {
		t.Fatalf("Parse = %+v, %v, %v", req, ok, err)
	}
	app, a := startWithWindowsLaunch(t, config.Default(), &req)
	dir2 := t.TempDir()
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "-d", dir2, "--new-tab")})
	app.Settle()
	if got := len(a.ws.tabs.Get()); got != 2 {
		t.Fatalf("tabs after non-matching launch = %d, want 2", got)
	}
	if got := tabWantedDir(t, a, a.ws.activeTab()); got != dir2 {
		t.Fatalf("new tab dir = %q, want %q", got, dir2)
	}
	initialPayload, err := req.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	app.Launch(nsgotest.Launch{Data: initialPayload})
	app.Settle()
	if got := len(a.workspaces); got != 1 {
		t.Fatalf("workspaces after matching initial payload = %d, want 1", got)
	}
	if got := len(a.ws.tabs.Get()); got != 2 {
		t.Fatalf("tabs after matching initial payload = %d, want 2", got)
	}
}

// TestSecondLaunchNewWindowAndDefault checks --new-window and a bare
// --working-directory launch each open a new window in the requested dir.
func TestSecondLaunchNewWindowAndDefault(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	dir1, dir2 := t.TempDir(), t.TempDir()
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "-d", dir1, "--new-window")})
	app.Settle()
	if got := len(a.workspaces); got != 2 {
		t.Fatalf("workspaces after --new-window = %d, want 2", got)
	}
	if got := tabWantedDir(t, a, a.workspaces[1].tabs.Get()[0]); got != dir1 {
		t.Fatalf("new window dir = %q, want %q", got, dir1)
	}
	if got := len(a.ws.tabs.Get()); got != 1 {
		t.Fatalf("main tabs changed to %d, want 1", got)
	}
	app.Launch(nsgotest.Launch{Data: mustLaunchPayload(t, "--working-directory", dir2)})
	app.Settle()
	if got := len(a.workspaces); got != 3 {
		t.Fatalf("workspaces after --working-directory = %d, want 3", got)
	}
	if got := tabWantedDir(t, a, a.workspaces[2].tabs.Get()[0]); got != dir2 {
		t.Fatalf("default action new window dir = %q, want %q", got, dir2)
	}
}

// TestBareLaunchReopensWindow checks a launch without a LaunchData payload
// still reaches OnReopen and opens the familiar new window.
func TestBareLaunchReopensWindow(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	app.Launch(nsgotest.Launch{})
	app.Settle()
	if got := len(a.workspaces); got != 2 {
		t.Fatalf("workspaces after bare launch = %d, want 2", got)
	}
}

// TestTerminalLabelFollowsTitle checks the terminal input's
// accessibility label tracks the tab title through LabelFunc (it was
// frozen at the build-time string before LabelFunc existed upstream).
func TestTerminalLabelFollowsTitle(t *testing.T) {
	app, a := start(t, config.Default())
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no first terminal")
	}
	ts.Term().Feed([]byte("\x1b]2;my project\a"))
	label := func() string {
		// The sink input inside the terminal view carries the label.
		for _, v := range app.Query("role:textbox") {
			if v.Props.Label != "" {
				return v.Props.Label
			}
		}
		return ""
	}
	app.WaitUntil(2*time.Second, func() bool { return label() == "my project" })
	if got := label(); got != "my project" {
		t.Fatalf("terminal label = %q, want my project", got)
	}
}
