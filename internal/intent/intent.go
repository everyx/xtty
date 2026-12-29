// Package intent implements the freedesktop Terminal Intent D-Bus interface
// (org.freedesktop.Terminal1): it validates LaunchCommand requests, resolves
// their commands and working directories, and exports the service beside
// org.freedesktop.Application for D-Bus activation.
package intent

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"

	"xtty/internal/config"
)

const (
	maxDesktopEntrySize = 1 << 20
	shellExecutable     = "/bin/sh"

	// BusName is xTTY's application ID and the session bus name it owns.
	BusName = config.AppID
	// TerminalInterface is the Terminal Intent interface.
	TerminalInterface = "org.freedesktop.Terminal1"
	// ApplicationInterface is the desktop activation interface.
	ApplicationInterface = "org.freedesktop.Application"
)

// ObjectPath is the D-Bus object path for BusName, shared by both interfaces.
var ObjectPath = dbus.ObjectPath("/" + strings.ReplaceAll(BusName, ".", "/"))

// Command is one validated terminal command. Argv is the argv to execute
// (an absolute program path, or an env --argv0 wrapper preserving the
// caller's argv[0]), or nil to start the configured shell. Env holds
// KEY=value overrides and Dir is an absolute, existing directory.
type Command struct {
	Argv []string
	Env  []string
	Dir  string
}

// Request is a validated Terminal Intent LaunchCommand request.
type Request struct {
	Commands []Command
	KeepOpen bool
}

type desktopEntry struct {
	Name string
	Type string
	Path string
}

func invalidArgs(format string, args ...interface{}) *dbus.Error {
	return &dbus.Error{Name: "org.freedesktop.DBus.Error.InvalidArgs", Body: []interface{}{fmt.Sprintf(format, args...)}}
}

// decodeLaunch converts the D-Bus LaunchCommand arguments into a validated
// request. Unknown options are ignored; invalid top-level arguments fail the
// whole call. Invalid commands are reported in failures while valid siblings
// stay in the returned request so the caller can launch them and report the
// errors.
func decodeLaunch(commands []map[string]dbus.Variant, desktopEntryBytes []byte, options map[string]dbus.Variant) (Request, []string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Request{}, []string{fmt.Sprintf("cannot determine home directory: %v", err)}
	}
	entry, derr := readDesktopEntry(byteString(desktopEntryBytes), home)
	if derr != nil {
		return Request{}, []string{fmt.Sprintf("desktop_entry: %v", derr)}
	}
	keepOpen := false
	if v, ok := options["keep-terminal-open"]; ok {
		b, ok := v.Value().(bool)
		if !ok {
			return Request{}, []string{"option keep-terminal-open must be a boolean"}
		}
		keepOpen = b
	}
	if len(commands) == 0 {
		commands = []map[string]dbus.Variant{{}}
	}
	out := make([]Command, 0, len(commands))
	var failures []string
	for i, fields := range commands {
		cmd, err := decodeCommand(fields, home, entry)
		if err != nil {
			failures = append(failures, fmt.Sprintf("command %d: %v", i+1, err))
			continue
		}
		out = append(out, cmd)
	}
	return Request{Commands: out, KeepOpen: keepOpen}, failures
}

func decodeCommand(fields map[string]dbus.Variant, home string, entry desktopEntry) (Command, error) {
	var env []string
	if v, ok := fields["env"]; ok {
		raw, ok := v.Value().([][]byte)
		if !ok {
			return Command{}, fmt.Errorf("env must be aay")
		}
		for i, b := range raw {
			kv := byteString(b)
			key, _, found := strings.Cut(kv, "=")
			if !found || key == "" {
				return Command{}, fmt.Errorf("env entry %d is not KEY=value", i+1)
			}
			env = append(env, kv)
		}
	}
	dir := ""
	if v, ok := fields["working_directory"]; ok {
		raw, ok := v.Value().([]byte)
		if !ok {
			return Command{}, fmt.Errorf("working_directory must be ay")
		}
		dir = byteString(raw)
	}
	if dir == "" {
		dir = entry.Path
	} else if !filepath.IsAbs(dir) {
		dir = filepath.Join(home, dir)
	}
	if dir == "" {
		dir = home
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil {
		return Command{}, fmt.Errorf("working directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return Command{}, fmt.Errorf("working directory %q is not a directory", dir)
	}

	var argv []string
	if v, ok := fields["exec"]; ok {
		raw, ok := v.Value().([][]byte)
		if !ok {
			return Command{}, fmt.Errorf("exec must be aay")
		}
		argv = make([]string, len(raw))
		for i, b := range raw {
			argv[i] = byteString(b)
		}
		if len(argv) > 0 && argv[0] == "" {
			return Command{}, fmt.Errorf("exec argv[0] is empty")
		}
	}
	var command []string
	if len(argv) > 0 {
		resolved, err := resolveExecutable(argv, dir, env)
		if err != nil {
			return Command{}, err
		}
		if argv[0] == resolved {
			command = append([]string(nil), argv...)
		} else if strings.HasPrefix(argv[0], "-") {
			// A leading dash would be parsed as a shell exec option by the
			// wrapper below; run the resolved path directly for this edge.
			command = append([]string{resolved}, argv[1:]...)
		} else {
			// NSGo's terminal API takes only an argv slice and resolves its
			// first element as the program, so a resolved path would replace
			// the caller's argv[0]. A POSIX shell exec restores the original
			// argv[0] while resolving against the same PATH and cwd.
			if !isExecutable(shellExecutable) {
				return Command{}, fmt.Errorf("%s is not executable", shellExecutable)
			}
			command = append([]string{shellExecutable, "-c", `exec "$0" "$@"`, argv[0]}, argv[1:]...)
		}
	}
	return Command{Argv: command, Env: env, Dir: dir}, nil
}

func byteString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return string(b[:i])
	}
	return string(b)
}

func readDesktopEntry(path, home string) (desktopEntry, error) {
	if path == "" {
		return desktopEntry{}, nil
	}
	if !filepath.IsAbs(path) {
		return desktopEntry{}, fmt.Errorf("%q is not an absolute path", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return desktopEntry{}, err
	}
	if !info.Mode().IsRegular() {
		return desktopEntry{}, fmt.Errorf("%q is not a regular file", path)
	}
	if info.Size() > maxDesktopEntrySize {
		return desktopEntry{}, fmt.Errorf("%q is too large", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return desktopEntry{}, err
	}
	defer f.Close()
	if finfo, err := f.Stat(); err != nil {
		return desktopEntry{}, err
	} else if !finfo.Mode().IsRegular() || finfo.Size() > maxDesktopEntrySize {
		return desktopEntry{}, fmt.Errorf("%q is not a bounded regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxDesktopEntrySize+1))
	if err != nil {
		return desktopEntry{}, err
	}
	if len(data) > maxDesktopEntrySize {
		return desktopEntry{}, fmt.Errorf("%q is too large", path)
	}
	var entry desktopEntry
	inGroup := false
	found := false
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inGroup = trimmed == "[Desktop Entry]"
			if inGroup {
				found = true
			}
			continue
		}
		if !inGroup {
			continue
		}
		key, value, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = desktopUnescape(strings.TrimSpace(value))
		switch key {
		case "Name":
			if entry.Name == "" {
				entry.Name = value
			}
		case "Type":
			if entry.Type == "" {
				entry.Type = value
			}
		case "Path":
			if entry.Path == "" {
				entry.Path = value
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return desktopEntry{}, err
	}
	if !found || entry.Name == "" || entry.Type != "Application" {
		return desktopEntry{}, fmt.Errorf("%q is not a valid application Desktop Entry", path)
	}
	if entry.Path != "" && !filepath.IsAbs(entry.Path) {
		entry.Path = filepath.Join(home, entry.Path)
	}
	return entry, nil
}

func desktopUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 's':
			b.WriteByte(' ')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '\\':
			b.WriteByte('\\')
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func resolveExecutable(argv []string, dir string, env []string) (string, error) {
	name := argv[0]
	if strings.ContainsRune(name, '/') {
		if !filepath.IsAbs(name) {
			name = filepath.Join(dir, name)
		}
		name = filepath.Clean(name)
		if !isExecutable(name) {
			return "", fmt.Errorf("exec %q is not executable", argv[0])
		}
		return filepath.Abs(name)
	}
	pathEnv, hasPath := lookupEnv(mergeEnv(os.Environ(), env), "PATH")
	if !hasPath {
		pathEnv = "/bin:/usr/bin"
	}
	searches := filepath.SplitList(pathEnv)
	if pathEnv == "" {
		searches = []string{"."}
	}
	for _, search := range searches {
		if search == "" {
			search = "."
		}
		if !filepath.IsAbs(search) {
			search = filepath.Join(dir, search)
		}
		candidate := filepath.Join(search, name)
		if isExecutable(candidate) {
			abs, err := filepath.Abs(candidate)
			if err != nil {
				return "", fmt.Errorf("exec %q: %w", name, err)
			}
			return abs, nil
		}
	}
	return "", fmt.Errorf("exec %q not found in PATH", name)
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

func mergeEnv(base, delta []string) []string {
	out := append([]string(nil), base...)
	for _, kv := range delta {
		key, _, _ := strings.Cut(kv, "=")
		found := false
		for i, e := range out {
			k, _, _ := strings.Cut(e, "=")
			if k == key {
				out[i] = kv
				found = true
				break
			}
		}
		if !found {
			out = append(out, kv)
		}
	}
	return out
}

func lookupEnv(env []string, key string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		k, v, ok := strings.Cut(env[i], "=")
		if ok && k == key {
			return v, true
		}
	}
	return "", false
}
