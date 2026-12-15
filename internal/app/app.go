// Package app is xTTY: windows of terminals in tabs and splits, and the
// state that ties them together.
package app

import (
	"reflect"

	"github.com/nsgo-dev/nsgo/core"

	"xtty/internal/config"
	xtterm "xtty/internal/terminal"
)

// App is the running xTTY. Its Root is a Main: the platform builds it again as
// what it reads changes, so everything that must outlive a build is a field
// here, set once by init.
type App struct {
	// cfgValue is the settings until the scope makes cfg, the signal of them.
	cfgValue config.Config
	cfg      *core.Signal[config.Config]
	ws       *Workspace
	scope    *core.Scope
	// sessions owns the terminals and names new panels.
	sessions *xtterm.Manager
	// frame is the main window's saved size, read before the window opens
	// and written when it closes; nil in tests.
	frame *core.Persisted[frameState]
	// barWidthInit is the sidebar width new windows start from, restored
	// from the saved frame in init. Each workspace then holds its own
	// signal: widths are per-window, never shared across windows.
	barWidthInit core.Points
	// appScope is the retained nsgo.Run scope (main.go), which outlives
	// every window: terminal session callbacks post to it, and it owns
	// signals that must survive any single window. init falls back to
	// the first window's scope when it was never set (tests).
	appScope *core.Scope
	// tabDragKey/tabDragFromWS identify the in-flight tab drag (see
	// drag.go); dragGrabDX/DY is the press point inside the dragged
	// row, for the cross-window ghost's offset.
	tabDragKey    string
	tabDragFromWS *Workspace
	dragGrabDX    core.Points
	dragGrabDY    core.Points
	// openWindowFn opens a window for detach; nil uses the app anchor
	// scope's OpenWindow via openWindow. Tests substitute it (the
	// headless driver has no second window to open).
	openWindowFn func(fromWS *Workspace, content func(wx *core.Scope) core.Node) *core.Window
	// workspaces is every live window's workspace, in creation order.
	// Terminal callbacks resolve their owner through it at fire time,
	// so a tab surviving its origin window keeps working.
	workspaces []*Workspace
	// maximizedOnStart restores a maximized main window once it exists.
	maximizedOnStart bool
}

// SetAppScope retains the nsgo.Run scope as the app anchor (see
// appScope). main.go calls it before RestoreFrame.
func (a *App) SetAppScope(cx *core.Scope) { a.appScope = cx }

// anchorScope is the scope terminal sessions post to: appScope, or a.scope
// before SetAppScope/init ran (tests).
func (a *App) anchorScope() *core.Scope {
	if a.appScope != nil {
		return a.appScope
	}
	return a.scope
}

// wsOfPanel returns the live workspace owning panel key, or nil (the
// panel exited while its tab was between workspaces or discarded).
func (a *App) wsOfPanel(key string) *Workspace {
	for _, ws := range a.workspaces {
		if ws.tabOfPanel(key) != nil {
			return ws
		}
	}
	return nil
}

// New makes the app with the settings cfg holds.
func New(cfg config.Config) *App {
	return &App{cfgValue: cfg, sessions: xtterm.NewManager()}
}

// Config is the settings in force, a signal once the app runs so what reads
// it renders again as they change; nil before.
func (a *App) Config() *core.Signal[config.Config] { return a.cfg }

// SetConfig applies settings read from the file.
func (a *App) SetConfig(c config.Config) {
	a.cfgValue = c
	if a.cfg != nil {
		a.cfg.Set(c)
	}
	if a.sessions != nil {
		a.sessions.SetCursorStyle(xtterm.CursorStyleOf(c.Terminal.CursorStyle))
	}
}

// sameConfig reports whether two settings are the same, field by field, as
// config.Config holds a list and so is not comparable itself.
func sameConfig(a, b config.Config) bool { return reflect.DeepEqual(a, b) }
