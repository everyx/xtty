//go:build linux

package terminal

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
)

// closeGrace bounds how long each escalation step waits for the shell to end
// before the next signal or the Terminal.Close fallback.
const closeGrace = 500 * time.Millisecond

// procID identifies one shell process without relying on PID reuse: start is
// field 22 of /proc/<pid>/stat, which changes for a new process reusing pid.
type procID struct {
	pid   int
	start string
}

func readProcID(pid int) (procID, bool) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return procID{}, false
	}
	i := strings.LastIndexByte(string(data), ')')
	if i < 0 {
		return procID{}, false
	}
	fields := strings.Fields(string(data[i+1:]))
	if len(fields) < 20 {
		return procID{}, false
	}
	switch fields[0] {
	case "Z", "X", "x":
		return procID{}, false
	}
	return procID{pid: pid, start: fields[19]}, true
}

func (id procID) alive() bool {
	cur, ok := readProcID(id.pid)
	return ok && cur.start == id.start
}

// signalShell sends sig to the shell's process group only after confirming
// that pid still names the same process, so a reaped shell's reused PID is
// never signalled.
func (id procID) signalShell(sig syscall.Signal) {
	if !id.alive() {
		return
	}
	err := syscall.Kill(-id.pid, sig)
	if err != nil && !errors.Is(err, syscall.ESRCH) {
		return
	}
}

// keepSlave waits until term has a PTY shell, opens its slave descriptor and
// hands it to accept while the terminal is still current. The returned fd is
// closed if accept declines it.
func keepSlave(term *terminal.Terminal, accept func(*os.File) bool) {
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for {
			if done(term) {
				return
			}
			if pid := term.Pid(); pid > 0 {
				if id, ok := readProcID(pid); ok {
					if f := holdSlaveID(id); f != nil {
						if !accept(f) {
							_ = f.Close()
						}
						return
					}
				}
			}
			if time.Now().After(deadline) {
				return
			}
			select {
			case <-term.Done():
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
}

// closeDiscarded ends a discarded terminal without hanging up the other
// process groups of its session. NSGo's Terminal.Close signals every process
// group in the PTY session, which also kills background GUI apps started from
// the shell (for example `winc .`). Ghostty and Ptyxis only hang up the shell
// process group and let other groups survive. We do the same: signal only the
// shell's process group, wait for NSGo to reap it and close the PTY naturally,
// then call Terminal.Close once the PTY session is already gone.
//
// Linux's /proc is required to identify the shell and hold its slave PTY;
// where /proc is unavailable or hides the shell, NSGo's normal Close remains
// the fallback and may hang up the rest of the session.
func closeDiscarded(term *terminal.Terminal, slave *os.File) {
	pid := term.Pid()
	if pid <= 0 {
		if slave != nil {
			_ = slave.Close()
		}
		term.Close()
		return
	}
	go func() {
		defer term.Close()
		if slave != nil {
			defer func() { _ = slave.Close() }()
		}
		if done(term) {
			return
		}
		id, ok := readProcID(pid)
		if !ok {
			waitClosed(term, 2*time.Second)
			return
		}
		if slave == nil {
			// If the session keeper did not open a slave, open one now so
			// the shell's exit cannot make the reader see EOF before NSGo
			// reaps it and calls the session-wide PTY.Close.
			slave = holdSlaveID(id)
			if slave != nil {
				defer func() { _ = slave.Close() }()
			}
		}
		if done(term) || !id.alive() {
			waitClosed(term, 2*time.Second)
			return
		}
		id.signalShell(syscall.SIGHUP)
		if waitClosed(term, closeGrace) {
			return
		}
		id.signalShell(syscall.SIGTERM)
		if waitClosed(term, closeGrace) {
			return
		}
		id.signalShell(syscall.SIGKILL)
		// If the PTY still cannot finish, the deferred Close is the last
		// resort that ends every remaining process group of the session.
		waitClosed(term, 2*time.Second)
	}()
}

func done(term *terminal.Terminal) bool {
	select {
	case <-term.Done():
		return true
	default:
		return false
	}
}

func waitClosed(term *terminal.Terminal, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-term.Done():
		return true
	case <-timer.C:
		return false
	}
}

// holdSlaveID opens the PTY slave behind the shell's descriptor 0 without
// making it our controlling terminal. It re-checks the shell's process
// identity around the lookup so a stale PID cannot open an unrelated PTY.
func holdSlaveID(id procID) *os.File {
	if !id.alive() {
		return nil
	}
	path, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/0", id.pid))
	if err != nil || !strings.HasPrefix(path, "/dev/pts/") || !id.alive() {
		return nil
	}
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil
	}
	if !id.alive() {
		_ = f.Close()
		return nil
	}
	return f
}
