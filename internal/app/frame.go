package app

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// frameState is what xTTY remembers of its main window between runs: its
// size and whether it was maximized. Position is not stored: Wayland does
// not let an app place its own windows, and a compositor picks the spot.
type frameState struct {
	Width, Height float64
	Maximized     bool
	// BarWidth is the sidebar's chosen width in points; 0 is the default.
	BarWidth float64
}

// RestoreFrame reads the main window's saved size from the app's storage and
// gives it to the window before the view mounts. It runs in the app's own
// scope, before SetMainView: a frame set afterwards would not size the window
// that already opened.
func (a *App) RestoreFrame(cx *core.Scope) {
	a.frame = core.NewPersisted(cx, "window", frameState{}, core.PersistOptions{Version: 1})
	f := a.frame.GetUntracked()
	if f.Width <= 0 || f.Height <= 0 {
		return
	}
	desktop.SetMainWindowFrame(cx, desktop.WindowFrame{Width: core.Points(f.Width), Height: core.Points(f.Height)})
	a.maximizedOnStart = f.Maximized
}

// saveFrame writes the main window's current size. It is called as the
// window closes, before the app may still cancel the close, so the size is
// the one the user last saw.
// saveBarWidth writes the sidebar's chosen width into the saved frame,
// keeping the window size beside it.
func (a *App) saveBarWidth() {
	if a.frame == nil || a.barWidth == nil {
		return
	}
	saved := a.frame.GetUntracked()
	saved.BarWidth = float64(a.barWidth.Get())
	_ = a.frame.Set(saved)
}

func (a *App) saveFrame(cx *core.Scope) {
	if a.frame == nil {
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
	saved := a.frame.GetUntracked()
	saved.Width, saved.Height = float64(f.Width), float64(f.Height)
	saved.Maximized = desktop.Maximized(cx)
	_ = a.frame.Set(saved)
}
