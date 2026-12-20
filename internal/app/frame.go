package app

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// DefaultWindowWidth and DefaultWindowHeight size the first run's windows
// until a window size has been remembered.
const (
	DefaultWindowWidth  core.Points = 1100
	DefaultWindowHeight core.Points = 720
)

// frameState is what xTTY remembers of its windows between runs: their size
// and whether the last one was maximized. Position is not stored: Wayland
// does not let an app place its own windows, and a compositor picks the spot.
type frameState struct {
	Width, Height float64
	Maximized     bool
	// BarWidth is the sidebar's chosen width in points; 0 is the default.
	BarWidth float64
}

// windowSize returns the saved size in points, and whether a valid one was
// stored.
func (f frameState) windowSize() (core.Points, core.Points, bool) {
	if f.Width <= 0 || f.Height <= 0 {
		return 0, 0, false
	}
	return core.Points(f.Width), core.Points(f.Height), true
}

// RestoreFrame reads the saved window size from the app's storage and gives
// it to the main window before the view mounts. It runs in the app's own
// scope, before SetMainView: a frame set afterwards would not size the window
// that already opened. New windows normally take their size from the previous
// active window's live frame; savedWindowSize is their fallback when no live
// frame is reported.
func (a *App) RestoreFrame(cx *core.Scope) {
	a.frame = core.NewPersisted(cx, "window", frameState{}, core.PersistOptions{Version: 1})
	f := a.frame.GetUntracked()
	if width, height, ok := f.windowSize(); ok {
		desktop.SetMainWindowFrame(cx, desktop.WindowFrame{Width: width, Height: height})
		a.maximizedOnStart = f.Maximized
	}
}

// savedWindowSize returns the remembered window size, or the defaults when
// no window has saved a valid one (or tests never called RestoreFrame). It
// backs the main window on startup and new windows only when their source
// window has no live frame yet.
func (a *App) savedWindowSize() (core.Points, core.Points) {
	if a.frame != nil {
		if width, height, ok := a.frame.GetUntracked().windowSize(); ok {
			return width, height
		}
	}
	return DefaultWindowWidth, DefaultWindowHeight
}

// saveBarWidth writes ws's sidebar width into the saved frame,
// keeping the window size beside it. It runs at disposal (see
// NewWorkspace's Cleanup), so whichever window closes last leaves
// the width the next launch starts from.
func (a *App) saveBarWidth(ws *Workspace) {
	if a.frame == nil || ws == nil || ws.barWidthSig == nil {
		return
	}
	saved := a.frame.GetUntracked()
	saved.BarWidth = float64(ws.barWidthSig.Get())
	_ = a.frame.Set(saved)
}

// saveFrame writes the closing window's current size. It is called before the
// app may still cancel the close, so the size is the one the user last saw;
// whichever window closes last leaves the size the next launch restores, and
// the fallback new windows use when no live frame is reported yet.
func (a *App) saveFrame(cx *core.Scope, ws *Workspace) {
	if a.frame == nil {
		return
	}
	saved := a.frame.GetUntracked()
	if ws != nil && (ws.fullscreenActive.Get() || ws.fullscreenTransitionActive()) {
		if ws.normalFrameOK {
			saved.Width, saved.Height = float64(ws.normalFrameW), float64(ws.normalFrameH)
			saved.Maximized = ws.normalMaximized
		} else {
			w, h := a.savedWindowSize()
			saved.Width, saved.Height = float64(w), float64(h)
		}
		_ = a.frame.Set(saved)
		return
	}
	win := cx.CurrentWindow()
	if win == nil {
		return
	}
	f := win.Frame()
	if f.Width <= 0 || f.Height <= 0 {
		return
	}
	saved.Width, saved.Height = float64(f.Width), float64(f.Height)
	saved.Maximized = desktop.Maximized(cx)
	_ = a.frame.Set(saved)
}
