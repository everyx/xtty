package app

import (
	"github.com/nsgo-dev/nsgo/base/dock"
	"github.com/nsgo-dev/nsgo/core"
)

// tabDragPayload rides a desktop drag session as DragOptions.Value, so
// every in-process drop target gets the tab, its source window and the
// press offset inside the row without consulting app-wide drag state.
type tabDragPayload struct {
	tab  *Tab
	from *Workspace
	grab core.Point // press offset inside the row (row-local)
}

// cancelTabDrag cancels whichever tab drag is live in any window: a
// running desktop session is cancelled natively and all bookkeeping and
// hover ghosts are cleared immediately. It reports whether anything was
// dragging.
func (a *App) cancelTabDrag() bool {
	canceled := false
	for _, ws := range a.workspaces {
		if ws.hasTabDrag() {
			ws.abortTabDrag()
			canceled = true
		}
	}
	return canceled
}

// hasTabDrag reports whether this window has a press snapshot, live drag
// session or session handle to clean up.
func (w *Workspace) hasTabDrag() bool {
	return w.dragTab != nil || w.dragActive || w.dragSess != nil
}

// abortTabDrag ends this window's native drag session (if any) and clears
// its press snapshot and every window's hover claim/ghost.
func (w *Workspace) abortTabDrag() {
	if w.dragSess != nil {
		w.dragSess.Cancel()
	}
	w.clearTabDrag()
}

// clearDragTargets clears every live window's cross-window hover claim and
// mirror ghost after a drag ends or a stale event arrives.
func (a *App) clearDragTargets() {
	for _, ws := range a.workspaces {
		if ws.scope.Disposed() {
			continue
		}
		ws.clearDragHover()
	}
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

// tabLive reports whether ws is live and still owns tab.
func (a *App) tabLive(ws *Workspace, tab *Tab) bool {
	return tab != nil && a.registered(ws) && ws.tab(tab.key) == tab
}

// moveTabTo transfers tab from fromWS's bar to toWS's at idx, in one
// batch. The tab keeps its object and signals; only its dock AreaRef is
// replaced beforehand (the old ref still points at the source dockArea
// until the target Area mounts and rebinds it, and dock calls in that
// gap must not act on the corpse). Terminal sessions need no rebinding:
// their callbacks resolve the owner through the registry at fire time.
// Moving a window's only tab out empties and closes the source window
// (Firefox semantics; see the close after the batch).
func (a *App) moveTabTo(tab *Tab, fromWS, toWS *Workspace, idx int) bool {
	if tab == nil || fromWS == nil || toWS == nil || fromWS == toWS {
		return false
	}
	if !a.registered(toWS) {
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
		// The source keeps the same replacement rule as a close: its most
		// recently active survivor, else the tab at the moved tab's old
		// index. The moved tab leaves the source history and enters the
		// destination's at the front, ahead of its previous active tab.
		wasActive := fromWS.active.Get() == tab.key
		fromWS.forgetTabMRU(tab.key)
		nextSrc := make([]*Tab, 0, len(src)-1)
		nextSrc = append(nextSrc, src[:fi]...)
		nextSrc = append(nextSrc, src[fi+1:]...)
		fromWS.tabs.Set(nextSrc)
		if len(nextSrc) == 0 {
			fromWS.activateTab("")
		} else if wasActive {
			fromWS.activateTab(fromWS.tabAfterRemove(nextSrc, fi))
		}
		nextDst := make([]*Tab, 0, len(dst)+1)
		nextDst = append(nextDst, dst[:idx]...)
		nextDst = append(nextDst, tab)
		nextDst = append(nextDst, dst[idx:]...)
		toWS.tabs.Set(nextDst)
		toWS.activateTab(tab.key)
	})
	toWS.focusPanel(tab, tab.activePanel.Get())
	if len(fromWS.tabs.Get()) == 0 {
		// The source window's last tab just left: the window goes
		// with it (Firefox closes the emptied window), on its own
		// scope — the caller's tree may be another window's.
		fromWS.scope.CloseWindow()
	}
	return true
}

// detachTabToNewWindow moves tab out of fromWS into a brand-new window.
// The new workspace first spawns its own initial tab (with a live
// shell); the dragged tab is inserted before that initial tab is
// removed, so the new window never passes through the empty state that
// would close it, and a failed OpenWindow aborts before the source is
// touched.
func (a *App) detachTabToNewWindow(tab *Tab, fromWS *Workspace) bool {
	if tab == nil || fromWS == nil {
		return false
	}
	cfg := a.cfg.Get()
	var newWS *Workspace
	open := a.openWindowFn
	if open == nil {
		// A detached window takes the source window's live size: it is the
		// window the tab is being dragged out of.
		open = func(fromWS *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
			return a.openWindow(fromWS, content)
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
	newWS.closeTabNow(initial)
	return true
}
