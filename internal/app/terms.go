package app

import (
	"github.com/nsgo-dev/nsgo/core"

	"xtty/internal/config"
	"xtty/internal/i18n"
	xtterm "xtty/internal/terminal"
)

// NewTerminal starts a terminal for panel key with opts, running the
// configured shell in opts.Dir when opts.Command is empty. A start that fails
// keeps the panel's state, with the error, so the pane shows it and offers a
// restart.
//
// The session's callbacks post to the app anchor scope and resolve their
// owner workspace at fire time (wsOfPanel): a terminal outlives the build
// that created it and, once tabs can move between windows, the workspace
// that started it too. Capturing either scope or workspace here would
// silently drop every later callback once that workspace died.
func (a *App) NewTerminal(key string, c config.Config, opts xtterm.StartOptions) (*xtterm.Session, error) {
	return a.sessions.Start(a.anchorScope(), key, c, opts, func(code int) { a.exited(key, code) },
		func(title, body string) { a.notify(key, title, body) })
}

// restartPanel starts panel key's program again after it failed to start.
func (a *App) restartPanel(key string) {
	ts, ok := a.Terminal(key)
	if !ok {
		return
	}
	if err := a.sessions.Restart(a.anchorScope(), key, a.cfg.Get()); err != nil {
		ts.SetErr(err.Error())
		return
	}
	ts.SetErr("")
}

// exited handles a terminal's program ending, by the exit_action setting:
// close it (the default), keep its last screen, or start it again. A shell
// that exits as soon as it starts, such as one told to quit at its first
// prompt, follows the setting too; a program that cannot start is the error
// panel's, before a terminal exists. It runs on the graph goroutine (the
// session posts it to the app anchor), and resolves the owning workspace
// now, so a panel that moved windows exits into its current home.
func (a *App) exited(key string, code int) {
	ts, ok := a.Terminal(key)
	if !ok {
		return
	}
	// A launch asking to hold the terminal keeps its last screen regardless
	// of exit_action.
	if ts.HoldsOnExit() {
		return
	}
	ws := a.wsOfPanel(key)
	switch a.cfgValue.Terminal.ExitAction {
	case "keep":
	case "restart":
		if err := a.sessions.Restart(a.anchorScope(), key, a.cfgValue); err != nil {
			ts.SetErr(err.Error())
		} else {
			ts.SetErr("")
		}
	default:
		if ws != nil {
			if t := ws.tabOfPanel(key); t != nil {
				ws.closePanelNow(t, key)
				return
			}
		}
		a.discardPanel(key)
	}
}

// notify shows a program's desktop notification (OSC 9 or OSC 777), named
// after the terminal it came from.
func (a *App) notify(key, title, body string) {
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
	anchor := a.anchorScope()
	if title == "" {
		title = i18n.T(anchor, i18n.Terminal)
	}
	_ = anchor.ShowNotification(core.Notification{ID: "terminal-" + key, Title: title, Body: body}, nil)
}

// discardPanel closes panel key's terminal and forgets it.
func (a *App) discardPanel(key string) { a.sessions.Discard(key) }

// Terminal returns the terminal of panel key.
func (a *App) Terminal(key string) (*xtterm.Session, bool) { return a.sessions.Get(key) }
