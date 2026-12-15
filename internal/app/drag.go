package app

import (
	"github.com/nsgo-dev/nsgo/base/dock"
	"github.com/nsgo-dev/nsgo/core"
)

// tabDragSession is the app-level half of a tab drag, alive from the
// moment a same-window drag activates until any completion path clears
// it. Each window tracks its own hover claim in its dragInSlot signal
// instead of sharing this, so no cross-window signal reads are needed.
type tabDragSession struct {
	tab    *Tab
	fromWS *Workspace
}

// beginDragSession opens the cross-window session for a drag that just
// activated in fromWS, clearing stale claims in other windows.
func (a *App) beginDragSession(fromWS *Workspace, tab *Tab) {
	a.dragSess = &tabDragSession{tab: tab, fromWS: fromWS}
	for _, ws := range a.workspaces {
		if ws != fromWS {
			ws.dragInSlot.Set(-1)
		}
	}
}

// clearDragSession ends the session if it is still the one tab started
// (a completion may already have replaced it), dropping every window's
// hover claim with it. Another session's claims are never swept.
func (a *App) clearDragSession(tab *Tab) {
	if a.dragSess == nil || a.dragSess.tab != tab {
		return
	}
	a.dragSess = nil
	for _, ws := range a.workspaces {
		if ws.dragInSlot.Get() != -1 {
			ws.dragInSlot.Set(-1)
		}
	}
}

// claimedTarget returns the workspace (other than the source) currently
// claiming the drop, with its insertion slot, or nil. A claim is only
// honoured while that workspace is still registered and undisposed and
// the session's tab is still in the source bar (a tab closed mid-drag
// reads as no claim, never a transfer of a corpse).
func (a *App) claimedTarget() (*Workspace, int) {
	if a.dragSess == nil {
		return nil, -1
	}
	found := false
	for _, x := range a.dragSess.fromWS.tabs.Get() {
		if x == a.dragSess.tab {
			found = true
		}
	}
	if !found {
		return nil, -1
	}
	for _, ws := range a.workspaces {
		if ws == a.dragSess.fromWS || ws.scope.Disposed() {
			continue
		}
		if slot := ws.dragInSlot.Get(); slot >= 0 {
			return ws, slot
		}
	}
	return nil, -1
}

// registered reports whether ws is still a live workspace.
func (a *App) registered(ws *Workspace) bool {
	if ws == nil || ws.scope.Disposed() {
		return false
	}
	for _, x := range a.workspaces {
		if x == ws {
			return true
		}
	}
	return false
}

// moveTabTo transfers tab from fromWS's bar to toWS's at idx, in one
// batch. The tab keeps its object and signals; only its dock AreaRef is
// replaced beforehand (the old ref still points at the source dockArea
// until the target Area mounts and rebinds it, and dock calls in that
// gap must not act on the corpse). Terminal sessions need no rebinding:
// their callbacks resolve the owner through the registry at fire time.
// Moving a window's only tab out is refused.
func (a *App) moveTabTo(tab *Tab, fromWS, toWS *Workspace, idx int) bool {
	if tab == nil || fromWS == nil || toWS == nil || fromWS == toWS {
		return false
	}
	if !a.registered(toWS) || len(fromWS.tabs.Get()) < 2 {
		return false
	}
	src := fromWS.tabs.Get()
	fi := -1
	for i, x := range src {
		if x == tab {
			fi = i
		}
	}
	if fi < 0 {
		return false
	}
	dst := toWS.tabs.Get()
	if idx < 0 {
		idx = 0
	}
	if idx > len(dst) {
		idx = len(dst)
	}
	tab.area = &dock.AreaRef{}
	scope := a.anchorScope()
	if scope == nil {
		scope = fromWS.scope
	}
	scope.Batch(func() {
		nextSrc := make([]*Tab, 0, len(src)-1)
		nextSrc = append(nextSrc, src[:fi]...)
		nextSrc = append(nextSrc, src[fi+1:]...)
		fromWS.tabs.Set(nextSrc)
		if fromWS.active.Get() == tab.key && len(nextSrc) > 0 {
			ni := fi
			if ni > len(nextSrc)-1 {
				ni = len(nextSrc) - 1
			}
			fromWS.active.Set(nextSrc[ni].key)
		}
		nextDst := make([]*Tab, 0, len(dst)+1)
		nextDst = append(nextDst, dst[:idx]...)
		nextDst = append(nextDst, tab)
		nextDst = append(nextDst, dst[idx:]...)
		toWS.tabs.Set(nextDst)
		toWS.active.Set(tab.key)
	})
	toWS.focusPanel(tab, tab.activePanel.Get())
	return true
}

// detachTabToNewWindow moves tab out of fromWS into a brand-new window.
// The new workspace first spawns its own initial tab (with a live
// shell); the dragged tab is inserted before that initial tab is
// removed, so the new window never passes through the empty state that
// would close it, and a failed OpenWindow aborts before the source is
// touched.
func (a *App) detachTabToNewWindow(tab *Tab, fromWS *Workspace) bool {
	if tab == nil || fromWS == nil || len(fromWS.tabs.Get()) < 2 {
		return false
	}
	cfg := a.cfg.Get()
	var newWS *Workspace
	open := a.openWindowFn
	if open == nil {
		open = func(_ *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
			// Open from the app anchor, never from a window's scope:
			// a window opened under a window scope is adopted into that
			// window's subtree and dies with it (see openWindow).
			return a.anchorScope().OpenWindow(tabWindowOptions(), content)
		}
	}
	win := open(fromWS, func(wx *core.Scope) core.Node {
		newWS = a.NewWorkspace(wx, cfg)
		return a.windowView(wx, newWS)
	})
	if win == nil || newWS == nil {
		return false
	}
	initial := newWS.tabs.Get()[0]
	if !a.moveTabTo(tab, fromWS, newWS, 0) {
		win.Close()
		return false
	}
	newWS.closeTabNow(newWS.scope, initial)
	return true
}

// dropOntoWindow completes a cross-window drop into toWS at slot: the
// tab moves, then the source drag state is torn down as a cancel (the
// source's own endTabDrag would reorder instead, which must not run).
func (a *App) dropOntoWindow(sess *tabDragSession, toWS *Workspace, slot int) {
	if sess == nil || sess.tab == nil {
		return
	}
	// Only the live session's drop lands; anything else is stale.
	if a.dragSess != sess {
		return
	}
	fromWS := sess.fromWS
	a.moveTabTo(sess.tab, fromWS, toWS, slot)
	fromWS.endTabDrag(false, true)
}
