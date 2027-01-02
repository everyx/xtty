package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
	"xtty/internal/design"
)

func draculaConfig() config.Config {
	cfg := quietConfig()
	cfg.Terminal.Theme = "Dracula"
	return cfg
}

func testTerminalBackground(t *testing.T) core.Color {
	t.Helper()
	theme, err := terminal.GhosttyTheme("Dracula")
	if err != nil {
		t.Fatalf("resolve Dracula theme: %v", err)
	}
	return theme.Background
}

// viewClip returns the clip path of selector's resolved style.
func viewClip(t *testing.T, app *nsgotest.App, selector string) *core.ClipPath {
	t.Helper()
	v := app.Find(selector)
	if v.Style.Effects == nil {
		return nil
	}
	return v.Style.Effects.ClipPath
}

func assertClip(t *testing.T, name string, got *core.ClipPath, insets core.Edges, radii core.Corners) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s clip path missing", name)
	}
	if got.Insets != insets || got.Fractions != (core.Edges{}) {
		t.Fatalf("%s clip insets = %+v fractions %+v, want %+v", name, got.Insets, got.Fractions, insets)
	}
	if got.Radii != radii {
		t.Fatalf("%s clip radii = %+v, want %+v", name, got.Radii, radii)
	}
}

// TestTerminalCornerBorderSidebarVisible checks the single terminal pane gets
// the rounded background border only on the right window corners while the
// left corners sit against the sidebar.
func TestTerminalCornerBorderSidebarVisible(t *testing.T) {
	app, a := start(t, draculaConfig())
	app.Settle()

	outer := viewClip(t, app, "id:pane-term-1")
	inv := viewClip(t, app, "id:terminal-clip-term-1")
	R := design.RadiusWindowFallback
	assertClip(t, "pane", outer, core.Edges{}, core.Corners{TopRight: R, BottomRight: R})
	assertClip(t, "terminal", inv, core.Edges{Top: 2, Right: 2, Bottom: 2},
		core.Corners{TopRight: R - 2, BottomRight: R - 2})

	border := app.Find("id:terminal-border-term-1")
	if border == nil || border.Kind != nsgotest.KindCanvas || border.Drawing == nil {
		t.Fatal("terminal border canvas missing")
	}
	if got, want := canvasFillColor(t, border), testTerminalBackground(t); got != want {
		t.Fatalf("border fill = %#x, want terminal theme background %#x", got, want)
	}
	if got := canvasFillColor(t, border); got == a.ws.scope.Palette().Background {
		t.Fatalf("border fill = palette background %#x, want terminal theme background", got)
	}
	evenOdd := false
	for _, op := range border.Drawing.Ops {
		if op.Kind == core.DrawFill && op.EvenOdd() {
			evenOdd = true
			break
		}
	}
	if !evenOdd {
		t.Fatal("terminal border canvas did not fill its outer-minus-inner ring with even-odd")
	}
	// Terminal layout and grid stay full-bleed: the clip does not inset the
	// view or change the pane frame.
	pane := app.Find("id:pane-term-1").WindowFrame()
	term := app.Find("id:terminal-term-1").WindowFrame()
	if term != pane {
		t.Fatalf("terminal frame = %v, want full pane %v", term, pane)
	}
}

// TestTerminalCornerBorderSidebarCollapsed checks the terminal gets all four
// rounded corners when the sidebar no longer occupies the left edge.
func TestTerminalCornerBorderSidebarCollapsed(t *testing.T) {
	app, a := start(t, quietConfig(), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, CanStartDrag: true, ReduceMotion: true}))
	app.Settle()
	a.ws.scope.Post(func() { a.ws.collapsed.Set(true) })
	app.Settle()

	if got := app.Find("id:terminal-area").WindowFrame().Origin.X; got != 0 {
		t.Fatalf("terminal area x = %v, want 0 with sidebar collapsed", got)
	}
	R := design.RadiusWindowFallback
	allR := core.Corners{TopLeft: R, TopRight: R, BottomRight: R, BottomLeft: R}
	innerR := core.Corners{TopLeft: R - 2, TopRight: R - 2, BottomRight: R - 2, BottomLeft: R - 2}
	assertClip(t, "pane", viewClip(t, app, "id:pane-term-1"), core.Edges{}, allR)
	assertClip(t, "terminal", viewClip(t, app, "id:terminal-clip-term-1"), core.Edges{Top: 2, Right: 2, Bottom: 2, Left: 2}, innerR)
	if app.Find("id:terminal-border-term-1") == nil {
		t.Fatal("terminal border canvas missing with sidebar collapsed")
	}
}

// TestTerminalCornerBorderFullscreenMaximizedNoClip checks fullscreen and
// maximized windows drop the rounded border clip.
func TestTerminalCornerBorderFullscreenMaximizedNoClip(t *testing.T) {
	app, _ := startFullscreenTest(t, true)
	assertClip(t, "pane before", viewClip(t, app, "id:pane-term-1"), core.Edges{}, core.Corners{
		TopRight: design.RadiusWindowFallback, BottomRight: design.RadiusWindowFallback})

	fullscreenEnv(app, true)
	if clip := viewClip(t, app, "id:pane-term-1"); clip != nil {
		t.Fatalf("fullscreen pane clip = %+v, want none", clip)
	}
	if clip := viewClip(t, app, "id:terminal-clip-term-1"); clip != nil {
		t.Fatalf("fullscreen terminal clip = %+v, want none", clip)
	}
	if app.Exists("id:terminal-border-term-1") {
		t.Fatal("fullscreen terminal border canvas is shown")
	}

	fullscreenEnv(app, false)
	app.SetWindowEnvironment("", func(e *core.Environment) { e.Maximized = true })
	app.Settle()
	if clip := viewClip(t, app, "id:pane-term-1"); clip != nil {
		t.Fatalf("maximized pane clip = %+v, want none", clip)
	}
	if clip := viewClip(t, app, "id:terminal-clip-term-1"); clip != nil {
		t.Fatalf("maximized terminal clip = %+v, want none", clip)
	}
	if app.Exists("id:terminal-border-term-1") {
		t.Fatal("maximized terminal border canvas is shown")
	}
}

// TestTerminalCornerBorderFullscreenExitOrdering checks the corners stay
// square while the platform reports fullscreen false before the surface has
// returned to its normal size.
func TestTerminalCornerBorderFullscreenExitOrdering(t *testing.T) {
	app, a := startFullscreenTest(t, true)
	fullscreenEnv(app, true)
	app.Resize(fsWidth, fsHeight)
	app.Settle()
	if !a.ws.fullscreenActive.Get() {
		t.Fatal("fullscreen did not become active")
	}
	fullscreenEnv(app, false)
	if !a.ws.fullscreenActive.Get() {
		t.Fatal("fullscreen active cleared before the normal surface returned")
	}
	if clip := viewClip(t, app, "id:pane-term-1"); clip != nil {
		t.Fatalf("exiting fullscreen pane clip = %+v, want none", clip)
	}
	if clip := viewClip(t, app, "id:terminal-clip-term-1"); clip != nil {
		t.Fatalf("exiting fullscreen terminal clip = %+v, want none", clip)
	}
	app.Resize(normalW, normalH)
	app.Settle()
	if a.ws.fullscreenActive.Get() {
		t.Fatal("fullscreen active stayed set after normal surface returned")
	}
	assertClip(t, "restored pane", viewClip(t, app, "id:pane-term-1"), core.Edges{}, core.Corners{
		TopRight: design.RadiusWindowFallback, BottomRight: design.RadiusWindowFallback})
}

// TestTerminalCornerBorderMaterialTint checks the border band follows the
// material-tinted terminal background, not the bare window material.
func TestTerminalCornerBorderMaterialTint(t *testing.T) {
	app, a := start(t, draculaConfig(), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, CanStartDrag: true, WindowMaterial: core.WindowMaterialMica}))
	app.Settle()
	if !desktop.ShowsMaterial(a.ws.scope) {
		t.Fatal("material test environment reports no material")
	}
	border := app.Find("id:terminal-border-term-1")
	if border == nil {
		t.Fatal("material terminal border canvas missing")
	}
	want := tint(testTerminalBackground(t), materialTerminalOpacity)
	if got := canvasFillColor(t, border); got != want {
		t.Fatalf("material border fill = %#x, want tinted terminal background %#x", got, want)
	}
}

// TestTerminalCornerBorderSplitCards checks each split card gets the same
// border-like background and inset content clip using its own 8pt card
// radius, while the gaps between cards keep showing the window background.
func TestTerminalCornerBorderSplitCards(t *testing.T) {
	app, a := start(t, draculaConfig())
	app.Settle()
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	R := design.RadiusControl
	for _, key := range []string{"term-1", "term-2"} {
		if clip := viewClip(t, app, "id:pane-"+key); clip != nil {
			t.Fatalf("split pane %s outer clip = %+v, want its own CornerRadius card clip", key, clip)
		}
		pane := app.Find("id:pane-" + key)
		if pane.Style.CornerRadius != R {
			t.Fatalf("split pane %s corner radius = %v, want %v", key, pane.Style.CornerRadius, R)
		}
		assertClip(t, "split pane "+key, viewClip(t, app, "id:terminal-clip-"+key),
			core.Edges{Top: 2, Right: 2, Bottom: 2, Left: 2},
			core.Corners{TopLeft: R - 2, TopRight: R - 2, BottomRight: R - 2, BottomLeft: R - 2})
		border := app.Find("id:terminal-border-" + key)
		if border == nil || border.Kind != nsgotest.KindCanvas || border.Drawing == nil {
			t.Fatalf("split pane %s border canvas missing", key)
		}
		if got, want := canvasFillColor(t, border), testTerminalBackground(t); got != want {
			t.Fatalf("split pane %s border fill = %#x, want terminal theme background %#x", key, got, want)
		}
		evenOdd := false
		for _, op := range border.Drawing.Ops {
			if op.Kind == core.DrawFill && op.EvenOdd() {
				evenOdd = true
				break
			}
		}
		if !evenOdd {
			t.Fatalf("split pane %s border canvas did not fill its ring even-odd", key)
		}
	}
	first := app.Find("id:pane-term-1").WindowFrame()
	second := app.Find("id:pane-term-2").WindowFrame()
	if gap := second.Origin.X - (first.Origin.X + first.Size.Width); gap != core.Points(tabBarPadding) {
		t.Fatalf("split card gap = %v, want %v between cards", gap, core.Points(tabBarPadding))
	}
}
