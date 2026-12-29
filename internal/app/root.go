package app

import (
	"fmt"
	"os"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"

	"xtty/internal/config"
	"xtty/internal/i18n"
	xtlaunch "xtty/internal/launch"
	xtterm "xtty/internal/terminal"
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
	if a.configDir == "" {
		a.configDir = cx.ConfigDir()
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
	// main window, and the launch looks like it did nothing. A launch
	// carrying --working-directory/--new-tab/--new-window delivers
	// LaunchData instead and suppresses reopen, so handleLaunch owns it.
	a.appScope.Run(func() {
		a.appScope.OnReopen(func() { a.newWindow() })
		a.appScope.OnLaunchData(func(data []byte) {
			req, err := xtlaunch.Unmarshal(data)
			if err != nil {
				return
			}
			if a.initial != nil && req.Equal(*a.initial) {
				a.initial = nil
				return
			}
			a.handleLaunch(req)
		})
	})
	// The app ends when its last window closes — never when the main
	// window does. Declared explicitly so a future framework default
	// change cannot silently flip multi-window lifetime (and take
	// every secondary window with it).
	a.appScope.SetShutdownMode(core.ShutdownOnLastWindowClose)
	cx.Effect(func() { a.applyPresentation(cx) })
	var starts []xtterm.StartOptions
	if len(a.initialStarts) > 0 {
		starts = a.initialStarts
	} else if a.initial != nil {
		starts = []xtterm.StartOptions{{Dir: a.initial.Dir, Command: a.initial.Command, Hold: a.initial.Hold}}
	}
	a.ws = a.newWorkspaceWithTabs(cx, a.cfg.Get(), starts)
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
			a.saveFrame(cx, ws)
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
			a.saveFrame(cx, ws)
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

// hookKeys binds the window's shortcuts: Mod+Shift+T a tab, +W one closed,
// +B the tab bar, +F the search bar, +N a window, Mod+Tab the next tab (with
// Shift the previous), and Mod+Alt with an arrow the panes (Alt+arrows stay
// with the program: Pi binds Alt+Up/Down itself). Mod is NSGo's platform
// modifier: Ctrl on Linux and Windows, Command on Apple platforms.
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
		bind("mod+shift+t", func() { a.newTabAfterActive(ws) })
		bind("mod+shift+w", func() { a.requestCloseTab(cx, ws, ws.activeTab()) })
		bind("mod+shift+b", ws.toggleSidebar)
		bind("mod+shift+n", func() { a.newWindow() })
		bind("mod+shift+f", ws.toggleSearch)
		// Escape cancels an active tab drag. The binding is permanent,
		// so when nothing is dragging it must not swallow the key: it
		// forwards a bare Esc to the active terminal instead (and a
		// search bar, when open, closes as it would have anyway).
		cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, func() {
			// A drag can be cancelled from any window; cancel any live
			// tab drag session/press before Escape falls through.
			if a.cancelTabDrag() {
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
		bind("mod+tab", func() { ws.cycleTab(1) })
		bind("mod+shift+tab", func() { ws.cycleTab(-1) })
		bind("mod+pageup", func() { ws.cycleTab(-1) })
		bind("mod+pagedown", func() { ws.cycleTab(1) })
		for n := 1; n <= 8; n++ {
			bind(fmt.Sprintf("alt+%d", n), func() { ws.gotoTab(n) })
		}
		bind("alt+9", func() { ws.gotoLastTab() })
		bind("mod+alt+right", func() { a.focusDirection(ws, 1, 0) })
		bind("mod+alt+down", func() { a.focusDirection(ws, 0, 1) })
		bind("mod+alt+left", func() { a.focusDirection(ws, -1, 0) })
		bind("mod+alt+up", func() { a.focusDirection(ws, 0, -1) })
		bind("f11", func() { ws.toggleFullscreen(cx) })
	})
}

// windowSizeFor returns source's live frame size when it is known, falling
// back to the remembered size and then the defaults when no live frame is
// reported.
func (a *App) windowSizeFor(source *Workspace) (core.Points, core.Points) {
	if source != nil {
		if source.fullscreenActive.Get() || source.fullscreenTransitionActive() {
			if source.normalFrameOK {
				return source.normalFrameW, source.normalFrameH
			}
			return a.savedWindowSize()
		}
		if source.scope != nil {
			if f := desktop.Frame(source.scope); f.Width > 0 && f.Height > 0 {
				return f.Width, f.Height
			}
		}
	}
	return a.savedWindowSize()
}

// tabWindowOptions are the options every window after the main one
// opens with, detached tabs included, so their chrome matches and they start
// at the previous active window's live size.
func (a *App) tabWindowOptions(source *Workspace) core.WindowOptions {
	width, height := a.windowSizeFor(source)
	return core.WindowOptions{Title: "xTTY", Width: width, Height: height, Material: core.WindowMaterialMica, TitleBar: core.TitleBarHidden, TitleBarHeight: core.Points(TitleBarHeight)}
}

// openWindow opens a window under the app anchor scope, never under
// a window's scope: OpenWindow adopts the new window's scope into the
// caller's subtree, so a window opened from a window dies with that
// window. Every creation path (shortcut, reopen, detached tab) goes
// through here. In tests the anchor falls back to the main window's
// scope (see anchorScope), which reintroduces adoption — unobservable
// headlessly, where OpenWindow opens nothing; production always sets
// the real anchor (main.go).
func (a *App) openWindow(source *Workspace, content func(wx *core.Scope) core.Node) *core.Window {
	return a.anchorScope().OpenWindow(a.tabWindowOptions(source), content)
}

// newWindow opens another window, its own workspace of terminals.
func (a *App) newWindow() { a.newWindowWith(xtterm.StartOptions{}) }

// newWindowWith opens another window whose first terminal starts with opts.
func (a *App) newWindowWith(opts xtterm.StartOptions) {
	a.newWindowWithTabs([]xtterm.StartOptions{opts})
}

// newWindowWithTabs opens another window with one tab per options entry.
func (a *App) newWindowWithTabs(opts []xtterm.StartOptions) {
	cfg := a.cfg.Get()
	source := a.lastUsedWorkspace()
	a.openWindow(source, func(wx *core.Scope) core.Node {
		ws := a.newWorkspaceWithTabs(wx, cfg, opts)
		return a.windowView(wx, ws)
	})
}

// handleLaunch applies a second-launch request from the running instance:
// new-tab targets the last-used window, everything else opens a window.
func (a *App) handleLaunch(req xtlaunch.Request) {
	opts := xtterm.StartOptions{Dir: req.Dir, Command: req.Command, Hold: req.Hold}
	if req.Action == xtlaunch.ActionNewTab {
		w := a.lastUsedWorkspace()
		if w == nil {
			a.newWindowWith(opts)
			return
		}
		if t := a.addTabWith(w, opts); t != nil {
			w.focusPanel(t, t.activePanel.Get())
			w.focusWindow()
		}
		return
	}
	a.newWindowWith(opts)
}

// lastUsedWorkspace returns the window most recently active, falling back
// to the newest live workspace with a tab when that window is gone.
func (a *App) lastUsedWorkspace() *Workspace {
	if a.launchableWorkspace(a.lastUsed) {
		return a.lastUsed
	}
	var best *Workspace
	var seq uint64
	for _, ws := range a.workspaces {
		if !a.launchableWorkspace(ws) {
			continue
		}
		if best == nil || ws.activeSeq >= seq {
			best, seq = ws, ws.activeSeq
		}
	}
	return best
}

// launchableWorkspace reports whether ws is live and has a tab to target.
func (a *App) launchableWorkspace(ws *Workspace) bool {
	return a.registered(ws) && ws.activeTab() != nil
}

// Reload applies settings read from the file; a file that does not parse
// keeps the settings in force and reports the error.
func (a *App) Reload(c config.Config, err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "xtty:", err)
		return
	}
	a.SetConfig(c)
}

// ReloadAsync posts a watcher reload onto the app's UI scope, where config
// signals and panels must run.
func (a *App) ReloadAsync(c config.Config, err error) {
	scope := a.appScope
	if scope == nil {
		scope = a.scope
	}
	if scope == nil {
		a.Reload(c, err)
		return
	}
	scope.Post(func() { a.Reload(c, err) })
}
