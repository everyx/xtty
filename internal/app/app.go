// Package app is xTTY: windows of terminals in tabs and splits, and the
// state that ties them together.
package app

import (
	"fmt"
	"os"
	"reflect"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/core"

	"xtty/internal/config"
	xtlaunch "xtty/internal/launch"
	xtterm "xtty/internal/terminal"
)

// App is the running xTTY. Its Root is a Main: the platform builds it again as
// what it reads changes, so everything that must outlive a build is a field
// here, set once by init.
type App struct {
	// cfgValue is the settings until the scope makes cfg, the signal of them.
	cfgValue config.Config
	cfg      *core.Signal[config.Config]
	// configDir is the app config directory themes resolve against: the
	// running app's Scope.ConfigDir, injected by NewWithConfigDir from main.
	// New falls back to the scope-free core.AppDirs(config.AppID).Config so
	// existing test call sites keep working without a scope.
	configDir string
	// palettes is the resolved terminal palette pair for cfgValue. Stored
	// atomically because config.WatchIn calls Reload off the UI goroutine.
	palettes atomic.Pointer[terminalPalettes]
	ws       *Workspace
	scope    *core.Scope
	// sessions owns the terminals and names new panels.
	sessions *xtterm.Manager
	// frame is the saved window size, read before the main window opens,
	// written as a window closes and the fallback when a new window's source
	// has no live frame yet; nil in tests.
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
	// openWindowFn opens a window for detach; nil uses the app anchor
	// scope's OpenWindow via openWindow. Tests substitute it (the
	// headless driver has no second window to open).
	openWindowFn func(fromWS *Workspace, content func(wx *core.Scope) core.Node) *core.Window
	// workspaces is every live window's workspace, in creation order.
	// Terminal callbacks resolve their owner through it at fire time,
	// so a tab surviving its origin window keeps working.
	workspaces []*Workspace
	// lastUsed is the workspace of the window most recently active; a
	// launch asking for a new tab targets it. Cleared when it disposes.
	lastUsed *Workspace
	// activitySeq stamps each window activation so the fallback after a
	// disposed last-used window still picks the most recently active one.
	activitySeq uint64
	// initial is the first launch's request: its Dir seeds the main window,
	// and its matching LaunchData payload is consumed rather than handled
	// again.
	initial *xtlaunch.Request
	// initialStarts are the main window's tabs for a D-Bus-activated cold
	// Terminal Intent launch, before the first root build.
	initialStarts []xtterm.StartOptions
	// maximizedOnStart restores a maximized main window once it exists.
	maximizedOnStart bool
}

// SetAppScope retains the nsgo.Run scope as the app anchor (see
// appScope). main.go calls it before RestoreFrame.
func (a *App) SetAppScope(cx *core.Scope) { a.appScope = cx }

// SetInitialLaunch applies the parsed first-launch request: its directory
// seeds the main window, and the matching LaunchData event the backend
// queues is consumed rather than handled again.
func (a *App) SetInitialLaunch(req xtlaunch.Request) {
	a.initial = &req
}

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

// New makes the app with the settings cfg holds, resolving terminal themes
// against the scope-free app config directory (config.AppConfigDir). The
// running app should use NewWithConfigDir with its scope's ConfigDir.
func New(cfg config.Config) *App {
	return NewWithConfigDir(cfg, config.AppConfigDir())
}

// NewWithConfigDir makes the app with the settings cfg holds, resolving
// terminal themes against dir (main passes the app scope's ConfigDir()).
// Theme listing in the pre-nsgo.Run CLI uses core.AppDirs(config.AppID).Config,
// which is the same directory on a normal run.
func NewWithConfigDir(cfg config.Config, dir string) *App {
	a := &App{cfgValue: cfg, configDir: dir, sessions: xtterm.NewManager()}
	p, err := resolveTerminalPalettesIn(cfg.Terminal.Theme, dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "xtty:", err)
		p = defaultTerminalPalettes()
	}
	a.palettes.Store(&p)
	return a
}

// paletteSet returns the resolved palettes for reading from panel renders.
func (a *App) paletteSet() terminalPalettes {
	if p := a.palettes.Load(); p != nil {
		return *p
	}
	return defaultTerminalPalettes()
}

// Config is the settings in force, a signal once the app runs so what reads
// it renders again as they change; nil before.
func (a *App) Config() *core.Signal[config.Config] { return a.cfg }

// SetConfig applies settings read from the file. A terminal theme that no
// longer resolves keeps the settings in force and reports the error.
func (a *App) SetConfig(c config.Config) {
	p, err := resolveTerminalPalettesIn(c.Terminal.Theme, a.configDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "xtty:", err)
		return
	}
	a.palettes.Store(&p)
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
