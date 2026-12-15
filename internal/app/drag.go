package app

import (
	"github.com/nsgo-dev/nsgo/base/dock"
	"github.com/nsgo-dev/nsgo/core"
)

// An in-flight tab drag is identified by the source window's own drag
// fields; these app-level bits are the only cross-window state: which
// tab is travelling (its key, as the protocol sees it) and where in
// the row the press grabbed it, so target windows can draw the ghost
// at the same offset. Set on press, cleared when the drag ends
// (OnDragValueEnd, or the source window's disposal).
// (tabDragKey/tabDragFromWS/dragGrabDX/dragGrabDY live on App.)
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
		open = func(_ *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
			return a.openWindow(content)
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
