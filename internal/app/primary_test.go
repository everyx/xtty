package app

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
)

// primaryConfig runs a shell program that echoes each input line with a
// distinct prefix, so tests can observe what reached the program's stdin.
func primaryConfig() config.Config {
	cfg := config.Default()
	cfg.Terminal.Shell = []string{"/bin/sh", "-c", `while IFS= read -r line; do printf 'GOT:%s\n' "$line"; done`}
	return cfg
}

func primaryEnv(paste bool) nsgotest.Option {
	return nsgotest.Environment(core.Environment{
		OS: core.OSLinux, Idiom: core.IdiomDesktop, PrimarySelection: true, PrimaryPaste: paste,
	})
}

func primaryTerm(t *testing.T, app *nsgotest.App, a *App) *terminal.Terminal {
	t.Helper()
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:terminal-term-1-screen") })
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no terminal term-1")
	}
	return ts.Term()
}

func setPrimarySelection(t *testing.T, app *nsgotest.App, a *App, text string) {
	t.Helper()
	app.Post(func() { a.ws.scope.SetPrimarySelection(text) })
	app.WaitUntil(5*time.Second, func() bool { return app.PrimarySelection == text })
}

func focusTerminal(app *nsgotest.App, a *App) {
	app.Post(func() { a.ws.activeTab().refs["term-1"].Focus() })
	app.Settle()
}

func middleClickTerminal(app *nsgotest.App) {
	app.MouseDown("id:terminal-term-1-screen", core.MouseButtonMiddle)
	app.MouseUp("id:terminal-term-1-screen", core.MouseButtonMiddle)
	app.Settle()
}

// middleClickIgnored clicks, then submits sentinel so the shell's reply
// proves the line was read without marker being pasted into it.
func middleClickIgnored(t *testing.T, app *nsgotest.App, term *terminal.Terminal, marker, sentinel string) {
	t.Helper()
	middleClickTerminal(app)
	term.Send([]byte(sentinel + "\r"))
	app.WaitUntil(5*time.Second, func() bool {
		return strings.Contains(term.Text(), "GOT:"+sentinel)
	})
	if strings.Contains(term.Text(), marker) {
		t.Fatalf("middle click pasted %q while primary paste was disabled: %q", marker, term.Text())
	}
}

// TestPrimaryCopyOnSelect checks SelectAll writes the primary selection
// without touching the regular clipboard, even when middle-click paste is
// disabled.
func TestPrimaryCopyOnSelect(t *testing.T) {
	app, a := start(t, primaryConfig(), primaryEnv(false))
	term := primaryTerm(t, app, a)
	const regular = "regular-clipboard-42"
	app.Post(func() { a.ws.scope.SetClipboard(regular) })
	app.Settle()

	term.Feed([]byte("select-me\r\n"))
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(term.Text(), "select-me") })
	app.Post(func() { a.ws.activeTab().refs["term-1"].SelectAll() })
	app.WaitUntil(5*time.Second, func() bool {
		return strings.Contains(app.PrimarySelection, "select-me")
	})
	if got := app.Clipboard; got != regular {
		t.Fatalf("SelectAll changed regular clipboard to %q, want %q", got, regular)
	}
}

// TestPrimaryMiddleClickPaste checks middle click pastes the primary
// selection when the desktop allows it, and does nothing when it does not.
func TestPrimaryMiddleClickPaste(t *testing.T) {
	t.Run("allowed", func(t *testing.T) {
		app, a := start(t, primaryConfig(), primaryEnv(true))
		term := primaryTerm(t, app, a)
		const marker = "MIDDLE_ALLOWED_71"
		setPrimarySelection(t, app, a, marker)

		middleClickTerminal(app)
		app.WaitUntil(5*time.Second, func() bool { return strings.Contains(term.Text(), marker) })
		app.Key("enter")
		app.WaitUntil(5*time.Second, func() bool {
			return strings.Contains(term.Text(), "GOT:"+marker)
		})
	})

	t.Run("disabled", func(t *testing.T) {
		app, a := start(t, primaryConfig(), primaryEnv(false))
		term := primaryTerm(t, app, a)
		const marker = "MIDDLE_DISABLED_72"
		setPrimarySelection(t, app, a, marker)

		middleClickIgnored(t, app, term, marker, "SENTINEL_DISABLED_72")
	})
}

// TestPrimaryMiddleClickFollowsEnvironment checks the panel re-renders when
// Env.PrimaryPaste changes, so middle click starts pasting without a restart.
func TestPrimaryMiddleClickFollowsEnvironment(t *testing.T) {
	app, a := start(t, primaryConfig(), primaryEnv(false))
	term := primaryTerm(t, app, a)
	const before = "DYNAMIC_BEFORE_73"
	const after = "DYNAMIC_AFTER_74"
	const offAgain = "DYNAMIC_OFF_76"
	setPrimarySelection(t, app, a, before)
	middleClickIgnored(t, app, term, before, "SENTINEL_BEFORE_73")

	app.SetEnvironment(core.Environment{
		OS: core.OSLinux, Idiom: core.IdiomDesktop, PrimarySelection: true, PrimaryPaste: true,
	})
	app.Settle()
	if got := term.Text(); !strings.Contains(got, "GOT:SENTINEL_BEFORE_73") {
		t.Fatalf("preference change lost terminal output: %q", got)
	}
	setPrimarySelection(t, app, a, after)

	middleClickTerminal(app)
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(term.Text(), after) })
	app.Key("enter")
	app.WaitUntil(5*time.Second, func() bool {
		return strings.Contains(term.Text(), "GOT:"+after)
	})

	app.SetEnvironment(core.Environment{
		OS: core.OSLinux, Idiom: core.IdiomDesktop, PrimarySelection: true, PrimaryPaste: false,
	})
	app.Settle()
	setPrimarySelection(t, app, a, offAgain)
	middleClickIgnored(t, app, term, offAgain, "SENTINEL_OFF_76")
}

// TestPrimaryShiftInsertPastes checks Shift+Insert always pastes the primary
// selection, independent of the desktop middle-click preference.
func TestPrimaryShiftInsertPastes(t *testing.T) {
	app, a := start(t, primaryConfig(), primaryEnv(false))
	term := primaryTerm(t, app, a)
	const marker = "SHIFT_INSERT_75"
	setPrimarySelection(t, app, a, marker)
	app.Post(func() { a.ws.scope.SetClipboard("regular-clipboard-75") })
	app.Settle()

	focusTerminal(app, a)
	app.Key("shift+insert")
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(term.Text(), marker) })
	app.Key("enter")
	app.WaitUntil(5*time.Second, func() bool {
		return strings.Contains(term.Text(), "GOT:"+marker)
	})
}
