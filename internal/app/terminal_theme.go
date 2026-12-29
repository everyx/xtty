package app

import (
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"xtty/internal/config"
)

// terminalPalettes is the resolved palette pair for the config in force, plus
// the material-tinted copies. Everything reads these same Theme pointers so
// NSGo compares them by identity and does not reapply colors on panel
// rebuilds, and so removing a theme file later cannot silently swap an
// unrelated rebuild's palette.
type terminalPalettes struct {
	light, dark                 *terminal.Theme
	materialLight, materialDark *terminal.Theme
}

// resolveTerminalPalettes resolves spec against the scope-free app config
// directory; resolveTerminalPalettesIn is the injected-dir form the app uses.
func resolveTerminalPalettes(spec string) (terminalPalettes, error) {
	return resolveTerminalPalettesIn(spec, config.AppConfigDir())
}

// resolveTerminalPalettesIn resolves both halves before accepting either. A nil
// light/dark pair keeps NSGo's bundled VS Code pair; its material-tinted copy
// is still prepared from those defaults.
func resolveTerminalPalettesIn(spec, dir string) (terminalPalettes, error) {
	light, dark, err := config.ResolveTerminalThemeIn(dir, spec)
	if err != nil {
		return terminalPalettes{}, err
	}
	p := terminalPalettes{light: light, dark: dark}
	if light == nil {
		p.materialLight = tintedTerminalTheme(terminal.LightTheme())
		p.materialDark = tintedTerminalTheme(terminal.DarkTheme())
	} else if light == dark {
		p.materialLight = tintedTerminalTheme(light)
		p.materialDark = p.materialLight
	} else {
		p.materialLight = tintedTerminalTheme(light)
		p.materialDark = tintedTerminalTheme(dark)
	}
	return p, nil
}

func defaultTerminalPalettes() terminalPalettes {
	p, _ := resolveTerminalPalettes("")
	return p
}

// themes returns the light and dark palettes for a window: the material tint
// when the window material shows, else the selected pair.
func (p terminalPalettes) themes(cx *core.Scope) (light, dark *terminal.Theme) {
	if desktop.ShowsMaterial(cx) {
		return p.materialLight, p.materialDark
	}
	return p.light, p.dark
}

func tintedTerminalTheme(th *terminal.Theme) *terminal.Theme {
	c := *th
	c.Background = tint(c.Background, materialTerminalOpacity)
	return &c
}
