package app

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"

	"xtty/internal/config"
	"xtty/internal/i18n"
)

// Root renders the main window. It is a Main: the platform builds it again as
// what it reads changes, and the fields it keeps the workspace and signals in
// stay across those builds.
func (a *App) Root(cx *core.Scope) core.Node {
	if a.ws == nil {
		a.init(cx)
	}
	return a.windowView(cx, a.ws)
}

// init makes the main window's workspace and the signals the app reads, once.
func (a *App) init(cx *core.Scope) {
	a.scope = cx
	if a.appScope == nil {
		a.appScope = cx
	}
	a.cfg = core.NewSignalFunc(cx, a.cfgValue, sameConfig)
	a.barWidthInit = core.Points(tabBarWidth)
	if a.frame != nil {
		if v := a.frame.GetUntracked().BarWidth; v > 0 {
			a.barWidthInit = clampBarWidth(core.Points(v))
		}
	}
	// A second launch (desktop icon, `xtty` again) hands off to this
	// running instance as a reopen: open a fresh window, the way
	// terminals do. Without a handler the platform only raises the
	// main window, and the launch looks like it did nothing.
	a.appScope.Run(func() { a.appScope.OnReopen(func() { a.newWindow() }) })
	// The app ends when its last window closes — never when the main
	// window does. Declared explicitly so a future framework default
	// change cannot silently flip multi-window lifetime (and take
	// every secondary window with it).
	a.appScope.SetShutdownMode(core.ShutdownOnLastWindowClose)
	cx.Effect(func() { a.applyPresentation(cx) })
	a.ws = a.NewWorkspace(cx, a.cfg.Get())
}

// windowView is one window: its workspace and the shortcuts of its chrome.
func (a *App) windowView(cx *core.Scope, ws *Workspace) core.Node {
	// Reading the language here rebuilds the whole window when the locale
	// changes, so every message follows it.
	_ = i18n.Language(cx)
	a.hookClose(cx, ws)
	a.hookKeys(cx, ws)
	if a.maximizedOnStart {
		a.maximizedOnStart = false
		cx.Post(func() { desktop.SetMaximized(cx, true) })
	}
	colors := ui.ColorsOf(cx)
	// Dynamic re-reads these signals, so the window follows the config
	// reloading.
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		return ws.Node(cx, a.cfg.Get())
	})
	return core.View{
		StyleFunc: func() core.Style {
			bg := colors.Background()
			if desktop.ShowsMaterial(cx) {
				bg = core.Transparent
			}
			return core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: bg, Color: colors.Text()}
		},
		Children: []core.Node{content},
	}
}

// hookClose asks before a window close ends running programs: the system's
// close (a quit request for the main window, OnClosing for the others).
func (a *App) hookClose(cx *core.Scope, ws *Workspace) {
	win := cx.CurrentWindow()
	if win == nil {
		return
	}
	cx.Effect(func() {
		win.OnClosing(cx, func(c *core.WindowClosing) {
			a.saveFrame(cx)
			if !a.mayClose(ws) {
				return
			}
			c.Cancel()
			a.confirmClose(cx, func(ok bool) {
				if ok {
					win.Close()
				}
			})
		})
		// Registered on every window, not just the main one: handlers
		// run newest-first and a request passes to the next handler
		// until one defers, so a quit after the main window has closed
		// still finds a live window to confirm in (and to check its own
		// shells against). A single main-window registration would die
		// with that window and leave app-level quit unconfirmed.
		cx.OnQuitRequest(func(q *core.QuitRequest) {
			a.saveFrame(cx)
			if q.Forced() || !a.mayClose(ws) {
				return
			}
			finish := q.Defer()
			a.confirmClose(cx, finish)
		})
	})
}

// mayClose reports whether closing must ask first: confirm_close is on and a
// program still runs.
func (a *App) mayClose(ws *Workspace) bool {
	return a.cfgValue.Terminal.ConfirmClose && ws.running()
}

// hookKeys binds the window's shortcuts: Control+Shift+T a tab, +W one
// closed, +E and +D splits, +F the search bar, +N a window, Control+Tab the
// next tab (with Shift the previous), and Ctrl+Alt with an arrow the panes
// (Alt+arrows stay with the program: Pi binds Alt+Up/Down itself).
//
// They are key bindings, not a root OnKeyDown handler: a terminal with the
// focus hears keys itself, and only a binding with KeyAlways reaches past it.
// The terminal's PassKeys lists the same strokes, so its own bindings leave
// them to these.
func (a *App) hookKeys(cx *core.Scope, ws *Workspace) {

	cx.Effect(func() {
		bind := func(key string, fn func()) {
			cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, fn)
		}
		bind("ctrl+shift+t", func() { a.newTab(ws) })
		bind("ctrl+shift+w", func() { a.requestCloseTab(cx, ws, ws.activeTab()) })
		bind("ctrl+shift+e", func() { a.split(cx, ws, true) })
		bind("ctrl+shift+d", func() { a.split(cx, ws, false) })
		bind("ctrl+shift+n", func() { a.newWindow() })
		bind("ctrl+shift+f", ws.toggleSearch)
		// Escape cancels an active tab drag. The binding is permanent,
		// so when nothing is dragging it must not swallow the key: it
		// forwards a bare Esc to the active terminal instead (and a
		// search bar, when open, closes as it would have anyway).
		cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, func() {
			// A cross-window drag can be cancelled from any window: its
			// identity lives on the app, not on the source window. The
			// platform drag itself is cancelled by GTK; this only tears
			// down the bookkeeping (idempotent with OnDragValueEnd).
			if from := a.tabDragFromWS; from != nil {
				from.finishTabDrag()
				return
			}
			if ws.searchOpen.Get() {
				ws.closeSearch()
				return
			}
			if t := ws.activeTab(); t != nil {
				if ts, ok := a.Terminal(t.activePanel.Get()); ok && ts.Term() != nil {
					ts.Term().SendKey("escape")
				}
			}
		})
		bind("ctrl+tab", func() { ws.cycleTab(1) })
		bind("ctrl+shift+tab", func() { ws.cycleTab(-1) })
		bind("ctrl+pageup", func() { ws.cycleTab(-1) })
		bind("ctrl+pagedown", func() { ws.cycleTab(1) })
		for n := 1; n <= 8; n++ {
			bind(fmt.Sprintf("alt+%d", n), func() { ws.gotoTab(n) })
		}
		bind("alt+9", func() { ws.gotoLastTab() })
		bind("ctrl+alt+right", func() { a.focusDirection(ws, 1, 0) })
		bind("ctrl+alt+down", func() { a.focusDirection(ws, 0, 1) })
		bind("ctrl+alt+left", func() { a.focusDirection(ws, -1, 0) })
		bind("ctrl+alt+up", func() { a.focusDirection(ws, 0, -1) })
	})
}

// tabWindowOptions are the options every window after the main one
// opens with, detached tabs included, so their chrome matches.
func tabWindowOptions() core.WindowOptions {
	return core.WindowOptions{Title: "xTTY", Width: 1100, Height: 720, Material: core.WindowMaterialMica, TitleBar: core.TitleBarHidden, TitleBarHeight: core.Points(TitleBarHeight)}
}

// openWindow opens a window under the app anchor scope, never under
// a window's scope: OpenWindow adopts the new window's scope into the
// caller's subtree, so a window opened from a window dies with that
// window. Every creation path (shortcut, reopen, detached tab) goes
// through here. In tests the anchor falls back to the main window's
// scope (see anchorScope), which reintroduces adoption — unobservable
// headlessly, where OpenWindow opens nothing; production always sets
// the real anchor (main.go).
func (a *App) openWindow(content func(wx *core.Scope) core.Node) *core.Window {
	return a.anchorScope().OpenWindow(tabWindowOptions(), content)
}

// newWindow opens another window, its own workspace of terminals.
func (a *App) newWindow() {
	cfg := a.cfg.Get()
	a.openWindow(func(wx *core.Scope) core.Node {
		ws := a.NewWorkspace(wx, cfg)
		return a.windowView(wx, ws)
	})
}

// Reload applies settings read from the file; a file that does not parse
// keeps the settings in force.
func (a *App) Reload(c config.Config, err error) {
	if err != nil {
		return
	}
	a.SetConfig(c)
}
