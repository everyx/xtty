package app

import (
	"xtty/internal/intent"
	xtterm "xtty/internal/terminal"
)

// SetInitialIntent seeds a D-Bus-activated cold launch's main window with
// the request's command tabs instead of the default shell tab.
func (a *App) SetInitialIntent(req intent.Request) {
	a.initialStarts = intentStartOptions(req)
}

func intentStartOptions(req intent.Request) []xtterm.StartOptions {
	opts := make([]xtterm.StartOptions, 0, len(req.Commands))
	for _, cmd := range req.Commands {
		opts = append(opts, xtterm.StartOptions{
			Dir:     cmd.Dir,
			Command: cmd.Argv,
			Env:     cmd.Env,
			Hold:    req.KeepOpen,
		})
	}
	return opts
}

// LaunchIntent opens a new window with one tab per Terminal Intent command,
// with KeepOpen applied to every tab.
func (a *App) LaunchIntent(req intent.Request) {
	if a.ws == nil {
		return
	}
	a.newWindowWithTabs(intentStartOptions(req))
}

// ActivateFromIntent brings the last-used window to the front, matching
// org.freedesktop.Application.Activate and Terminal Intent launch activation.
func (a *App) ActivateFromIntent() {
	if w := a.lastUsedWorkspace(); w != nil {
		w.focusWindow()
		return
	}
	if a.ws != nil {
		a.ws.focusWindow()
	}
}
