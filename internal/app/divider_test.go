package app

import (
	"sort"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/design"
)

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

func dividerAlpha(c core.Color) float32 {
	return float32(uint32(c)&0xff) / 255
}

func dividerRGB(c core.Color) uint32 {
	return uint32(c) >> 8
}

// assertDividerLine checks handle index's line in its current state:
// wantAlpha is the expected fill alpha, wantRGB the accent's RGB (0 for
// none: the line must then be transparent), and transition the expected
// line transition duration.
func assertDividerLine(t *testing.T, app *nsgotest.App, index int, wantAlpha float32, wantRGB uint32, transition time.Duration) {
	t.Helper()
	handles := dividerHandles(app)
	if index >= len(handles) {
		t.Fatalf("handle %d missing: %d handles", index, len(handles))
	}
	line := dividerLine(t, handles[index])
	bg := line.Style.Background
	if wantRGB == 0 {
		if bg != core.Transparent {
			t.Fatalf("handle %d idle line = %#x, want transparent", index, bg)
		}
	} else {
		if got := dividerRGB(bg); got != wantRGB {
			t.Fatalf("handle %d line RGB = %#x, want accent %#x (bg %#x)", index, got, wantRGB, bg)
		}
		if got := dividerAlpha(bg); got < wantAlpha-0.01 || got > wantAlpha+0.01 {
			t.Fatalf("handle %d line alpha = %v, want ~%v (bg %#x)", index, got, wantAlpha, bg)
		}
	}
	if got := line.Style.Transition.Duration; got != transition {
		t.Fatalf("handle %d line transition = %v, want %v", index, line.Style.Transition.Duration, transition)
	}
	// The line stays 1pt wide in a side-by-side split whatever the state.
	if w := line.WindowFrame().Size.Width; w != 1 {
		t.Fatalf("handle %d line width = %v, want 1", index, w)
	}
}

// TestSplitDividerHandleFeedback checks the split divider line's fill
// follows its own handle's idle, hovered, pressed and dragging states
// (#56): transparent at rest, accent at ~0.55 alpha on hover, full
// accent while pressed and while dragging even after the pointer
// leaves the 3pt band, never lighting the sibling divider.
func TestSplitDividerHandleFeedback(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	if got := len(app.Query("role:adjustable")); got != 0 {
		t.Fatalf("single pane shows %d adjustable handles, want 0", got)
	}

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

	// Idle: both lines transparent, with the state transition armed so
	// entering a state animates.
	assertDividerLine(t, app, 0, 0, 0, design.MotionFast)
	assertDividerLine(t, app, 1, 0, 0, design.MotionFast)

	pt := dividerPoint(t, app, handles[0])

	// Hovered: accent at ~0.55 alpha on that handle only.
	app.HoverAt("id:terminal-area", pt)
	hovered := dividerLine(t, dividerHandles(app)[0])
	accent := dividerRGB(hovered.Style.Background)
	if accent == 0 {
		t.Fatalf("hovered line = %#x, want the accent", hovered.Style.Background)
	}
	assertDividerLine(t, app, 0, 0.55, accent, design.MotionFast)
	assertDividerLine(t, app, 1, 0, 0, design.MotionFast)

	// Pressed: full accent.
	f := app.Touch("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 1, accent, design.MotionFast)
	assertDividerLine(t, app, 1, 0, 0, design.MotionFast)

	// Dragging well outside the 3pt band: still full accent, sibling
	// untouched.
	f.Move(core.Point{X: pt.X + 40, Y: pt.Y})
	assertDividerLine(t, app, 0, 1, accent, design.MotionFast)
	assertDividerLine(t, app, 1, 0, 0, design.MotionFast)
	f.Move(core.Point{X: pt.X + 120, Y: pt.Y})
	assertDividerLine(t, app, 0, 1, accent, design.MotionFast)
	assertDividerLine(t, app, 1, 0, 0, design.MotionFast)

	// Release with the pointer gone: back to idle. Hovering the moved
	// divider again lights it at hover alpha.
	f.Lift()
	app.HoverOut()
	assertDividerLine(t, app, 0, 0, 0, design.MotionFast)
	assertDividerLine(t, app, 1, 0, 0, design.MotionFast)
	pt = dividerPoint(t, app, dividerHandles(app)[0])
	app.HoverAt("id:terminal-area", pt)
	assertDividerLine(t, app, 0, 0.55, accent, design.MotionFast)
	app.HoverOut()
	assertDividerLine(t, app, 0, 0, 0, design.MotionFast)

	// A press released without dragging also settles: pressed while
	// down, idle once the pointer leaves.
	pt = dividerPoint(t, app, dividerHandles(app)[1])
	f = app.Touch("id:terminal-area", pt)
	assertDividerLine(t, app, 1, 1, accent, design.MotionFast)
	assertDividerLine(t, app, 0, 0, 0, design.MotionFast)
	f.Lift()
	app.HoverOut()
	assertDividerLine(t, app, 1, 0, 0, design.MotionFast)
}

// TestSplitDividerHandleReducedMotion checks reduced motion zeroes the
// divider line's transition while the state fills still apply (#56).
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
	assertDividerLine(t, app, 0, 0, 0, 0)

	pt := dividerPoint(t, app, handles[0])
	app.HoverAt("id:terminal-area", pt)
	line := dividerLine(t, dividerHandles(app)[0])
	accent := dividerRGB(line.Style.Background)
	if accent == 0 {
		t.Fatalf("hovered line under reduced motion = %#x, want the accent", line.Style.Background)
	}
	assertDividerLine(t, app, 0, 0.55, accent, 0)
	if tr := line.Style.Transition; tr != (core.Transition{}) {
		t.Fatalf("hovered line transition under reduced motion = %+v, want zero", tr)
	}
}
