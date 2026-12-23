package app

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
	"xtty/internal/intent"
)

// TestLaunchIntentOpensWindowWithCommandTabs checks a Terminal Intent call
// opens one window with a tab per command, in order, with environment,
// working directory and keep-open applied.
func TestLaunchIntentOpensWindowWithCommandTabs(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	dir1, dir2 := t.TempDir(), t.TempDir()
	req := intent.Request{
		KeepOpen: true,
		Commands: []intent.Command{
			{Argv: []string{"/bin/sh", "-c", `printf 'INTENT_%s\n' "$XTTY_INTENT_ENV"`}, Env: []string{"XTTY_INTENT_ENV=one"}, Dir: dir1},
			{Argv: []string{"/bin/sh", "-c", `printf 'INTENT_%s\n' "$XTTY_INTENT_ENV"`}, Env: []string{"XTTY_INTENT_ENV=two"}, Dir: dir2},
		},
	}
	app.Post(func() { a.LaunchIntent(req) })
	app.WaitUntil(5*time.Second, func() bool {
		return len(a.workspaces) == 2 && len(a.workspaces[1].tabs.Get()) == 2
	})
	ws := a.workspaces[1]
	tabs := ws.tabs.Get()
	if got := ws.active.Get(); got != tabs[0].key {
		t.Fatalf("active tab = %q, want first command tab %q", got, tabs[0].key)
	}
	for i, tc := range []struct {
		dir  string
		out  string
		hold bool
	}{
		{dir1, "INTENT_one", true},
		{dir2, "INTENT_two", true},
	} {
		tab := tabs[i]
		if got := tabWantedDir(t, a, tab); got != tc.dir {
			t.Errorf("tab %d dir = %q, want %q", i+1, got, tc.dir)
		}
		ts, ok := a.Terminal(tab.activePanel.Get())
		if !ok {
			t.Fatalf("tab %d has no terminal", i+1)
		}
		if !ts.HoldsOnExit() {
			t.Errorf("tab %d does not hold on exit", i+1)
		}
		app.WaitUntil(5*time.Second, func() bool {
			return ts.Term() != nil && strings.Contains(ts.Term().Text(), tc.out)
		})
		app.WaitUntil(5*time.Second, func() bool { return ts.Exited() })
	}
	app.Settle()
	if got := len(ws.tabs.Get()); got != 2 {
		t.Fatalf("tabs after held commands exited = %d, want 2", got)
	}
	// Activate must not open another window.
	app.Post(func() { a.ActivateFromIntent() })
	app.Settle()
	if got := len(a.workspaces); got != 2 {
		t.Fatalf("ActivateFromIntent opened a window: workspaces = %d, want 2", got)
	}
}

// TestLaunchIntentPreservesArgv0 checks an argv0-preserving command wrapper
// reaches the child unchanged.
func TestLaunchIntentPreservesArgv0(t *testing.T) {
	app, a := startWithWindows(t, config.Default())
	req := intent.Request{
		KeepOpen: true,
		Commands: []intent.Command{{
			Argv: []string{"/bin/sh", "-c", `exec "$0" "$@"`, "sh", "-c", `printf 'ARGV0_%s\n' "$0"`},
			Dir:  t.TempDir(),
		}},
	}
	app.Post(func() { a.LaunchIntent(req) })
	app.WaitUntil(5*time.Second, func() bool { return len(a.workspaces) == 2 })
	ts, ok := a.Terminal(a.workspaces[1].activeTab().activePanel.Get())
	if !ok {
		t.Fatal("no terminal for argv0 tab")
	}
	app.WaitUntil(5*time.Second, func() bool {
		return ts.Term() != nil && strings.Contains(ts.Term().Text(), "ARGV0_sh")
	})
}

// TestInitialIntentBuildsMainWindowWithoutDefaultShell checks a D-Bus-activated
// cold launch seeds the main window with the requested command tabs instead of
// opening a default shell window plus a second command window.
func TestInitialIntentBuildsMainWindowWithoutDefaultShell(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := New(config.Default())
	dir1, dir2 := t.TempDir(), t.TempDir()
	a.SetInitialIntent(intent.Request{
		KeepOpen: true,
		Commands: []intent.Command{
			{Argv: []string{"/bin/sh", "-c", "printf 'COLD_ONE\\n'"}, Dir: dir1},
			{Argv: []string{"/bin/sh", "-c", "printf 'COLD_TWO\\n'"}, Dir: dir2},
		},
	})
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		a.SetAppScope(cx)
		cx.SetMainView(a.Root)
	}, nsgotest.Size(1000, 700), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, CanStartDrag: true}))
	app.WaitUntil(5*time.Second, func() bool { return len(a.workspaces) == 1 && len(a.workspaces[0].tabs.Get()) == 2 })
	ws := a.workspaces[0]
	tabs := ws.tabs.Get()
	if ws.active.Get() != tabs[0].key {
		t.Fatalf("active tab = %q, want first command tab %q", ws.active.Get(), tabs[0].key)
	}
	for i, tc := range []struct {
		dir string
		out string
	}{{dir1, "COLD_ONE"}, {dir2, "COLD_TWO"}} {
		tab := tabs[i]
		if got := tabWantedDir(t, a, tab); got != tc.dir {
			t.Errorf("tab %d dir = %q, want %q", i+1, got, tc.dir)
		}
		ts, ok := a.Terminal(tab.activePanel.Get())
		if !ok {
			t.Fatalf("tab %d has no terminal", i+1)
		}
		app.WaitUntil(5*time.Second, func() bool {
			return ts.Term() != nil && strings.Contains(ts.Term().Text(), tc.out)
		})
	}
}
