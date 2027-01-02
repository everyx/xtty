package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/design"
)

// assertResizeLine checks the sidebar resize strip and its visual line in
// the given state: 8pt strip with the col-resize cursor, an 8pt Canvas
// drawing the 2pt accent line anchored to the strip's right edge, target
// opacity with no transform, and an opacity-only transition (zero for none).
func assertResizeLine(t *testing.T, app *nsgotest.App, wantOpacity float32, wantTransition time.Duration) {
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
	if line.Kind != nsgotest.KindCanvas || line.Drawing == nil {
		t.Fatalf("resize line = kind %v drawing nil=%v, want a drawn Canvas", line.Kind, line.Drawing == nil)
	}
	if got := line.Style.Background; got != 0 {
		// A Canvas draws its own line; it must not also fill a layout background.
		t.Fatalf("resize line background = %#x, want none", got)
	}
	if got := line.Props.PointerEvents; got != core.PointerEventsNone {
		t.Fatalf("resize line pointer events = %v, want none", got)
	}
	if !line.Props.ElementsHidden {
		t.Fatal("resize line is not hidden from accessibility")
	}
	stripFrame := strip.WindowFrame()
	lineFrame := line.WindowFrame()
	if lineFrame.Origin != stripFrame.Origin || lineFrame.Size != stripFrame.Size {
		t.Fatalf("resize line frame = %v, want the strip frame %v", lineFrame, stripFrame)
	}
	if got := line.Style.Opacity; absf(got-wantOpacity) > 0.01 {
		t.Fatalf("resize line opacity = %v, want ~%v", got, wantOpacity)
	}
	if line.Style.Transform != (core.Transform{}) {
		t.Fatalf("resize line transform = %+v, want none", line.Style.Transform)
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
		if tr.Properties != core.TransitionOpacity {
			t.Fatalf("resize line transition properties = %v, want opacity only", tr.Properties)
		}
		if tr.Properties&(core.TransitionTransform|core.TransitionLayout|core.TransitionBackground|core.TransitionBorder) != 0 {
			t.Fatalf("resize line transition properties = %v, want no transform/layout/background/border", tr.Properties)
		}
	}
	if got := canvasFillColor(t, line); got == core.Transparent || got == 0 {
		t.Fatalf("resize line fill = %#x, want the accent", got)
	}
	rects := canvasFillRects(t, line)
	if len(rects) != 1 {
		t.Fatalf("resize line recorded %d rects, want 1", len(rects))
	}
	rect := rects[0]
	thickness := float32(design.ResizeLine)
	if absf(rect.W-thickness) > 0.001 {
		t.Fatalf("resize line rect width = %v, want %v", rect.W, thickness)
	}
	if absf(rect.X+rect.W-float32(lineFrame.Size.Width)) > 0.001 {
		t.Fatalf("resize line rect right edge = %v, want %v", rect.X+rect.W, lineFrame.Size.Width)
	}
	if absf(rect.Y) > 0.001 || absf(rect.H-float32(lineFrame.Size.Height)) > 0.001 {
		t.Fatalf("resize line rect = %+v, want y=0 height=%v", rect, lineFrame.Size.Height)
	}
}

// TestSidebarResizeHoverAndDragFeedback checks the sidebar resize strip
// line follows hover, drag and release: invisible at rest, ~0.55 opacity
// on hover, full opacity while dragging, and back to hover after releasing
// on the strip, always at the fixed 2pt logical width.
func TestSidebarResizeHoverAndDragFeedback(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	if a.ws.barHandleHover.Get() || a.ws.barDragging.Get() {
		t.Fatalf("initial hover=%v dragging=%v, want both false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0, design.MotionFast)

	// Hover: ~0.55 opacity at the fixed 2pt width, right edge at the
	// strip's right edge.
	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.Settle()
	if !a.ws.barHandleHover.Get() || a.ws.barDragging.Get() {
		t.Fatalf("after hover: hover=%v dragging=%v, want true/false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0.55, design.MotionFast)

	// Press: dragging at full opacity and the same fixed 2pt width.
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if !a.ws.barDragging.Get() {
		t.Fatal("after mouse down: barDragging = false, want true")
	}
	assertResizeLine(t, app, 1, design.MotionFast)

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
	assertResizeLine(t, app, 0.55, design.MotionFast)

	app.HoverOut()
	app.Settle()
	if a.ws.barHandleHover.Get() {
		t.Fatal("after HoverOut: barHandleHover = true, want false")
	}
	assertResizeLine(t, app, 0, design.MotionFast)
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
	assertResizeLine(t, app, 1, design.MotionFast)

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
	assertResizeLine(t, app, 0, design.MotionFast)
	line := app.Find("id:tab-bar-resize-line")
	wantAccent := a.ws.scope.ResolveColor(a.ws.scope.Palette().Accent)
	if got := canvasFillColor(t, line); got != wantAccent {
		t.Fatalf("resize line fill = %#x, want palette accent %#x", got, wantAccent)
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
	assertResizeLine(t, app, 1, design.MotionFast)

	app.HoverOut()
	app.Settle()
	if a.ws.barHandleHover.Get() || a.ws.barDragging.Get() {
		t.Fatalf("after HoverOut: hover=%v dragging=%v, want both false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0, design.MotionFast)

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
	assertResizeLine(t, app, 0.55, design.MotionFast)

	// First click.
	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if a.ws.barDragging.Get() || !a.ws.barHandleHover.Get() {
		t.Fatalf("after first click: hover=%v dragging=%v, want true/false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0.55, design.MotionFast)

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
	assertResizeLine(t, app, 0.55, design.MotionFast)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if a.ws.barDragging.Get() || !a.ws.barHandleHover.Get() {
		t.Fatalf("after double click: hover=%v dragging=%v, want true/false", a.ws.barHandleHover.Get(), a.ws.barDragging.Get())
	}
	assertResizeLine(t, app, 0.55, design.MotionFast)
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
	assertResizeLine(t, app, 0, 0)

	app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
	app.Settle()
	assertResizeLine(t, app, 0.55, 0)

	app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	if !a.ws.barDragging.Get() {
		t.Fatal("reduced motion drag: barDragging = false, want true")
	}
	assertResizeLine(t, app, 1, 0)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
	app.Settle()
	assertResizeLine(t, app, 0.55, 0)
}

// TestResizeLineThicknessAcrossPixelRatios checks the sidebar line and both
// split divider axes keep their exact 2pt logical thickness at fractional
// display scales: the Canvas Draw rects stay 2pt in logical points, no
// transform or width feedback is applied, and the sidebar rect stays
// right-anchored inside its 8pt Canvas.
func TestResizeLineThicknessAcrossPixelRatios(t *testing.T) {
	for _, ratio := range []float32{1.25, 1.5} {
		t.Run(fmt.Sprintf("%gx", ratio), func(t *testing.T) {
			app, a := start(t, quietConfig(), nsgotest.Environment(core.Environment{
				Idiom: core.IdiomDesktop, CanStartDrag: true, PixelRatio: ratio}))
			app.Settle()
			assertResizeLine(t, app, 0, design.MotionFast)

			app.HoverAt("id:tab-bar-resize", core.Point{X: 4, Y: 100})
			app.Settle()
			assertResizeLine(t, app, 0.55, design.MotionFast)

			app.MouseDownAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
			app.Settle()
			assertResizeLine(t, app, 1, design.MotionFast)
			app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
			app.Settle()

			// Split right, then split the active pane below: one vertical
			// line (width 2) and one horizontal line (height 2).
			a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
			app.Settle()
			a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, false) })
			app.Settle()
			handles := dividerHandles(app)
			if len(handles) != 2 {
				t.Fatalf("mixed splits show %d handles, want 2", len(handles))
			}
			accent := a.ws.scope.ResolveColor(a.ws.scope.Palette().Accent)
			var verticalSeen, horizontalSeen bool
			for i, h := range handles {
				vertical := h.WindowFrame().Size.Height > h.WindowFrame().Size.Width
				if vertical {
					verticalSeen = true
				} else {
					horizontalSeen = true
				}
				assertDividerLineWithin(t, app, i, 0, accent, vertical, design.MotionFast, 0.5)
			}
			if !verticalSeen || !horizontalSeen {
				t.Fatalf("split handles = vertical:%v horizontal:%v, want both axes", verticalSeen, horizontalSeen)
			}
		})
	}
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
	assertResizeLine(t, app, 0, design.MotionFast)
	app.MouseUpAt("id:tab-bar-resize", core.Point{X: 4, Y: 100}, core.MouseButtonLeft)
}
