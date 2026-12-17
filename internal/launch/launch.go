// Package launch defines xTTY's command-line launch request and the opaque
// payload forwarded between instances by nsgo.LaunchData.
package launch

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Action selects what a launch does in an already-running xTTY.
type Action string

const (
	// ActionDefault opens a new window (the historical second-launch behavior).
	ActionDefault Action = ""
	// ActionNewTab adds a tab to the last-used window.
	ActionNewTab Action = "new-tab"
	// ActionNewWindow opens a new window.
	ActionNewWindow Action = "new-window"
)

func (a Action) valid() bool {
	switch a {
	case ActionDefault, ActionNewTab, ActionNewWindow:
		return true
	}
	return false
}

// Request is the parsed command line and its JSON payload (see Marshal and
// Unmarshal).
type Request struct {
	// Dir is an absolute, validated working directory, or "" for the default.
	Dir    string `json:"dir,omitempty"`
	Action Action `json:"action,omitempty"`
}

// Parse parses app arguments after NSGo removes its own flags. ok is false
// when the arguments ask for no custom launch behavior, so the default
// reopen path stays untouched. Directories are expanded (~) and validated
// against the launching process's cwd before the payload is handed off.
func Parse(args []string) (req Request, ok bool, err error) {
	fs := flag.NewFlagSet("xtty", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dir string
	var newTab, newWindow bool
	fs.StringVar(&dir, "working-directory", "", "open the terminal in DIR")
	fs.StringVar(&dir, "d", "", "open the terminal in DIR")
	fs.BoolVar(&newTab, "new-tab", false, "open a new tab in the last-used window")
	fs.BoolVar(&newWindow, "new-window", false, "open a new window")
	if err := fs.Parse(args); err != nil {
		return Request{}, false, err
	}
	if fs.NArg() > 0 {
		return Request{}, false, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if newTab && newWindow {
		return Request{}, false, errors.New("--new-tab and --new-window are mutually exclusive")
	}
	dirSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "d" || f.Name == "working-directory" {
			dirSet = true
		}
	})
	if dirSet && dir == "" {
		return Request{}, false, errors.New("--working-directory needs a directory")
	}
	if dir != "" {
		abs, err := resolveDir(dir)
		if err != nil {
			return Request{}, false, err
		}
		dir = abs
	}
	action := ActionDefault
	switch {
	case newTab:
		action = ActionNewTab
	case newWindow:
		action = ActionNewWindow
	}
	req = Request{Dir: dir, Action: action}
	if req.Dir == "" && req.Action == ActionDefault {
		return Request{}, false, nil
	}
	return req, true, nil
}

func resolveDir(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("working directory %q: %w", path, err)
		}
		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("working directory %q: %w", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("working directory %q: %w", path, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("working directory %q is not a directory", path)
	}
	return abs, nil
}

// Marshal encodes r as the app's launch payload.
func (r Request) Marshal() ([]byte, error) { return json.Marshal(r) }

// Unmarshal decodes a payload produced by Marshal.
func Unmarshal(data []byte) (Request, error) {
	var r Request
	if err := json.Unmarshal(data, &r); err != nil {
		return Request{}, err
	}
	if !r.Action.valid() {
		return Request{}, fmt.Errorf("unknown launch action %q", r.Action)
	}
	return r, nil
}
