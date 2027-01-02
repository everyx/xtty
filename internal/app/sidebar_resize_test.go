package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/design"
)

// assertResizeLine checks the sidebar resize strip and its visual line in
// the given state: 8pt strip with the col-resize cursor, 1pt line at the
// strip's right edge with its transform origin there, accent fill, target
// opacity and horizontal scale, and transition duration (zero for none).
func assertResizeLine(t *testing.T, app *nsgotest.App, wantOpacity, wantScale float32, wantTransition time.Duration) {
	t.Helper()
	strip := app.Find("id:tab-bar-resize")
	if strip == nil {
		t.Fatal("resize strip missing")
	}
	if got := strip.WindowFrame().Size.Width; got != 8 {
		t.Fatalf("resize strip width = %v, want 8", got)
	}
	if got := strip.Style.Cursor; got != core.CursorColResize {
		t.Fatalf("resize strip cursor = %v, want col-resize", got)
	}
	if got := app.CursorAt("id:tab-bar-resize").Cursor; got != core.CursorColResize {
		t.Fatalf("cursor over resize strip = %v, want col-resize", got)
	}
	line := app.Find("id:tab-bar-resize-line")
	if line == nil {
		t.Fatal("resize line missing")
	}
	if got := line.Frame.Size.Width; got != 1 {
		t.Fatalf("resize line layout width = %v, want 1", got)
	}
	if got := line.Style.Background; got == core.Transparent || uint32(got)&0xff == 0 {
		t.Fatalf("resize line background = %#x, want the accent", got)
	}
	if got := line.Style.Opacity; absf(got-wantOpacity) > 0.01 {
		t.Fatalf("resize line opacity = %v, want ~%v", got, wantOpacity)
	}
	if got := line.Style.Transform.ScaleX; absf(got-wantScale) > 0.001 {
		t.Fatalf("resize line ScaleX = %v, want %v", got, wantScale)
	}
	if origin := line.Style.Origin; absf(float32(origin.X)-0.5) > 0.01 || absf(float32(origin.Y)) > 0.01 {
		t.Fatalf("resize line transform origin = %+v, want right edge (0.5, 0)", origin)
	}
	tr := line.Style.Transition
	if tr.Duration != wantTransition {
		t.Fatalf("resize line transition duration = %v, want %v", tr.Duration, wantTransition)
	}
	if wantTransition == 0 {
		if tr != (core.Transition{}) {
			t.Fatalf("resize line transition = %+v, want zero", tr)
		}
	} else {
		if tr.Easing != design.EaseEnter {
			t.Fatalf("resize line transition easing = %+v, want %+v", tr.Easing, design.EaseEnter)
		}
		if tr.Properties != core.TransitionOpacity|core.TransitionTransform {
			t.Fatalf("resize line transition properties = %v, want opacity|transform", tr.Properties)
		}
		if tr.Properties&core.TransitionLayout != 0 || tr.Properties&(core.TransitionBackground|core.TransitionBorder) != 0 {
			t.Fatalf("resize line transition properties = %v, want no layout/background/border", tr.Properties)
		}
	}
}

// TestSidebarResizeHoverAndDragFeedback checks the sidebar resize strip
// line follows hover, drag and release: transparent at rest, accent at
// ~0.55 opacity on hover, full accent at 2x scale while dragging, and back
// to hover after releasing on the strip.
func TestSidebarResizeHoverAndDragFeedback(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	if a.ws.barHandleHover.Get() || a.ws.barDragging.Get() {
		t.Fatalf("initial hover=%v dragging=%v, want both false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0, 1, design.MotionFast)

	// Hover: accent at ~0.55 opacity, unscaled, 1pt wide, right edge at
	// the strip's right edge.
	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.Settle()
	if !a.ws.barHandleHover.Get() || a.ws.barDragging.Get() {
		t.Fatalf("after hover: hover=%v dragging=%v, want true/false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0.55, 1, design.MotionFast)
	strip := app.Find("id:tab-bar-resize").WindowFrame()
	line := app.Find("id:tab-bar-resize-line").WindowFrame()
	if line.Origin.X+line.Size.Width != strip.Origin.X+strip.Size.Width {
		t.Fatalf("resize line right edge = %v, strip right edge = %v", line.Origin.X+line.Size.Width, strip.Origin.X+strip.Size.Width)
	}

	// Press: dragging at full accent and 2x horizontal scale.
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if !a.ws.barDragging.Get() {
		t.Fatal("after mouse down: barDragging = false, want true")
	}
	assertResizeLine(t, app, 1, 2, design.MotionFast)

	// Release on the strip: dragging ends, hover stays and the line returns
	// to the hover style.
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if a.ws.barDragging.Get() {
		t.Fatal("after mouse up: barDragging = true, want false")
	}
	if !a.ws.barHandleHover.Get() {
		t.Fatal("after mouse up: barHandleHover = false, want true")
	}
	assertResizeLine(t, app, 0.55, 1, design.MotionFast)

	app.HoverOut()
	app.Settle()
	if a.ws.barHandleHover.Get() {
		t.Fatal("after HoverOut: barHandleHover = true, want false")
	}
	assertResizeLine(t, app, 0, 1, design.MotionFast)
}

// TestSidebarResizeOffStripReleaseClearsDrag checks a drag started on the
// handle and released over the terminal area still ends dragging, clears
// hover, keeps the new width and leaves the line at rest.
func TestSidebarResizeOffStripReleaseClearsDrag(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if !a.ws.barDragging.Get() {
		t.Fatal("after mouse down: barDragging = false, want true")
	}

	// Move off the strip into the terminal area and release there.
	app.HoverAt("id:terminal-area", core.Point{X: 84, Y: 100})
	app.Settle()
	if !a.ws.barDragging.Get() {
		t.Fatal("mid-drag over terminal: barDragging = false, want true")
	}
	if a.ws.barHandleHover.Get() {
		t.Fatal("mid-drag over terminal: barHandleHover = true, want false")
	}
	assertResizeLine(t, app, 1, 2, design.MotionFast)

	app.MouseUpAt("id:terminal-area", core.Point{X: 84, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if a.ws.barDragging.Get() {
		t.Fatal("after off-strip release: barDragging = true, want false")
	}
	if a.ws.barHandleHover.Get() {
		t.Fatal("after off-strip release: barHandleHover = true, want false")
	}
	if got := a.ws.barWidthSig.Get(); got != tabBarWidth+88 {
		t.Fatalf("after off-strip release width = %v, want %v", got, core.Points(tabBarWidth)+88)
	}
	assertResizeLine(t, app, 0, 1, design.MotionFast)
	line := app.Find("id:tab-bar-resize-line")
	wantAccent := a.ws.scope.ResolveColor(a.ws.scope.Palette().Accent)
	if got := a.ws.scope.ResolveColor(line.Style.Background); got != wantAccent {
		t.Fatalf("resize line background = %#x, want palette accent %#x", got, wantAccent)
	}
}

// TestSidebarResizeHoverOutClearsDrag checks leaving the window mid-drag
// clears both hover and dragging so a subsequent drag move cannot resize
// the bar and tab drops are not rejected by a stuck drag.
func TestSidebarResizeHoverOutClearsDrag(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if !a.ws.barHandleHover.Get() || !a.ws.barDragging.Get() {
		t.Fatalf("before HoverOut: hover=%v dragging=%v, want both true", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 1, 2, design.MotionFast)

	app.HoverOut()
	app.Settle()
	if a.ws.barHandleHover.Get() || a.ws.barDragging.Get() {
		t.Fatalf("after HoverOut: hover=%v dragging=%v, want both false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0, 1, design.MotionFast)

	// Releasing the held button afterwards and moving over the terminal no
	// longer resizes the bar.
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	width := a.ws.barWidthSig.Get()
	app.HoverAt("id:terminal-area", core.Point{X: 120, Y: 100})
	app.Settle()
	if got := a.ws.barWidthSig.Get(); got != width {
		t.Fatalf("bar width after leaving window = %v, want %v", got, width)
	}
	if a.ws.barDragging.Get() || a.ws.barHandleHover.Get() {
		t.Fatalf("after leaving window: hover=%v dragging=%v, want both false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
}

// TestSidebarResizeDoubleClickReset checks a double click on the strip
// restores the default width without entering dragging, keeps hover styling
// and flashes no HUD or announcement.
func TestSidebarResizeDoubleClickReset(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	a.ws.scope.Post(func() { a.ws.setBarWidth(core.Points(tabBarWidth) + 88) })
	app.Settle()
	if got := a.ws.barWidthSig.Get(); got != core.Points(tabBarWidth)+88 {
		t.Fatalf("widened width = %v, want %v", got, core.Points(tabBarWidth)+88)
	}

	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.Settle()
	assertResizeLine(t, app, 0.55, 1, design.MotionFast)

	// First click.
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if a.ws.barDragging.Get() || !a.ws.barHandleHover.Get() {
		t.Fatalf("after first click: hover=%v dragging=%v, want true/false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0.55, 1, design.MotionFast)

	// Second click: resets the width in the double-click branch and never
	// enters dragging.
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if got := a.ws.barWidthSig.Get(); got != core.Points(tabBarWidth) {
		t.Fatalf("after double-click reset width = %v, want %v", got, core.Points(tabBarWidth))
	}
	if a.ws.barDragging.Get() {
		t.Fatal("double-click reset entered dragging")
	}
	if !a.ws.barHandleHover.Get() {
		t.Fatal("double-click reset cleared hover")
	}
	assertResizeLine(t, app, 0.55, 1, design.MotionFast)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if a.ws.barDragging.Get() || !a.ws.barHandleHover.Get() {
		t.Fatalf("after double click: hover=%v dragging=%v, want true/false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0.55, 1, design.MotionFast)
	if got := a.ws.hudText.Get(); got != "" {
		t.Fatalf("sidebar reset flashed size HUD %q, want none", got)
	}
	if len(app.Announced) != 0 {
		t.Fatalf("sidebar reset announced %q, want none", app.Announced)
	}
}

// TestSidebarResizeFeedbackReducedMotion checks reduced motion zeroes the
// strip line's transition while hover and drag styles still apply.
func TestSidebarResizeFeedbackReducedMotion(t *testing.T) {
	app, a := start(t, quietConfig(), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Settle()
	assertResizeLine(t, app, 0, 1, 0)

	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.Settle()
	assertResizeLine(t, app, 0.55, 1, 0)

	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if !a.ws.barDragging.Get() {
		t.Fatal("reduced motion drag: barDragging = false, want true")
	}
	assertResizeLine(t, app, 1, 2, 0)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	assertResizeLine(t, app, 0.55, 1, 0)
}

// TestSidebarResizeFullscreenCleanupClearsState checks fullscreen entry
// clears both the hover and drag signals.
func TestSidebarResizeFullscreenCleanupClearsState(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if !a.ws.barHandleHover.Get() || !a.ws.barDragging.Get() {
		t.Fatalf("before fullscreen cleanup: hover=%v dragging=%v, want both true", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	a.ws.fullscreenEnteredCleanup()
	app.Settle()
	if a.ws.barHandleHover.Get() || a.ws.barDragging.Get() {
		t.Fatalf("after fullscreen cleanup: hover=%v dragging=%v, want both false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0, 1, design.MotionFast)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
}
