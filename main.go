// Command xtty is a terminal emulator: windows of terminals in tabs and
// splits, drawn with NSGo over Ghostty's terminal library.
package main

//go:generate go run ./cmd/genicon

import (
	"fmt"
	"os"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"

	xtty "xtty/internal/app"
	"xtty/internal/config"
	xtlaunch "xtty/internal/launch"

	// Registers the catalogs (the appName the packages list xTTY under).
	_ "xtty/locales"
)

func main() {
	if handled, err := xtlaunch.HandleCLI(os.Args[1:], os.Stdout, os.Stderr); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, "xtty:", err)
			os.Exit(1)
		}
		return
	}
	var initial *xtlaunch.Request
	parseLaunch := func(args []string) ([]byte, error) {
		req, ok, err := xtlaunch.Parse(args)
		if err != nil {
			return nil, fmt.Errorf("xtty: %w", err)
		}
		if !ok {
			return nil, nil
		}
		initial = &req
		return req.Marshal()
	}
	nsgo.Run(func(app *core.Scope) {
		c, err := config.Load()
		if err != nil {
			// A broken file still starts, with the defaults, and the settings
			// page shows the error once it opens.
			fmt.Fprintln(os.Stderr, "xtty:", err)
		}
		a := xtty.New(c)
		a.SetAppScope(app)
		if initial != nil {
			a.SetInitialLaunch(*initial)
		}
		if err != nil {
			a.Reload(c, err)
		}
		// The size the window last had goes in before the window opens: after
		// SetMainView it is too late for the window's first frame.
		a.RestoreFrame(app)
		if path, err := config.Path(); err == nil {
			config.Watch(path, 500e6, a.Reload)
		}
		nsgo.SetMainView(app, a.Root)
	}, nsgo.LaunchFiles(nil), nsgo.LaunchData(parseLaunch), nsgo.WindowSize(xtty.DefaultWindowWidth, xtty.DefaultWindowHeight), nsgo.WindowTitleBar(core.TitleBarHidden, xtty.TitleBarHeight),
		nsgo.WindowMaterial(core.WindowMaterialMica))
}
