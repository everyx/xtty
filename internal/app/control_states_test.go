package app

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
	"xtty/internal/design"
)

func desktopTestEnv(reduceMotion bool) nsgotest.Option {
	return nsgotest.Environment(core.Environment{
		OS: core.OSLinux, Idiom: core.IdiomDesktop, CanStartDrag: true, ReduceMotion: reduceMotion})
}

// TestTabRowStateTransitionAndFocusRing checks tab rows animate only their
// fill and border on hover/selection, and show a static focus ring in the
// accent-derived focus color when keyboard focused.
func TestTabRowStateTransitionAndFocusRing(t *testing.T) {
	app, a := start(t, quietConfig(), desktopTestEnv(false))
	app.Settle()

	tab := app.Find("id:tab-term-1")
	wantTransition := core.Transition{
		Duration: design.MotionFast, Easing: design.EaseEnter,
		Properties: core.TransitionBackground | core.TransitionBorder,
	}
	if got := tab.Style.Transition; got != wantTransition {
		t.Fatalf("tab row transition = %+v, want %+v", got, wantTransition)
	}

	app.Focus("id:tab-term-1")
	app.Settle()
	tab = app.Find("id:tab-term-1")
	if !tab.Focused {
		t.Fatal("tab row did not take keyboard focus")
	}
	wantOutline := core.Outline{Width: 2, Offset: -2, Color: a.ws.scope.Palette().Focus}
	if got := tab.Style.Outline; got != wantOutline {
		t.Fatalf("tab row focus outline = %+v, want %+v", got, wantOutline)
	}
	// The state transition animates only fill and border; transforms stay
	// immediate for dragging.
	if got := tab.Style.Transition.Properties; got != (core.TransitionBackground | core.TransitionBorder) {
		t.Fatalf("tab row transition properties = %v, want background/border only", got)
	}
}

// TestTabRowReducedMotionNoTransition checks reduced motion removes the tab
// row state transition.
func TestTabRowReducedMotionNoTransition(t *testing.T) {
	app, _ := start(t, quietConfig(), desktopTestEnv(true))
	app.Settle()
	if got := app.Find("id:tab-term-1").Style.Transition; got != (core.Transition{}) {
		t.Fatalf("reduced-motion tab row transition = %+v, want zero", got)
	}
}

// TestRetryButtonUsesNSGoButtonStyle checks the error panel Retry button uses
// NSGo's standard secondary button: default height, hover/pressed fills that
// step with the NSGo 120ms background/border transition, and its built-in
// static focus ring.
func TestRetryButtonUsesNSGoButtonStyle(t *testing.T) {
	cfg := config.Default()
	cfg.Terminal.Shell = []string{"/nonexistent/xtty-no-such-shell"}
	app, a := start(t, cfg, desktopTestEnv(false))
	app.Settle()

	btn := app.Find("id:restart-terminal-term-1")
	if got, want := btn.WindowFrame().Size.Height, core.Points(28); got != want {
		t.Fatalf("retry button height = %v, want NSGo default %v", got, want)
	}
	face := btn.Children[0]
	wantTransition := core.Transition{
		Duration: design.MotionFast, Easing: design.EaseEnter,
		Properties: core.TransitionBackground | core.TransitionBorder,
	}
	if got := face.Style.Transition; got != wantTransition {
		t.Fatalf("retry button transition = %+v, want %+v", got, wantTransition)
	}
	rest := face.Style.Background
	if rest == 0 {
		t.Fatal("retry button has no rest fill")
	}

	app.Hover("id:restart-terminal-term-1")
	app.Settle()
	hover := app.Find("id:restart-terminal-term-1").Children[0].Style.Background
	if hover == rest {
		t.Fatal("retry button hover fill did not change")
	}
	app.PressDown("id:restart-terminal-term-1")
	app.Settle()
	pressed := app.Find("id:restart-terminal-term-1").Children[0].Style.Background
	if pressed == hover {
		t.Fatal("retry button pressed fill did not change")
	}
	app.PressUp("id:restart-terminal-term-1")
	app.Settle()

	app.Focus("id:restart-terminal-term-1")
	app.Settle()
	btn = app.Find("id:restart-terminal-term-1")
	wantOutline := core.Outline{Width: 2, Offset: 2, Color: a.ws.scope.Palette().Focus}
	if got := btn.Style.Outline; got != wantOutline {
		t.Fatalf("retry button focus outline = %+v, want %+v", got, wantOutline)
	}
	if got := btn.Style.Transition; got != (core.Transition{}) {
		t.Fatalf("retry button pressable transition = %+v, focus ring must stay static", got)
	}
}

// TestIconButtonUsesNSGoTransitionsAndFocusRing verifies the NSGo nightly's
// IconButton already provides the shared state transition and focus ring, so
// xTTY needs no local wrapper.
func TestIconButtonUsesNSGoTransitionsAndFocusRing(t *testing.T) {
	app, a := start(t, quietConfig(), desktopTestEnv(false))
	app.Settle()
	newTab := app.Find("id:new-tab")
	wantTransition := core.Transition{
		Duration: design.MotionFast, Easing: design.EaseEnter,
		Properties: core.TransitionBackground | core.TransitionBorder,
	}
	if got := newTab.Style.Transition; got != wantTransition {
		t.Fatalf("new-tab button transition = %+v, want %+v", got, wantTransition)
	}
	app.Focus("id:new-tab")
	app.Settle()
	newTab = app.Find("id:new-tab")
	wantOutline := core.Outline{Width: 2, Offset: -2, Color: a.ws.scope.Palette().Focus}
	if got := newTab.Style.Outline; got != wantOutline {
		t.Fatalf("new-tab focus outline = %+v, want %+v", got, wantOutline)
	}
}
