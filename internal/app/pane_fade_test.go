package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/design"
)

// TestSplitPaneFadeTransitionAndStableGrid checks a new split pane starts
// transparent and fades in with the opacity-only MotionFast transition, while
// its terminal grid reaches the final split geometry and stays there across
// frames.
func TestSplitPaneFadeTransitionAndStableGrid(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	first, ok := a.Terminal("term-1")
	if !ok || first.Term() == nil {
		t.Fatal("first terminal is not running")
	}
	var fullCols, fullRows int
	app.WaitUntil(5*time.Second, func() bool {
		fullCols, fullRows = first.Term().Size()
		return fullCols > 0 && fullRows > 0
	})

	initialFade := float32(-1)
	a.ws.scope.Post(func() {
		a.split(a.ws.scope, a.ws, true)
		// This post runs after the split's first commit, before the queued
		// fade.Set(1) commit, so the new pane is still at opacity 0.
		a.ws.scope.Post(func() {
			if fade := a.ws.activeTab().fades["term-2"]; fade != nil {
				initialFade = fade.Get()
			}
		})
	})
	app.Settle()

	if initialFade != 0 {
		t.Fatalf("new pane fade signal before its post = %v, want 0", initialFade)
	}
	pane := app.Find("id:pane-term-2")
	if pane == nil {
		t.Fatal("split pane is not shown")
	}
	tr := pane.Style.Transition
	if tr.Duration != design.MotionFast || tr.Easing != design.EaseEnter || tr.Properties != core.TransitionOpacity {
		t.Fatalf("split pane transition = %+v, want %v %v opacity only", tr, design.MotionFast, design.EaseEnter)
	}
	if got := pane.Style.Opacity; got != 1 {
		t.Fatalf("split pane opacity after fade = %v, want 1", got)
	}

	ts, ok := a.Terminal("term-2")
	if !ok || ts.Term() == nil {
		t.Fatal("split terminal is not running")
	}
	var cols, rows int
	app.WaitUntil(5*time.Second, func() bool {
		cols, rows = ts.Term().Size()
		return cols > 0 && rows > 0
	})
	if cols == 0 || rows == 0 {
		t.Fatalf("split terminal grid = %dx%d, want > 0", cols, rows)
	}
	if cols >= fullCols {
		t.Fatalf("split terminal cols = %d, want fewer than the full-width %d", cols, fullCols)
	}
	if rows > fullRows || rows < fullRows-2 {
		t.Fatalf("split terminal rows = %d, want about the full-height %d", rows, fullRows)
	}
	firstCols, firstRows := first.Term().Size()
	if absInt(cols-firstCols) > 2 || rows != firstRows {
		t.Fatalf("split panes grids = %dx%d and %dx%d, want equal halves", cols, rows, firstCols, firstRows)
	}
	for frame := 0; frame < 8; frame++ {
		app.Advance(16 * time.Millisecond)
		gotCols, gotRows := ts.Term().Size()
		if gotCols != cols || gotRows != rows {
			t.Fatalf("split grid changed at frame %d: %dx%d -> %dx%d", frame, cols, rows, gotCols, gotRows)
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestSplitPaneFadeReducedMotion checks reduced motion makes the new split
// pane appear immediately with no transition.
func TestSplitPaneFadeReducedMotion(t *testing.T) {
	app, a := start(t, quietConfig(), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, CanStartDrag: true, ReduceMotion: true}))
	app.Settle()
	initialFade := float32(-1)
	a.ws.scope.Post(func() {
		a.split(a.ws.scope, a.ws, true)
		// This post runs after the split's first commit, before any fade post
		// could run, so the pane must already be at its final opacity.
		a.ws.scope.Post(func() {
			if fade := a.ws.activeTab().fades["term-2"]; fade != nil {
				initialFade = fade.Get()
			}
		})
	})
	app.Settle()

	if initialFade != 1 {
		t.Fatalf("reduced-motion fade before any fade post = %v, want 1 immediately", initialFade)
	}
	pane := app.Find("id:pane-term-2")
	if pane == nil {
		t.Fatal("split pane is not shown")
	}
	if got := pane.Style.Transition; got != (core.Transition{}) {
		t.Fatalf("reduced-motion split transition = %+v, want zero", got)
	}
	if got := pane.Style.Opacity; got != 1 {
		t.Fatalf("reduced-motion split opacity = %v, want 1 immediately", got)
	}
	tab := a.ws.activeTab()
	fade := tab.fades["term-2"]
	if fade == nil {
		t.Fatal("reduced-motion split fade entry missing")
	}
	if got := fade.Get(); got != 1 {
		t.Fatalf("reduced-motion fade signal = %v, want 1", got)
	}
}

// TestSplitPaneFadeStateClearedOnClose checks closing a rendered split pane
// forgets its fade signal, and a later split still fades in normally.
func TestSplitPaneFadeStateClearedOnClose(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	for round, key := range []string{"term-2", "term-3"} {
		a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
		app.Settle()
		tab := a.ws.activeTab()
		if _, ok := tab.fades[key]; !ok {
			t.Fatalf("round %d: fade entry for %s missing after split", round, key)
		}
		a.ws.scope.Post(func() { a.exited(key, 0) })
		app.Settle()
		if _, ok := tab.fades[key]; ok {
			t.Fatalf("round %d: fade entry for closed %s remained", round, key)
		}
		if _, ok := tab.fades["term-1"]; !ok {
			t.Fatalf("round %d: surviving pane fade entry was removed", round)
		}
	}
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	pane := app.Find("id:pane-term-4")
	if pane == nil {
		t.Fatal("pane after repeated split/close/resplit is not shown")
	}
	if got := pane.Style.Opacity; got != 1 {
		t.Fatalf("re-split pane opacity = %v, want 1", got)
	}
	if got := pane.Style.Transition.Duration; got != design.MotionFast {
		t.Fatalf("re-split pane transition = %v, want %v", got, design.MotionFast)
	}
}

// TestRapidCloseAndResplitLeavesNoStaleFade checks a rendered pane's fade
// entry is gone when the pane is closed and another split in the same turn
// renders, so the new pane starts with fresh state.
func TestRapidCloseAndResplitLeavesNoStaleFade(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	tab := a.ws.activeTab()
	if _, ok := tab.fades["term-2"]; !ok {
		t.Fatal("rendered split pane fade entry missing before close")
	}

	a.ws.scope.Post(func() {
		a.exited("term-2", 0)
		a.split(a.ws.scope, a.ws, true)
	})
	app.Settle()
	if _, ok := tab.fades["term-2"]; ok {
		t.Fatal("fade entry for closed term-2 remained")
	}
	if _, ok := tab.fades["term-3"]; !ok {
		t.Fatal("re-split pane fade entry missing")
	}
	if _, ok := tab.panels["term-3"]; !ok {
		t.Fatal("re-split pane was not kept")
	}
	pane := app.Find("id:pane-term-3")
	if pane == nil {
		t.Fatal("pane after rapid close/resplit is not shown")
	}
	if got := pane.Style.Opacity; got != 1 {
		t.Fatalf("re-split pane opacity = %v, want 1", got)
	}
	if got := pane.Style.Transition.Duration; got != design.MotionFast {
		t.Fatalf("re-split pane transition = %v, want %v", got, design.MotionFast)
	}
}

// TestPanelGoneClearsFadeState checks the dock-dropped panel path removes
// only that panel's fade entry while the surviving pane keeps its own.
func TestPanelGoneClearsFadeState(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	tab := a.ws.activeTab()
	if _, ok := tab.fades["term-1"]; !ok {
		t.Fatal("surviving fade entry missing before panelGone")
	}
	if _, ok := tab.fades["term-2"]; !ok {
		t.Fatal("dropped pane fade entry missing before panelGone")
	}
	a.ws.scope.Post(func() { a.ws.panelGone(tab, "term-2") })
	app.Settle()
	if _, ok := tab.fades["term-2"]; ok {
		t.Fatal("fade entry for dock-dropped term-2 remained")
	}
	if _, ok := tab.fades["term-1"]; !ok {
		t.Fatal("surviving pane fade entry was removed by panelGone")
	}
	if len(tab.fades) != 1 {
		t.Fatalf("fades after panelGone = %v, want only term-1", tab.fades)
	}
}

// TestCloseTabClearsFadeState checks closing a multi-pane tab drops all of its
// fade entries.
func TestCloseTabClearsFadeState(t *testing.T) {
	app, a := start(t, quietConfig())
	app.Settle()
	a.ws.scope.Post(func() { a.split(a.ws.scope, a.ws, true) })
	app.Settle()
	a.ws.scope.Post(func() { a.addTab(a.ws, "") })
	app.Settle()
	splitTab := a.ws.tab("term-1")
	if len(splitTab.fades) != 2 {
		t.Fatalf("split tab fades = %d, want 2", len(splitTab.fades))
	}
	a.ws.scope.Post(func() { a.ws.closeTabNow(splitTab) })
	app.Settle()
	if len(splitTab.fades) != 0 {
		t.Fatalf("fades after closeTabNow = %v, want empty", splitTab.fades)
	}
}
