package app

import (
	"github.com/nsgo-dev/nsgo/core"
)

// applyPresentation applies the look the settings ask for: the light or
// dark appearance, over the desktop's theme and accent. It reads the
// config signal, so an edit rebuilds the window's look.
func (a *App) applyPresentation(cx *core.Scope) {
	c := a.cfg.Get()
	switch c.Appearance.Theme {
	case "dark":
		cx.SetAppearance(core.AppearanceDark)
	case "light":
		cx.SetAppearance(core.AppearanceLight)
	default:
		cx.SetAppearance(core.AppearanceSystem)
	}
}
