package app

import (
	"sort"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/design"
)

// canvasRect is a DrawRect operation in canvas points.
type canvasRect struct {
	X, Y, W, H float32
}

// canvasFillRects returns v's recorded DrawRect operations, checking that v
// is a drawn canvas and has at least one.
func canvasFillRects(t *testing.T, v *nsgotest.View) []canvasRect {
	t.Helper()
	if v.Kind != nsgotest.KindCanvas {
		t.Fatalf("%s is kind %v, want a Canvas", viewName(v), v.Kind)
	}
	if v.Drawing == nil {
		t.Fatalf("%s has no drawing", viewName(v))
	}
	var rects []canvasRect
	for _, op := range v.Drawing.Ops {
		if op.Kind == core.DrawRect {
			rects = append(rects, canvasRect{X: op.X, Y: op.Y, W: op.W, H: op.H})
		}
	}
	if len(rects) == 0 {
		t.Fatalf("%s recorded no DrawRect ops", viewName(v))
	}
	return rects
}

// canvasFillColor returns v's recorded fill color, checking that v is a
// drawn canvas and sets one.
func canvasFillColor(t *testing.T, v *nsgotest.View) core.Color {
	t.Helper()
	if v.Kind != nsgotest.KindCanvas {
		t.Fatalf("%s is kind %v, want a Canvas", viewName(v), v.Kind)
	}
	if v.Drawing == nil {
		t.Fatalf("%s has no drawing", viewName(v))
	}
	for _, op := range v.Drawing.Ops {
		if op.Kind == core.DrawFillColor {
			return op.Color
		}
	}
	t.Fatalf("%s recorded no fill color", viewName(v))
	return 0
}

func viewName(v *nsgotest.View) string {
	if id := v.Props.TestID; id != "" {
		return "id:" + id
	}
	return "view"
}

// dividerHandles returns the split handles (role:adjustable; the dock
// gives them no label or test id) left to right, top to bottom.
func dividerHandles(app *nsgotest.App) []*nsgotest.View {
	out := app.Query("role:adjustable")
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].WindowFrame(), out[j].WindowFrame()
		if a.Origin.X != b.Origin.X {
			return a.Origin.X < b.Origin.X
		}
		return a.Origin.Y < b.Origin.Y
	})
	return out
}

// dividerLine is handle's line view: the band's first child.
func dividerLine(t *testing.T, handle *nsgotest.View) *nsgotest.View {
	t.Helper()
	if len(handle.Children) == 0 {
		t.Fatalf("handle %v has no line child", handle.Props)
	}
	return handle.Children[0]
}

// dividerCanvas is line's drawn Canvas child.
func dividerCanvas(t *testing.T, line *nsgotest.View) *nsgotest.View {
	t.Helper()
	if len(line.Children) == 0 {
		t.Fatalf("divider line has no canvas child")
	}
	canvas := line.Children[0]
	if canvas.Kind != nsgotest.KindCanvas || canvas.Drawing == nil {
		t.Fatalf("divider line child = kind %v drawing nil=%v, want a drawn Canvas", canvas.Kind, canvas.Drawing == nil)
	}
	return canvas
}

// dividerPoint is handle's centre in terminal-area coordinates, the
// space HoverAt and Touch take.
func dividerPoint(t *testing.T, app *nsgotest.App, handle *nsgotest.View) core.Point {
	t.Helper()
	area := app.Find("id:terminal-area")
	if area == nil {
		t.Fatal("no terminal-area to address handles in")
	}
	f, a := handle.WindowFrame(), area.WindowFrame()
	return core.Point{
		X: f.Origin.X + f.Size.Width/2 - a.Origin.X,
		Y: f.Origin.Y + f.Size.Height/2 - a.Origin.Y,
	}
}

// assertDividerLine checks handle index's line in its current state:
// opacity, transition, no background fill, and the Canvas drawing the
// exact ResizeLine thickness centered on its frame (vertical line when
// verticalLine, else horizontal line).
func assertDividerLine(t *testing.T, app *nsgotest.App, index int, wantOpacity float32, wantAccent core.Color, verticalLine bool, transition time.Duration) {
	t.Helper()
	assertDividerLineWithin(t, app, index, wantOpacity, wantAccent, verticalLine, transition, 0.001)
}

// assertDividerLineWithin checks the line and allows up to centerTolerance
// points of center drift from fractional layout rounding.
func assertDividerLineWithin(t *testing.T, app *nsgotest.App, index int, wantOpacity float32, wantAccent core.Color, verticalLine bool, transition time.Duration, centerTolerance float32) {
	t.Helper()
	handles := dividerHandles(app)
	if index >= len(handles) {
		t.Fatalf("handle %d missing: %d handles", index, len(handles))
	}
	line := dividerLine(t, handles[index])
	if got := line.Style.Background; got != core.Transparent {
		t.Fatalf("handle %d line background = %#x, want transparent", index, got)
	}
	if got := line.Style.Opacity; absf(got-wantOpacity) > 0.01 {
		t.Fatalf("handle %d line opacity = %v, want ~%v", index, got, wantOpacity)
	}
	if line.Style.Transform != (core.Transform{}) {
		t.Fatalf("handle %d line transform = %+v, want none", index, line.Style.Transform)
	}
	tr := line.Style.Transition
	if tr.Duration != transition {
		t.Fatalf("handle %d line transition = %v, want %v", index, tr.Duration, transition)
	}
	if transition == 0 {
		if tr != (core.Transition{}) {
			t.Fatalf("handle %d line transition = %+v, want zero", index, tr)
		}
	} else {
		if tr.Easing != design.EaseEnter {
			t.Fatalf("handle %d line transition easing = %+v, want %+v", index, tr.Easing, design.EaseEnter)
		}
		if tr.Properties != core.TransitionOpacity {
			t.Fatalf("handle %d line transition properties = %v, want opacity only", index, tr.Properties)
		}
	}
	canvas := dividerCanvas(t, line)
	if got := canvas.Props.PointerEvents; got != core.PointerEventsNone {
		t.Fatalf("handle %d line pointer events = %v, want none", index, got)
	}
	if !canvas.Props.ElementsHidden {
		t.Fatalf("handle %d line is not hidden from accessibility", index)
	}
	if got := canvasFillColor(t, canvas); got != wantAccent {
		t.Fatalf("handle %d line fill = %#x, want accent %#x", index, got, wantAccent)
	}
	rects := canvasFillRects(t, canvas)
	if len(rects) != 1 {
		t.Fatalf("handle %d recorded %d rects, want 1", index, len(rects))
	}
	rect := rects[0]
	thickness := float32(design.ResizeLine)
	handleFrame, lineFrame, canvasFrame := handles[index].WindowFrame(), line.WindowFrame(), canvas.WindowFrame()
	if verticalLine {
		if got := canvas.Frame.Size.Width; float32(got) <= thickness {
			t.Fatalf("handle %d vertical line frame width = %v, want wider than %v", index, got, thickness)
		}
		if absf(rect.W-thickness) > 0.001 {
			t.Fatalf("handle %d vertical line thickness = %v, want %v", index, rect.W, thickness)
		}
		if wantX := (float32(canvas.Frame.Size.Width) - thickness) / 2; absf(rect.X-wantX) > 0.001 {
			t.Fatalf("handle %d vertical line x = %v, want %v", index, rect.X, wantX)
		}
		if absf(rect.Y) > 0.001 || absf(rect.H-float32(canvas.Frame.Size.Height)) > 0.001 {
			t.Fatalf("handle %d vertical line rect = %+v, want y=0 height=%v", index, rect, canvas.Frame.Size.Height)
		}
		handleCenter := float32(handleFrame.Origin.X) + float32(handleFrame.Size.Width)/2
		lineCenter := float32(lineFrame.Origin.X) + float32(lineFrame.Size.Width)/2
		canvasCenter := float32(canvasFrame.Origin.X) + float32(canvasFrame.Size.Width)/2
		drawCenter := float32(canvasFrame.Origin.X) + rect.X + rect.W/2
		for name, got := range map[string]float32{"line": lineCenter, "canvas": canvasCenter, "drawn line": drawCenter} {
			if absf(got-handleCenter) > centerTolerance {
				t.Fatalf("handle %d vertical %s center = %v, want handle center %v", index, name, got, handleCenter)
			}
		}
	} else {
		if got := canvas.Frame.Size.Height; float32(got) <= thickness {
			t.Fatalf("handle %d horizontal line frame height = %v, want wider than %v", index, got, thickness)
		}
		if absf(rect.H-thickness) > 0.001 {
			t.Fatalf("handle %d horizontal line thickness = %v, want %v", index, rect.H, thickness)
		}
		if wantY := (float32(canvas.Frame.Size.Height) - thickness) / 2; absf(rect.Y-wantY) > 0.001 {
			t.Fatalf("handle %d horizontal line y = %v, want %v", index, rect.Y, wantY)
		}
		if absf(rect.X) > 0.001 || absf(rect.W-float32(canvas.Frame.Size.Width)) > 0.001 {
			t.Fatalf("handle %d horizontal line rect = %+v, want x=0 width=%v", index, rect, canvas.Frame.Size.Width)
		}
		handleCenter := float32(handleFrame.Origin.Y) + float32(handleFrame.Size.Height)/2
		lineCenter := float32(lineFrame.Origin.Y) + float32(lineFrame.Size.Height)/2
		canvasCenter := float32(canvasFrame.Origin.Y) + float32(canvasFrame.Size.Height)/2
		drawCenter := float32(canvasFrame.Origin.Y) + rect.Y + rect.H/2
		for name, got := range map[string]float32{"line": lineCenter, "canvas": canvasCenter, "drawn line": drawCenter} {
			if absf(got-handleCenter) > centerTolerance {
				t.Fatalf("handle %d horizontal %s center = %v, want handle center %v", index, name, got, handleCenter)
			}
		}
	}
}

// TestSplitDividerHandleFeedback checks the split divider line's opacity
// follows its own handle's idle, hovered, pressed and dragging states
// (#56): invisible at rest, accent at ~0.55 opacity on hover, full opacity
// while pressed and while dragging even after the pointer leaves the 3pt
// band, never lighting the sibling divider.
func TestSplitDividerHandleFeedback(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	if got := len(app.Query("role:adjustable")); got != 0 {
		t.Fatalf("single pane shows %d adjustable handles, want 0", got)
	}
	accent := a.ws.scope.ResolveColor(a.ws.scope.Palette().Accent)

	split := func() {
		a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
		app.Settle()
	}
	split() // term-2 right of term-1
	split() // term-3 right of term-2: two dividers
	handles := dividerHandles(app)
	if len(handles) != 2 {
		t.Fatalf("two splits show %d handles, want 2", len(handles))
	}

	// Idle: both lines invisible, with the opacity transition armed so
	// entering a state animates.
	assertDividerLine(t, app, 0, 0, accent, true, design.MotionFast)
	assertDividerLine(t, app, 1, 0, accent, true, design.MotionFast)

	pt := dividerPoint(t, app, handles[0])

	// Hovered: accent at ~0.55 opacity on that handle only.
	app.HoverAt("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 0.55, accent, true, design.MotionFast)
	assertDividerLine(t, app, 1, 0, accent, true, design.MotionFast)

	// Pressed: full opacity.
	f := app.Touch("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 1, accent, true, design.MotionFast)
	assertDividerLine(t, app, 1, 0, accent, true, design.MotionFast)

	// Dragging well outside the 3pt band: still full opacity, sibling
	// untouched.
	f.Move(core.Point{X: pt.X + 40, Y: pt.Y})
	assertDividerLine(t, app, 0, 1, accent, true, design.MotionFast)
	assertDividerLine(t, app, 1, 0, accent, true, design.MotionFast)
	f.Move(core.Point{X: pt.X + 120, Y: pt.Y})
	assertDividerLine(t, app, 0, 1, accent, true, design.MotionFast)
	assertDividerLine(t, app, 1, 0, accent, true, design.MotionFast)

	// Release with the pointer gone: back to idle. Hovering the moved
	// divider again lights it at hover opacity.
	f.Lift()
	app.HoverOut()
	assertDividerLine(t, app, 0, 0, accent, true, design.MotionFast)
	assertDividerLine(t, app, 1, 0, accent, true, design.MotionFast)
	pt = dividerPoint(t, app, dividerHandles(app)[0])
	app.HoverAt("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 0.55, accent, true, design.MotionFast)
	app.HoverOut()
	assertDividerLine(t, app, 0, 0, accent, true, design.MotionFast)

	// A press released without dragging also settles: pressed while
	// down, idle once the pointer leaves.
	pt = dividerPoint(t, app, dividerHandles(app)[1])
	f = app.Touch("id:terminal-area", pt)
	assertDividerLine(t, app, 1, 1, accent, true, design.MotionFast)
	assertDividerLine(t, app, 0, 0, accent, true, design.MotionFast)
	f.Lift()
	app.HoverOut()
	assertDividerLine(t, app, 1, 0, accent, true, design.MotionFast)
}

// TestSplitDividerHorizontalLineFeedback checks a vertical stack (base.Vertical
// split axis) draws a horizontal 2pt line: its Canvas frame is 4pt high and
// the drawn rect is 2pt tall.
func TestSplitDividerHorizontalLineFeedback(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, false) })
	app.Settle()
	handles := dividerHandles(app)
	if len(handles) != 1 {
		t.Fatalf("one vertical split shows %d handles, want 1", len(handles))
	}
	accent := a.ws.scope.ResolveColor(a.ws.scope.Palette().Accent)
	assertDividerLine(t, app, 0, 0, accent, false, design.MotionFast)

	pt := dividerPoint(t, app, handles[0])
	app.HoverAt("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 0.55, accent, false, design.MotionFast)
	f := app.Touch("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 1, accent, false, design.MotionFast)
	f.Move(core.Point{X: pt.X, Y: pt.Y + 60})
	assertDividerLine(t, app, 0, 1, accent, false, design.MotionFast)
	f.Lift()
	app.HoverOut()
	assertDividerLine(t, app, 0, 0, accent, false, design.MotionFast)
}

// TestSplitDividerHandleReducedMotion checks reduced motion zeroes the
// divider line's transition while the state opacities still apply (#56).
func TestSplitDividerHandleReducedMotion(t *testing.T) {
	app, a := start(t, quietConfig(), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Settle()
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	handles := dividerHandles(app)
	if len(handles) != 1 {
		t.Fatalf("one split shows %d handles, want 1", len(handles))
	}
	accent := a.ws.scope.ResolveColor(a.ws.scope.Palette().Accent)
	assertDividerLine(t, app, 0, 0, accent, true, 0)

	pt := dividerPoint(t, app, handles[0])
	app.HoverAt("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 0.55, accent, true, 0)
	line := dividerLine(t, dividerHandles(app)[0])
	if tr := line.Style.Transition; tr != (core.Transition{}) {
		t.Fatalf("hovered line transition under reduced motion = %+v, want zero", tr)
	}
}
