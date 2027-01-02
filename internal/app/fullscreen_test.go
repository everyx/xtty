package app

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
)

const (
	fsWidth  = core.Points(1600)
	fsHeight = core.Points(1000)
	normalW  = core.Points(1000)
	normalH  = core.Points(700)
)

// startFullscreenTest mounts the app as a Linux desktop window with a known
// display, display ID and normal window frame so fullscreen surface-size
// gating and frame persistence are exercised.
func startFullscreenTest(t *testing.T, reduceMotion bool) (*nsgotest.App, *App) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(config.Default())
	displays := []core.DisplayInfo{{
		ID:           "main",
		Frame:        core.Bounds{Size: core.Size{Width: fsWidth, Height: fsHeight}},
		VisibleFrame: core.Bounds{Size: core.Size{Width: fsWidth, Height: fsHeight}},
		Main:         true,
	}}
	env := core.Environment{
		OS: core.OSLinux, Idiom: core.IdiomDesktop, CanStartDrag: true, CanFullScreen: true,
		Displays: displays, DisplayID: "main", ReduceMotion: reduceMotion,
	}
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.SetAppScope(cx)
		cx.SetMainView(a.Root)
	}, nsgotest.Size(normalW, normalH), nsgotest.Environment(env))
	app.Settle()
	app.SetWindowEnvironment("", func(e *core.Environment) {
		e.WindowFrame = core.WindowFrame{Width: normalW, Height: normalH}
	})
	app.Settle()
	return app, a
}

func fullscreenEnv(app *nsgotest.App, on bool) {
	app.SetWindowEnvironment("", func(e *core.Environment) {
		e.FullScreen = on
		if on {
			e.WindowFrame = core.WindowFrame{Width: fsWidth, Height: fsHeight}
		} else {
			e.WindowFrame = core.WindowFrame{Width: normalW, Height: normalH}
		}
	})
	app.Settle()
}

func enterPlatform(t *testing.T, app *nsgotest.App, stateFirst bool) {
	t.Helper()
	if stateFirst {
		fullscreenEnv(app, true)
		app.Resize(fsWidth, fsHeight)
	} else {
		app.Resize(fsWidth, fsHeight)
		fullscreenEnv(app, true)
	}
	app.Settle()
}

func exitPlatform(t *testing.T, app *nsgotest.App, stateFirst bool) {
	t.Helper()
	if stateFirst {
		fullscreenEnv(app, false)
		app.Resize(normalW, normalH)
	} else {
		app.Resize(normalW, normalH)
		fullscreenEnv(app, false)
	}
	app.Settle()
}

func lastWindowRequest(app *nsgotest.App, action nsgotest.WindowAction) (nsgotest.WindowRequest, bool) {
	for i := len(app.Window) - 1; i >= 0; i-- {
		if app.Window[i].Action == action {
			return app.Window[i], true
		}
	}
	return nsgotest.WindowRequest{}, false
}

func announcementsEqual(app *nsgotest.App, want ...string) bool {
	return slices.Equal(app.Announced, want)
}

func TestFullscreenF11BindingAndFocus(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	app.Focus("id:tab-bar-toggle")
	app.Settle()
	if !app.Find("id:tab-bar-toggle").Focused {
		t.Fatal("sidebar toggle did not take focus")
	}
	app.Key("f11")
	app.Settle()
	if _, ok := lastWindowRequest(app, nsgotest.WindowToggleFullScreen); !ok {
		t.Fatal("F11 did not request a fullscreen toggle")
	}
	if !a.ws.fullscreenPending.Get() || !a.ws.fullscreenExpected {
		t.Fatalf("after F11: pending=%v expected=%v, want pending enter", a.ws.fullscreenPending.Get(), a.ws.fullscreenExpected)
	}
	enterPlatform(t, app, true)
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if !a.ws.fullscreenActive.Get() {
		t.Fatal("window did not enter fullscreen")
	}
	if a.ws.sidebarRef.HoldsFocus() {
		t.Fatal("focus stayed in the hidden sidebar")
	}
	app.Key("x")
	app.Settle()
	tab := a.ws.activeTab()
	if tab == nil {
		t.Fatal("no active tab after fullscreen")
	}
	ts, ok := a.Terminal(tab.activePanel.Get())
	if !ok || ts.Term() == nil {
		t.Fatal("no active terminal")
	}
	if !ts.Term().SendKey("ctrl+c") {
		t.Fatal("terminal did not take input after fullscreen focus move")
	}
}

func TestFullscreenEnterExitAnimated(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	app.Announced = nil
	app.Key("f11")
	app.Settle()
	enterPlatform(t, app, true)
	if a.ws.barMode.Get() != sidebarFullscreenHide {
		t.Fatalf("enter mode = %v, want fullscreenHide", a.ws.barMode.Get())
	}
	if got := app.Find("id:terminal-term-1").WindowFrame(); got.Size.Width != fsWidth || got.Size.Height != fsHeight {
		t.Fatalf("fullscreen terminal = %v, want full screen", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("intermediate announcement during enter: %v", app.Announced)
	}
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 0 || a.ws.collapsed.Get() {
		t.Fatalf("after enter: mode=%v reveal=%v collapsed=%v, want hidden rest", a.ws.barMode.Get(), a.ws.reveal.Get(), a.ws.collapsed.Get())
	}
	if app.Exists("id:tab-bar") && app.Find("id:tab-bar").WindowFrame().Size.Width > 1 {
		t.Fatal("sidebar still takes width in fullscreen")
	}
	final := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != final {
		t.Fatalf("fullscreen HUD = %q, want %q", got, final)
	}
	if !announcementsEqual(app, final) {
		t.Fatalf("fullscreen announcements = %v, want [%s]", app.Announced, final)
	}

	// Exit fullscreen: the terminal takes its final restored width at the
	// first layout and stays there through the clipped sidebar reveal.
	app.Announced = nil
	app.Key("f11")
	app.Settle()
	exitPlatform(t, app, true)
	if a.ws.barMode.Get() != sidebarFullscreenReveal || a.ws.fullscreenActive.Get() {
		t.Fatalf("exit start: mode=%v active=%v, want reveal", a.ws.barMode.Get(), a.ws.fullscreenActive.Get())
	}
	termAtStart := app.Find("id:terminal-term-1").WindowFrame()
	if diff(termAtStart.Size.Width, normalW-tabBarWidth) > 1 || termAtStart.Origin.X != tabBarWidth {
		t.Fatalf("restored terminal at reveal start = %v, want final content area", termAtStart)
	}
	restored := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != restored {
		t.Fatalf("restored HUD = %q, want %q", got, restored)
	}
	if !announcementsEqual(app, restored) {
		t.Fatalf("restore announcements = %v, want [%s]", app.Announced, restored)
	}
	app.Advance(100 * time.Millisecond)
	app.Settle()
	if a.ws.barMode.Get() != sidebarFullscreenReveal {
		t.Fatalf("mid reveal mode = %v, want fullscreenReveal", a.ws.barMode.Get())
	}
	if got := app.Find("id:terminal-term-1").WindowFrame(); got != termAtStart {
		t.Fatalf("terminal changed during sidebar reveal: %v -> %v", termAtStart, got)
	}
	if got := app.Find("id:tab-bar").WindowFrame().Size.Width; got != tabBarWidth {
		t.Fatalf("reveal slot width = %v, want %v", got, tabBarWidth)
	}
	inner := app.Find("id:tab-bar-inner").WindowFrame()
	plus := app.Find("id:new-tab").WindowFrame()
	if got := inner.Origin.X + inner.Size.Width - (plus.Origin.X + plus.Size.Width); absf(float32(got)) > 0.01 {
		t.Fatalf("revealed controls right gap = %v, want 0 without the hidden resize strip", got)
	}
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 1 || a.ws.collapsed.Get() {
		t.Fatalf("after exit: mode=%v reveal=%v collapsed=%v", a.ws.barMode.Get(), a.ws.reveal.Get(), a.ws.collapsed.Get())
	}
	if got := app.Find("id:terminal-term-1").WindowFrame(); got != termAtStart {
		t.Fatalf("terminal changed after reveal: %v -> %v", termAtStart, got)
	}
	if len(app.Announced) != 1 {
		t.Fatalf("restore announced %v, want one final announcement", app.Announced)
	}
}

func TestFullscreenF11BothOrders(t *testing.T) {
	for _, tc := range []struct {
		name       string
		stateFirst bool
	}{
		{"state before surface", true},
		{"surface before state", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, a := startFullscreenTest(t, false)
			app.Announced = nil
			app.Key("f11")
			app.Settle()
			enterPlatform(t, app, tc.stateFirst)
			app.Advance(300 * time.Millisecond)
			app.Settle()
			if !a.ws.fullscreenActive.Get() || a.ws.fullscreenPending.Get() {
				t.Fatalf("enter: active=%v pending=%v", a.ws.fullscreenActive.Get(), a.ws.fullscreenPending.Get())
			}
			final := testGridText(t, a, "term-1")
			if !announcementsEqual(app, final) {
				t.Fatalf("enter announced %v, want [%s]", app.Announced, final)
			}

			app.Announced = nil
			app.Key("f11")
			app.Settle()
			exitPlatform(t, app, tc.stateFirst)
			app.Advance(300 * time.Millisecond)
			app.Settle()
			if a.ws.fullscreenActive.Get() || a.ws.fullscreenPending.Get() || a.ws.barMode.Get() != sidebarRest {
				t.Fatalf("exit: active=%v pending=%v mode=%v", a.ws.fullscreenActive.Get(), a.ws.fullscreenPending.Get(), a.ws.barMode.Get())
			}
			restored := testGridText(t, a, "term-1")
			if !announcementsEqual(app, restored) {
				t.Fatalf("exit announced %v, want [%s]", app.Announced, restored)
			}
		})
	}
}

func TestFullscreenPreCollapsedAndReducedMotion(t *testing.T) {
	for _, tc := range []struct {
		name string
		rm   bool
	}{
		{"animated", false},
		{"reduced motion", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, a := startFullscreenTest(t, tc.rm)
			app.Post(func() { a.ws.collapsed.Set(true) })
			app.Settle()
			if !tc.rm {
				app.Advance(300 * time.Millisecond)
				app.Settle()
			}
			app.Announced = nil
			app.Key("f11")
			app.Settle()
			enterPlatform(t, app, true)
			if !tc.rm {
				app.Advance(300 * time.Millisecond)
				app.Settle()
			}
			if !a.ws.fullscreenActive.Get() || !a.ws.collapsed.Get() {
				t.Fatalf("enter: active=%v collapsed=%v", a.ws.fullscreenActive.Get(), a.ws.collapsed.Get())
			}
			final := testGridText(t, a, "term-1")
			if got := a.ws.hudText.Get(); got != final {
				t.Fatalf("collapsed fullscreen HUD = %q, want %q", got, final)
			}
			if !announcementsEqual(app, final) {
				t.Fatalf("collapsed fullscreen announced %v, want [%s]", app.Announced, final)
			}

			app.Announced = nil
			app.Key("f11")
			app.Settle()
			exitPlatform(t, app, true)
			if !tc.rm {
				app.Advance(300 * time.Millisecond)
				app.Settle()
			}
			if a.ws.fullscreenActive.Get() || !a.ws.collapsed.Get() || a.ws.reveal.Get() != 0 {
				t.Fatalf("exit collapsed: active=%v collapsed=%v reveal=%v", a.ws.fullscreenActive.Get(), a.ws.collapsed.Get(), a.ws.reveal.Get())
			}
			if !app.Exists("id:titlebar-hot-zone") {
				t.Fatal("folded titlebar hot zone did not return after exiting fullscreen")
			}
			restored := testGridText(t, a, "term-1")
			if !announcementsEqual(app, restored) {
				t.Fatalf("collapsed exit announced %v, want [%s]", app.Announced, restored)
			}
		})
	}
}

func TestFullscreenExternalBothOrders(t *testing.T) {
	for _, tc := range []struct {
		name       string
		stateFirst bool
	}{
		{"state before surface", true},
		{"surface before state", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, a := startFullscreenTest(t, false)
			app.Announced = nil
			enterPlatform(t, app, tc.stateFirst)
			app.Advance(300 * time.Millisecond)
			app.Settle()
			if !a.ws.fullscreenActive.Get() || a.ws.reveal.Get() != 0 {
				t.Fatalf("external enter: active=%v reveal=%v", a.ws.fullscreenActive.Get(), a.ws.reveal.Get())
			}
			if a.ws.normalSurface.Width != normalW || a.ws.normalSurface.Height != normalH {
				t.Fatalf("external enter corrupted normal surface: %v", a.ws.normalSurface)
			}
			app.Announced = nil
			exitPlatform(t, app, tc.stateFirst)
			app.Advance(300 * time.Millisecond)
			app.Settle()
			if a.ws.fullscreenActive.Get() || a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 1 {
				t.Fatalf("external exit: active=%v mode=%v reveal=%v", a.ws.fullscreenActive.Get(), a.ws.barMode.Get(), a.ws.reveal.Get())
			}
			restored := testGridText(t, a, "term-1")
			if len(app.Announced) != 1 || app.Announced[0] != restored {
				t.Fatalf("external exit announced %v, want [%s]", app.Announced, restored)
			}
		})
	}
}

func TestFullscreenChromeAndControls(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	app.Hover("id:tab-term-1")
	app.Settle()
	if !a.ws.tabs.Get()[0].hover.Get() {
		t.Fatal("tab hover did not set")
	}
	app.Key("f11")
	app.Settle()
	enterPlatform(t, app, true)
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if !a.ws.fullscreenActive.Get() {
		t.Fatal("not fullscreen")
	}
	if app.Exists("id:titlebar-hot-zone") || app.Exists("id:titlebar") {
		t.Fatal("folded titlebar chrome mounted in fullscreen")
	}
	if a.ws.tabs.Get()[0].hover.Get() {
		t.Fatal("tab hover survived fullscreen entry")
	}
	if req, ok := lastWindowRequest(app, nsgotest.WindowSetControls); !ok || !req.Controls.Hidden {
		t.Fatalf("fullscreen controls request = %+v, %v, want hidden", req.Controls, ok)
	}
	app.HoverAt("id:terminal-term-1", core.Point{X: 100, Y: 2})
	app.Settle()
	if app.Exists("id:titlebar") || app.Exists("id:titlebar-hot-zone") {
		t.Fatal("hovering the top edge revealed chrome in fullscreen")
	}

	app.Key("f11")
	app.Settle()
	exitPlatform(t, app, true)
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if req, ok := lastWindowRequest(app, nsgotest.WindowSetControls); !ok || req.Controls.Hidden {
		t.Fatalf("restored controls request = %+v, %v, want shown", req.Controls, ok)
	}
}

func TestFullscreenFramePersistenceAndNewWindow(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	a.RestoreFrame(a.scope)
	// State-first enter reports the monitor-sized frame before the surface
	// resizes: the remembered normal frame must not be overwritten.
	fullscreenEnv(app, true)
	if a.ws.normalFrameW != normalW || a.ws.normalFrameH != normalH || a.ws.normalSurface.Width != normalW || a.ws.normalSurface.Height != normalH {
		t.Fatalf("normal cache changed during state-first enter: frame=%vx%v surface=%v", a.ws.normalFrameW, a.ws.normalFrameH, a.ws.normalSurface)
	}
	app.Resize(fsWidth, fsHeight)
	app.Settle()
	app.Advance(300 * time.Millisecond)
	app.Settle()
	app.Post(func() { a.saveFrame(a.scope, a.ws) })
	app.Settle()
	saved := a.frame.GetUntracked()
	if saved.Width != float64(normalW) || saved.Height != float64(normalH) {
		t.Fatalf("saved fullscreen frame = %vx%v, want normal %vx%v", saved.Width, saved.Height, normalW, normalH)
	}
	app.Post(func() { a.newWindow() })
	app.Settle()
	if got := app.Surface("index:1").Config(); got.Width != normalW || got.Height != normalH {
		t.Fatalf("new window from fullscreen = %vx%v, want normal %vx%v", got.Width, got.Height, normalW, normalH)
	}
}

func TestFullscreenErrorConvergesToActualState(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	a.RestoreFrame(a.scope)
	app.Key("f11")
	app.Settle()
	if !a.ws.fullscreenPending.Get() || a.ws.fullscreenActive.Get() {
		t.Fatalf("pending=%v active=%v, want waiting enter", a.ws.fullscreenPending.Get(), a.ws.fullscreenActive.Get())
	}
	app.Post(func() { a.ws.convergeFullscreenNow() })
	app.Settle()
	if a.ws.fullscreenPending.Get() || a.ws.fullscreenActive.Get() || a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 1 {
		t.Fatalf("after error converge: pending=%v active=%v mode=%v reveal=%v", a.ws.fullscreenPending.Get(), a.ws.fullscreenActive.Get(), a.ws.barMode.Get(), a.ws.reveal.Get())
	}
	if a.ws.normalFrameW != normalW || a.ws.normalFrameH != normalH {
		t.Fatalf("error converge changed normal frame to %vx%v", a.ws.normalFrameW, a.ws.normalFrameH)
	}
}

func TestFullscreenMidSlideAndRapidReversal(t *testing.T) {
	t.Run("F11 during manual sidebar slide", func(t *testing.T) {
		app, a := startFullscreenTest(t, false)
		app.Post(func() { a.ws.collapsed.Set(true) })
		app.Settle()
		app.Advance(100 * time.Millisecond)
		app.Settle()
		if a.ws.barMode.Get() != sidebarManualOverlay {
			t.Fatalf("manual slide mode = %v, want manualOverlay", a.ws.barMode.Get())
		}
		app.Announced = nil
		app.Key("f11")
		app.Settle()
		enterPlatform(t, app, true)
		app.Advance(400 * time.Millisecond)
		app.Settle()
		if !a.ws.fullscreenActive.Get() || a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 0 {
			t.Fatalf("after mid-slide fullscreen: active=%v mode=%v reveal=%v", a.ws.fullscreenActive.Get(), a.ws.barMode.Get(), a.ws.reveal.Get())
		}
		final := testGridText(t, a, "term-1")
		if len(app.Announced) != 1 || app.Announced[0] != final {
			t.Fatalf("mid-slide fullscreen announced %v, want [%s]", app.Announced, final)
		}
	})

	t.Run("rapid double F11 before platform response", func(t *testing.T) {
		app, a := startFullscreenTest(t, false)
		app.Announced = nil
		app.Key("f11")
		app.Settle()
		app.Key("f11")
		app.Settle()
		if a.ws.fullscreenPending.Get() || a.ws.fullscreenActive.Get() || a.ws.fullscreenBusy.Get() {
			t.Fatalf("after rapid double F11: pending=%v active=%v busy=%v", a.ws.fullscreenPending.Get(), a.ws.fullscreenActive.Get(), a.ws.fullscreenBusy.Get())
		}
		if a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 1 {
			t.Fatalf("after rapid double F11: mode=%v reveal=%v", a.ws.barMode.Get(), a.ws.reveal.Get())
		}
		if len(app.Announced) != 0 {
			t.Fatalf("rapid double F11 announced %v, want none", app.Announced)
		}
	})
}

func TestFullscreenTimeoutConvergesAndKeepsNormalFrame(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	a.RestoreFrame(a.scope)
	app.Key("f11")
	app.Settle()
	if !a.ws.fullscreenPending.Get() || a.ws.fullscreenActive.Get() {
		t.Fatalf("pending=%v active=%v, want waiting enter", a.ws.fullscreenPending.Get(), a.ws.fullscreenActive.Get())
	}
	app.Advance(fullscreenTimeout + 100*time.Millisecond)
	app.Settle()
	if a.ws.fullscreenPending.Get() || a.ws.fullscreenActive.Get() || a.ws.fullscreenBusy.Get() {
		t.Fatalf("after timeout: pending=%v active=%v busy=%v", a.ws.fullscreenPending.Get(), a.ws.fullscreenActive.Get(), a.ws.fullscreenBusy.Get())
	}
	if a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 1 {
		t.Fatalf("after timeout: mode=%v reveal=%v", a.ws.barMode.Get(), a.ws.reveal.Get())
	}
	if a.ws.normalFrameW != normalW || a.ws.normalFrameH != normalH {
		t.Fatalf("timeout changed normal frame to %vx%v", a.ws.normalFrameW, a.ws.normalFrameH)
	}
}

func TestFullscreenSettlesWhenSurfaceDiffersFromWindowFrame(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	// A maximized or WM-resized window can have a live surface different
	// from GTK's default frame; exit settle follows the surface size.
	app.SetWindowEnvironment("", func(e *core.Environment) {
		e.WindowFrame = core.WindowFrame{Width: 1100, Height: 800}
	})
	app.Settle()
	if a.ws.normalFrameW != 1100 || a.ws.normalFrameH != 800 {
		t.Fatalf("normal frame = %vx%v, want 1100x800", a.ws.normalFrameW, a.ws.normalFrameH)
	}
	if a.ws.normalSurface.Width != normalW || a.ws.normalSurface.Height != normalH {
		t.Fatalf("normal surface = %v, want %vx%v", a.ws.normalSurface, normalW, normalH)
	}
	enterPlatform(t, app, true)
	app.Advance(300 * time.Millisecond)
	app.Settle()
	exitPlatform(t, app, true)
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if a.ws.fullscreenActive.Get() || a.ws.fullscreenPending.Get() || a.ws.fullscreenBusy.Get() {
		t.Fatalf("exit with differing frame did not settle: active=%v pending=%v busy=%v", a.ws.fullscreenActive.Get(), a.ws.fullscreenPending.Get(), a.ws.fullscreenBusy.Get())
	}
	if a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 1 {
		t.Fatalf("after exit: mode=%v reveal=%v", a.ws.barMode.Get(), a.ws.reveal.Get())
	}
}

func TestFullscreenPreservesSidebarWidth(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	app.Post(func() { a.ws.setBarWidth(260) })
	app.Settle()
	app.Key("f11")
	app.Settle()
	enterPlatform(t, app, true)
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if got := a.ws.barWidthSig.Get(); got != 260 {
		t.Fatalf("sidebar width in fullscreen = %v, want 260", got)
	}
	app.Key("f11")
	app.Settle()
	exitPlatform(t, app, true)
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if got := a.ws.barWidthSig.Get(); got != 260 {
		t.Fatalf("restored sidebar width = %v, want 260", got)
	}
	if got := app.Find("id:tab-bar").WindowFrame().Size.Width; got != 260 {
		t.Fatalf("restored tab bar width = %v, want 260", got)
	}
	if got := app.Find("id:terminal-term-1").WindowFrame().Size.Width; got != normalW-260 {
		t.Fatalf("restored terminal width = %v, want %v", got, normalW-260)
	}
}

func TestFullscreenIsPerWindow(t *testing.T) {
	app, a := startFullscreenTest(t, false)
	app.Post(func() { a.newWindow() })
	app.Settle()
	if len(a.workspaces) != 2 {
		t.Fatalf("workspaces = %d, want 2", len(a.workspaces))
	}
	second := a.workspaces[1]
	app.SetWindowEnvironment("xTTY", func(e *core.Environment) {
		e.FullScreen = true
		e.WindowFrame = core.WindowFrame{Width: fsWidth, Height: fsHeight}
	})
	app.Surface("index:1").Resize(fsWidth, fsHeight)
	app.Settle()
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if !second.fullscreenActive.Get() || second.reveal.Get() != 0 {
		t.Fatalf("second window fullscreen: active=%v reveal=%v", second.fullscreenActive.Get(), second.reveal.Get())
	}
	if a.ws.fullscreenActive.Get() || a.ws.reveal.Get() != 1 {
		t.Fatalf("main window changed by second fullscreen: active=%v reveal=%v", a.ws.fullscreenActive.Get(), a.ws.reveal.Get())
	}
}

func TestFullscreenReducedMotionExpanded(t *testing.T) {
	app, a := startFullscreenTest(t, true)
	app.Announced = nil
	app.Key("f11")
	app.Settle()
	enterPlatform(t, app, true)
	if !a.ws.fullscreenActive.Get() || a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 0 {
		t.Fatalf("reduced enter: active=%v mode=%v reveal=%v", a.ws.fullscreenActive.Get(), a.ws.barMode.Get(), a.ws.reveal.Get())
	}
	final := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != final || !announcementsEqual(app, final) {
		t.Fatalf("reduced enter HUD=%q announced=%v, want %s once", got, app.Announced, final)
	}
	app.Announced = nil
	app.Key("f11")
	app.Settle()
	exitPlatform(t, app, true)
	if a.ws.fullscreenActive.Get() || a.ws.barMode.Get() != sidebarRest || a.ws.reveal.Get() != 1 {
		t.Fatalf("reduced exit: active=%v mode=%v reveal=%v", a.ws.fullscreenActive.Get(), a.ws.barMode.Get(), a.ws.reveal.Get())
	}
	restored := testGridText(t, a, "term-1")
	if got := a.ws.hudText.Get(); got != restored || !announcementsEqual(app, restored) {
		t.Fatalf("reduced exit HUD=%q announced=%v, want %s once", got, app.Announced, restored)
	}
}
