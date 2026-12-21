// Package launch defines xTTY's command-line launch request and the opaque
// payload forwarded between instances by nsgo.LaunchData.
package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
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
	root, f := newCommand()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	if err := root.ParseFlags(normalizeLegacyFlags(args)); err != nil {
		return Request{}, false, err
	}
	if root.Flags().NArg() > 0 {
		return Request{}, false, fmt.Errorf("unexpected argument %q", root.Flags().Arg(0))
	}
	if f.listThemes {
		return Request{}, false, errors.New("--list-themes must be used without launch options")
	}
	if f.newTab && f.newWindow {
		return Request{}, false, errors.New("--new-tab and --new-window are mutually exclusive")
	}
	if root.Flags().Changed(flagWorkingDirectory) && f.dir == "" {
		return Request{}, false, errors.New("--working-directory needs a directory")
	}
	dir := f.dir
	if dir != "" {
		abs, err := resolveDir(dir)
		if err != nil {
			return Request{}, false, err
		}
		dir = abs
	}
	action := ActionDefault
	switch {
	case f.newTab:
		action = ActionNewTab
	case f.newWindow:
		action = ActionNewWindow
	}
	req = Request{Dir: dir, Action: action}
	if req.Dir == "" && req.Action == ActionDefault {
		return Request{}, false, nil
	}
	return req, true, nil
}

// normalizeLegacyFlags keeps the stdlib flag forms that pflag does not
// accept: single-dash long flags and --d for the -d shorthand. Each rewrite
// skips the value of a separate-argument flag so a directory literally named
// like a flag is not changed.
func normalizeLegacyFlags(args []string) []string {
	out := append([]string(nil), args...)
	for i := 0; i < len(out); i++ {
		arg := out[i]
		if arg == "--" {
			break
		}
		switch {
		case arg == "-d" || arg == "--working-directory" || arg == "-working-directory" || arg == "--d":
			if arg == "-working-directory" {
				out[i] = "--working-directory"
			} else if arg == "--d" {
				out[i] = "-d"
			}
			if i+1 < len(out) {
				i++
			}
		case arg == "-new-tab":
			out[i] = "--new-tab"
		case arg == "-new-window":
			out[i] = "--new-window"
		case arg == "-list-themes":
			out[i] = "--list-themes"
		case strings.HasPrefix(arg, "-working-directory="):
			out[i] = "--" + arg[1:]
		case strings.HasPrefix(arg, "-new-tab="):
			out[i] = "--" + arg[1:]
		case strings.HasPrefix(arg, "-new-window="):
			out[i] = "--" + arg[1:]
		case strings.HasPrefix(arg, "-list-themes="):
			out[i] = "--" + arg[1:]
		case strings.HasPrefix(arg, "--d="):
			out[i] = "--working-directory=" + strings.TrimPrefix(arg, "--d=")
		}
	}
	return out
}

// wantsHelp reports whether a help flag appears as an option (not as a value
// of -d/--working-directory and not after --), so help works before nsgo.Run
// even when flags precede it.
func wantsHelp(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return false
		}
		switch arg {
		case "-h", "--help":
			return true
		case "-d", "--working-directory", "-working-directory", "--d":
			if i+1 < len(args) {
				i++
			}
		}
	}
	return false
}

// wantsListThemes reports whether args ask for the theme list, respecting
// the end-of-flags marker and the value of -d/--working-directory. A false
// value lets normal launch behavior continue; an invalid bool is handled by
// Cobra so it reports the flag error.
func wantsListThemes(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return false
		}
		switch arg {
		case "-d", "--working-directory", "-working-directory", "--d":
			if i+1 < len(args) {
				i++
			}
			continue
		}
		switch {
		case arg == "--list-themes" || arg == "-list-themes":
			return true
		case strings.HasPrefix(arg, "--list-themes=") || strings.HasPrefix(arg, "-list-themes="):
			value := arg[strings.IndexByte(arg, '=')+1:]
			on, err := strconv.ParseBool(value)
			if err != nil || on {
				return true
			}
		}
	}
	return false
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
