package app

import (
	"github.com/nsgo-dev/nsgo/core"

	"xtty/internal/config"
	"xtty/internal/i18n"
	xtterm "xtty/internal/terminal"
)

// NewTerminal starts a terminal for panel key, running the configured shell
// in dir (the home directory when empty). A start that fails keeps the panel's
// state, with the error, so the pane shows it and offers a restart.
func (a *App) NewTerminal(cx *core.Scope, ws *Workspace, key string, c config.Config, dir string) (*xtterm.Session, error) {
	// The terminal outlives the build that created it: a split command runs in a
	// render scope, and a callback posted to a scope that build disposed never
	// runs. Keep the callbacks on the workspace's scope, which lives as long
	// as the terminal.
	scope := cx
	if ws != nil && ws.scope != nil {
		scope = ws.scope
	}
	return a.sessions.Start(scope, key, c, dir, func(code int) { a.exited(scope, ws, key, code) },
		func(title, body string) { a.notify(scope, key, title, body) })
}

// restartPanel starts panel key's program again after it failed to start.
func (a *App) restartPanel(cx *core.Scope, w *Workspace, key string) {
	ts, ok := a.Terminal(key)
	if !ok {
		return
	}
	scope := cx
	if w != nil && w.scope != nil {
		scope = w.scope
	}
	if err := a.sessions.Restart(scope, key, a.cfg.Get()); err != nil {
		ts.SetErr(err.Error())
		return
	}
	ts.SetErr("")
}

// exited handles a terminal's program ending, by the exit_action setting:
// close it (the default), keep its last screen, or start it again. A shell
// that exits as soon as it starts, such as one told to quit at its first
// prompt, follows the setting too; a program that cannot start is the error
// panel's, before a terminal exists.
func (a *App) exited(cx *core.Scope, ws *Workspace, key string, code int) {
	if ws == nil {
		return
	}
	ts, ok := a.Terminal(key)
	if !ok {
		return
	}
	action := a.cfgValue.Terminal.ExitAction
	switch action {
	case "keep":
	case "restart":
		if err := a.sessions.Restart(cx, key, a.cfgValue); err != nil {
			ts.SetErr(err.Error())
		} else {
			ts.SetErr("")
		}
	default:
		if t := ws.tabOfPanel(key); t != nil {
			ws.closePanelNow(cx, t, key)
		} else {
			a.discardPanel(key)
		}
	}
}

// notify shows a program's desktop notification (OSC 9 or OSC 777), named
// after the terminal it came from.
func (a *App) notify(cx *core.Scope, key, title, body string) {
	if body == "" && title == "" {
		return
	}
	if title == "" {
		if ts, ok := a.Terminal(key); ok {
			title = ts.Title()
			if title == "" {
				title = dirName(ts.Dir())
			}
		}
	}
	if title == "" {
		title = i18n.T(cx, i18n.Terminal)
	}
	_ = cx.ShowNotification(core.Notification{ID: "terminal-" + key, Title: title, Body: body}, nil)
}

// discardPanel closes panel key's terminal and forgets it.
func (a *App) discardPanel(key string) { a.sessions.Discard(key) }

// Terminal returns the terminal of panel key.
func (a *App) Terminal(key string) (*xtterm.Session, bool) { return a.sessions.Get(key) }
