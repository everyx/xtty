// Package terminal runs xtty's terminals and keeps what their tabs read:
// the program's title and directory, whether it is at a prompt, the search
// state, and the terminal itself across an in-place restart.
//
// It is UI-free: it draws nothing and knows no workspace, so it can be tested
// on its own and a window only reads the state it exposes.
package terminal

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"

	"xtty/internal/config"
)

// Session is one terminal and what its tab reads.
type Session struct {
	term  *terminal.Terminal
	title *core.Signal[string]
	// dir is the shell's working directory (OSC 7), for the tab's name when
	// the program sets no title.
	dir *core.Signal[string]
	// err is why the program failed to start, "" when it runs; the pane shows
	// it with a restart button.
	err *core.Signal[string]
	// gen changes when the terminal is replaced in place (a restart), so the
	// view renders again with the new one.
	gen *core.Signal[int]
	// searchStatus is the terminal's search, as the engine reports it, for
	// the search bar.
	searchStatus *core.Signal[terminal.SearchStatus]
	// atPrompt is true between a prompt mark and the command's output.
	atPrompt atomic.Bool
	// exited is true once the program ended and before a restart.
	exited atomic.Bool
	// wantedDir is the directory the program was last started in, for a
	// restart.
	wantedDir string
	// command is the explicit program and arguments from a launch request,
	// or nil to use the configured shell; env holds KEY=value overrides and
	// hold keeps the last screen after the program exits instead of
	// following exit_action.
	command []string
	env     []string
	hold    bool
	// onExit hears the program's exit code, on the scope's goroutine.
	onExit func(code int)
	// onNotify hears a program's desktop notification, on the scope's
	// goroutine.
	onNotify func(title, body string)
	// slave keeps one PTY slave fd open while the shell runs so the reader
	// cannot see EOF and call NSGo's session-wide close before the shell is
	// reaped (see closeDiscarded).
	slaveMu  sync.Mutex
	slave    *os.File
	slaveGen uint64
}

// NewSession makes a session with empty signals, before its program starts.
func newSession(cx *core.Scope) *Session {
	return &Session{
		title:        core.NewSignal(cx, ""),
		dir:          core.NewSignal(cx, ""),
		err:          core.NewSignal(cx, ""),
		gen:          core.NewSignal(cx, 0),
		searchStatus: core.NewSignal(cx, terminal.SearchStatus{}),
	}
}

// Term is the running terminal, or nil when its program has not started.
func (s *Session) Term() *terminal.Terminal { return s.term }

// Title is the title the program set, or "".
func (s *Session) Title() string { return s.title.Get() }

// Dir is the directory the shell last reported (OSC 7), or "".
func (s *Session) Dir() string { return s.dir.Get() }

// Err is why the program failed to start, or "".
func (s *Session) Err() string { return s.err.Get() }

// SetErr records why the program failed to start.
func (s *Session) SetErr(msg string) { s.err.Set(msg) }

// Gen changes when a restart replaces the terminal.
func (s *Session) Gen() int { return s.gen.Get() }

// SearchStatus is the terminal's search state.
func (s *Session) SearchStatus() terminal.SearchStatus { return s.searchStatus.Get() }

// SetAtPrompt records whether the shell is at its prompt. Shell integration
// sets it; tests set it too.
func (s *Session) SetAtPrompt(at bool) { s.atPrompt.Store(at) }

// AtPrompt reports whether the shell is at its prompt.
func (s *Session) AtPrompt() bool { return s.atPrompt.Load() }

// Exited reports whether the program ended and has not restarted.
func (s *Session) Exited() bool { return s.exited.Load() }

// WantedDir is the directory the program was last started in.
func (s *Session) WantedDir() string { return s.wantedDir }

// HoldsOnExit reports whether this session keeps its last screen after its
// program exits, instead of applying the configured exit_action.
func (s *Session) HoldsOnExit() bool { return s.hold }

// Running reports whether the program still runs: it has a terminal that has
// not exited, and is not at a prompt.
func (s *Session) Running() bool {
	return s.term != nil && s.err.Get() == "" && !s.exited.Load() && !s.atPrompt.Load()
}

// Close ends the program and forgets the terminal.
func (s *Session) Close() {
	s.slaveMu.Lock()
	s.slaveGen++
	slave := s.slave
	s.slave = nil
	s.slaveMu.Unlock()
	if s.term != nil {
		s.term.Close()
		s.term = nil
	}
	if slave != nil {
		_ = slave.Close()
	}
}

// closeForDiscard ends a panel's terminal when its tab or pane is closed.
// It hangs up only the shell's process group so background process groups
// started from the shell (a GUI app launched with `winc .`, for example) stay
// alive, matching Ghostty and Ptyxis; see closeDiscarded.
func (s *Session) closeForDiscard() {
	s.slaveMu.Lock()
	s.slaveGen++
	term := s.term
	s.term = nil
	slave := s.slave
	s.slave = nil
	s.slaveMu.Unlock()
	if term != nil {
		closeDiscarded(term, slave)
	} else if slave != nil {
		_ = slave.Close()
	}
}

// keepSlave starts holding the shell's PTY slave for the lifetime of term, so
// a daemonized background process closing its stdio cannot make the reader
// reach EOF before NSGo reaps the shell and closes the PTY itself.
func (s *Session) keepSlave(term *terminal.Terminal, gen uint64) {
	keepSlave(term, func(f *os.File) bool {
		s.slaveMu.Lock()
		defer s.slaveMu.Unlock()
		if s.slaveGen != gen {
			return false
		}
		s.slave = f
		return true
	})
}

// releaseSlaveFor closes the held slave once its terminal has finished, so
// shells that exit on their own do not keep an fd open after OnExit.
func (s *Session) releaseSlaveFor(gen uint64) {
	s.slaveMu.Lock()
	if s.slaveGen != gen {
		s.slaveMu.Unlock()
		return
	}
	s.slaveGen++
	slave := s.slave
	s.slave = nil
	s.slaveMu.Unlock()
	if slave != nil {
		_ = slave.Close()
	}
}

// start runs the program, replacing one that ended.
func (s *Session) start(cx *core.Scope, c config.Config, dir string, command, env []string, hold bool, onExit func(code int), onNotify func(title, body string)) error {
	s.wantedDir = dir
	s.command = append([]string(nil), command...)
	s.env = append([]string(nil), env...)
	s.hold = hold
	s.onExit = onExit
	s.onNotify = onNotify
	s.atPrompt.Store(false)
	s.exited.Store(false)
	s.slaveMu.Lock()
	s.slaveGen++
	gen := s.slaveGen
	oldSlave := s.slave
	s.slave = nil
	s.slaveMu.Unlock()
	if oldSlave != nil {
		_ = oldSlave.Close()
	}
	program := s.command
	if len(program) == 0 {
		program = c.Terminal.Shell
	}
	opts := terminal.Options{
		Command: program,
		// Declare the terminal's identity the way Ghostty does: our core
		// is libghostty-vt, so its capabilities (Kitty graphics and
		// keyboard protocols, truecolor) are real, and programs that gate
		// features on TERM_PROGRAM — Pi enables inline images only for
		// known terminals — enable them here without per-app overrides.
		// No TERM_PROGRAM_VERSION and no GHOSTTY_RESOURCES_DIR: we are not
		// Ghostty's build, and its resource paths do not exist here.
		Env:        append([]string{"TERM_PROGRAM=ghostty"}, s.env...),
		Cursor:     CursorStyleOf(c.Terminal.CursorStyle),
		Dir:        dir,
		Scrollback: c.Terminal.Scrollback,
		OnTitle: func(v string) {
			cx.Post(func() { s.title.Set(v) })
		},
		OnDir: func(d string) {
			cx.Post(func() { s.dir.Set(d) })
		},
		OnSearch: func(st terminal.SearchStatus) {
			cx.Post(func() { s.searchStatus.Set(st) })
		},
		OnNotification: func(title, body string) {
			cx.Post(func() {
				if s.onNotify != nil {
					s.onNotify(title, body)
				}
			})
		},
		// The shell's prompt marks say whether anything runs: between a prompt
		// and the command's output nothing does, so closing asks nothing. A
		// shell without shell integration sends no marks, and stays "running".
		OnCommandMark: func(m terminal.CommandMark) {
			switch m.Kind {
			case terminal.CommandPromptStart, terminal.CommandInputStart:
				s.atPrompt.Store(true)
			case terminal.CommandOutputStart, terminal.CommandEnd:
				s.atPrompt.Store(false)
			}
		},
		OnExit: func(code int) {
			s.releaseSlaveFor(gen)
			cx.Post(func() {
				s.exited.Store(true)
				if s.onExit != nil {
					s.onExit(code)
				}
			})
		},
	}
	t, err := terminal.New(opts)
	if err != nil {
		return err
	}
	s.term = t
	s.keepSlave(t, gen)
	s.gen.Update(func(n int) int { return n + 1 })
	return nil
}

// Manager owns the app's sessions, names new panels, and starts, restarts and
// discards them. Its keys are app-wide, so a panel keeps its name as it moves
// between tabs.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*Session
	next     int
}

// NewManager makes an empty manager.
func NewManager() *Manager {
	return &Manager{sessions: map[string]*Session{}}
}

// NewKey names a new panel.
func (m *Manager) NewKey() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	return "term-" + strconv.Itoa(m.next)
}

// Get returns the session named key.
func (m *Manager) Get(key string) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[key]
	return s, ok
}

// StartOptions say how a terminal starts: Dir is the working directory (the
// home directory when empty), Command overrides the configured shell when
// non-empty, Env adds KEY=value overrides, and Hold keeps the last screen
// after the program exits instead of applying exit_action.
type StartOptions struct {
	Dir     string
	Command []string
	Env     []string
	Hold    bool
}

// Start makes session key and runs opts.Command, or the configured shell in
// opts.Dir (the home directory when empty). A start that fails keeps the
// session, with the error, so the pane shows it and offers a restart.
func (m *Manager) Start(cx *core.Scope, key string, c config.Config, opts StartOptions, onExit func(code int), onNotify func(title, body string)) (*Session, error) {
	s := newSession(cx)
	s.dir.Set(InitialDir(opts.Dir))
	m.mu.Lock()
	m.sessions[key] = s
	m.mu.Unlock()
	err := s.start(cx, c, opts.Dir, opts.Command, opts.Env, opts.Hold, onExit, onNotify)
	if err != nil {
		s.err.Set(err.Error())
	}
	return s, err
}

// Restart starts session key's program again after it ended or failed.
func (m *Manager) Restart(cx *core.Scope, key string, c config.Config) error {
	s, ok := m.Get(key)
	if !ok {
		return os.ErrNotExist
	}
	s.Close()
	return s.start(cx, c, s.wantedDir, s.command, s.env, s.hold, s.onExit, s.onNotify)
}

// Discard ends session key's program and forgets the session.
// CursorStyleOf maps the config's cursor_style word to NSGo's cursor shape.
func CursorStyleOf(s string) terminal.CursorStyle {
	switch s {
	case "bar":
		return terminal.CursorBar
	case "underline":
		return terminal.CursorUnderline
	}
	return terminal.CursorBlock
}

// SetCursorStyle changes the default cursor shape of every live terminal
// to s, without restarting any program.
func (m *Manager) SetCursorStyle(s terminal.CursorStyle) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, sess := range m.sessions {
		if sess.term != nil {
			sess.term.SetCursor(s)
		}
	}
}

func (m *Manager) Discard(key string) {
	m.mu.Lock()
	s := m.sessions[key]
	delete(m.sessions, key)
	m.mu.Unlock()
	if s != nil {
		s.closeForDiscard()
	}
}

// InitialDir is the directory a terminal opens in, as its tab shows it until
// the shell reports its own: dir, or the home directory when empty.
func InitialDir(dir string) string {
	if dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// ShellName names the program a terminal opens with, for its tab when it has
// neither a title nor a directory to show: the base name of the configured
// shell's first word, or "shell" for the login shell the system picks.
func ShellName(shell []string) string {
	if len(shell) == 0 || shell[0] == "" {
		return "shell"
	}
	return strings.TrimSuffix(filepath.Base(shell[0]), ".exe")
}
