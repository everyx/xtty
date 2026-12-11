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
	// barWidth is the sidebar's chosen width, restored from the saved
	// frame and written back whenever a drag or a reset settles it.
	barWidth *core.Signal[core.Points]
	// maximizedOnStart restores a maximized main window once it exists.
	maximizedOnStart bool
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
