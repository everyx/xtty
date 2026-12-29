// Command xtty is a terminal emulator: windows of terminals in tabs and
// splits, drawn with NSGo over Ghostty's terminal library.
package main

//go:generate go run ./cmd/genicon

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"

	xtty "xtty/internal/app"
	"xtty/internal/config"
	terminalintent "xtty/internal/intent"
	xtlaunch "xtty/internal/launch"

	// Registers the catalogs (the appName the packages list xTTY under).
	_ "xtty/locales"
)

func stripDbusActivated(args []string) ([]string, bool) {
	if len(args) > 0 && args[0] == "--dbus-activated" {
		return args[1:], true
	}
	return args, false
}

func main() {
	args, dbusActivated := stripDbusActivated(os.Args[1:])
	if handled, err := xtlaunch.HandleCLI(args, os.Stdout, os.Stderr); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, "xtty:", err)
			os.Exit(1)
		}
		return
	}
	var initial *xtlaunch.Request
	parseLaunch := func(args []string) ([]byte, error) {
		args, _ = stripDbusActivated(args)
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
	intentCtx, stopIntent := context.WithCancel(context.Background())
	defer stopIntent()
	nsgo.Run(func(app *core.Scope) {
		c, err := config.LoadIn(app.ConfigDir())
		a := xtty.NewWithConfigDir(c, app.ConfigDir())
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
		if app.ConfigDir() != "" {
			config.WatchIn(app.ConfigDir(), 500e6, a.ReloadAsync)
		}
		windowShown := !dbusActivated
		showMain := func() {
			if windowShown {
				return
			}
			windowShown = true
			nsgo.SetMainView(app, a.Root)
		}
		if windowShown {
			nsgo.SetMainView(app, a.Root)
		}
		if err := terminalintent.Connect(intentCtx, terminalintent.Handlers{
			Launch: func(req terminalintent.Request) {
				app.Post(func() {
					if !windowShown {
						a.SetInitialIntent(req)
						showMain()
						return
					}
					a.LaunchIntent(req)
				})
			},
			Activate: func() {
				app.Post(func() {
					showMain()
					a.ActivateFromIntent()
				})
			},
			Open: func([]string) {
				app.Post(func() {
					showMain()
					a.ActivateFromIntent()
				})
			},
		}); err != nil {
			fmt.Fprintln(os.Stderr, "xtty: terminal intent:", err)
			showMain()
		} else if dbusActivated {
			// A D-Bus activation always has a pending call; if it was invalid
			// or never arrived, still present a normal window instead of
			// leaving a hidden process behind.
			time.AfterFunc(5*time.Second, func() { app.Post(showMain) })
		}
	}, nsgo.LaunchFiles(nil), nsgo.LaunchData(parseLaunch), nsgo.WindowSize(xtty.DefaultWindowWidth, xtty.DefaultWindowHeight), nsgo.WindowTitleBar(core.TitleBarHidden, xtty.TitleBarHeight),
		nsgo.WindowMaterial(core.WindowMaterialMica))
}
