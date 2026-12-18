//go:build linux

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	baseterminal "github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
)

// startBackgroundTab starts an interactive bash tab with a background process
// in its own process group that ignores HUP/TERM and closes its stdio, like a
// GUI editor launched from the shell (the `winc .` case in #20).
func startBackgroundTab(t *testing.T) (*nsgotest.App, *App, *baseterminal.Terminal, int) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	cfg := config.Default()
	cfg.Terminal.Shell = []string{bash, "--noprofile", "--norc", "-i"}
	app, a := start(t, cfg)
	ts, ok := a.Terminal("term-1")
	if !ok || ts.Term() == nil {
		t.Fatal("no terminal term-1")
	}
	term := ts.Term()
	app.WaitUntil(5*time.Second, func() bool { return term.Pid() > 0 })
	if !term.Send([]byte("PS1='XTTY_PROMPT> '; printf 'XTTY_%s\\n' READY\n")) {
		t.Fatal("cannot set shell prompt")
	}
	app.WaitUntil(5*time.Second, func() bool { return strings.Contains(term.Text(), "XTTY_READY") })
	waitForKeeper(t, term)

	pidFile := filepath.Join(t.TempDir(), "background.pid")
	cmd := fmt.Sprintf("sh -c 'trap \"\" HUP TERM; echo $$ > \"$1\"; exec sleep 30' sh %s </dev/null >/dev/null 2>&1 & echo READY\n", shellQuotePath(pidFile))
	if !term.Send([]byte(cmd)) {
		t.Fatal("cannot send shell command")
	}
	var bgPid int
	app.WaitUntil(5*time.Second, func() bool {
		data, err := os.ReadFile(pidFile)
		if err != nil || !strings.Contains(term.Text(), "READY") {
			return false
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil || pid <= 0 {
			return false
		}
		bgPid = pid
		return true
	})
	if bgPid <= 0 {
		t.Fatal("background pid was not recorded")
	}
	t.Cleanup(func() { _ = syscall.Kill(bgPid, syscall.SIGKILL) })
	shellPgrp, err := syscall.Getpgid(term.Pid())
	if err != nil {
		t.Fatal(err)
	}
	bgPgrp, err := syscall.Getpgid(bgPid)
	if err != nil {
		t.Fatal(err)
	}
	if shellPgrp != term.Pid() {
		t.Fatalf("shell process group = %d, want its session leader %d", shellPgrp, term.Pid())
	}
	if shellPgrp == bgPgrp {
		t.Fatalf("background process shares shell process group %d; shell job control is not active", shellPgrp)
	}
	return app, a, term, bgPid
}

func assertBackgroundAlive(t *testing.T, bgPid int) {
	t.Helper()
	// Wait past NSGo's full 250ms TERM + 250ms KILL escalation window so a
	// regression to signalling the whole session cannot pass early.
	time.Sleep(700 * time.Millisecond)
	if err := syscall.Kill(bgPid, 0); err != nil {
		t.Fatalf("background process %d was terminated with the tab: %v", bgPid, err)
	}
}

// TestCloseTabKeepsBackgroundProcessGroup checks an explicit tab close hangs up
// only the shell's process group, leaving the background process alive.
func TestCloseTabKeepsBackgroundProcessGroup(t *testing.T) {
	app, a, term, bgPid := startBackgroundTab(t)
	app.Post(func() { a.ws.closeTabNow(a.ws.activeTab()) })
	app.Settle()
	select {
	case <-term.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("terminal did not finish closing")
	}
	assertBackgroundAlive(t, bgPid)
}

// TestShellExitKeepsBackgroundProcessGroup checks a natural shell exit with
// exit_action=close also keeps the background process alive instead of
// letting NSGo's EOF close signal the whole session before reaping the shell.
func TestShellExitKeepsBackgroundProcessGroup(t *testing.T) {
	app, _, term, bgPid := startBackgroundTab(t)
	if !term.Send([]byte("exit\n")) {
		t.Fatal("cannot tell shell to exit")
	}
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("id:tab-term-1") })
	select {
	case <-term.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("terminal did not finish closing")
	}
	assertBackgroundAlive(t, bgPid)
}

// waitForKeeper waits until the session has opened its extra slave PTY fd,
// so the natural-exit test exercises the keeper rather than a scheduling race.
func waitForKeeper(t *testing.T, term *baseterminal.Terminal) {
	t.Helper()
	tty, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/0", term.Pid()))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		entries, err := os.ReadDir("/proc/self/fd")
		if err == nil {
			for _, e := range entries {
				link, err := os.Readlink("/proc/self/fd/" + e.Name())
				if err == nil && link == tty {
					return
				}
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("session keeper did not keep slave %s", tty)
}
