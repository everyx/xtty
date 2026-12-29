// Package pathx is xTTY's one shared "~" expansion helper: every place
// that needs to expand a leading "~" goes through here instead of
// reimplementing the expansion rules per call site. Places that only need
// the home directory itself use os.UserHomeDir directly. NSGo v0.8.0 has
// no generic "~" expansion API, so this is xTTY's own.
package pathx

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandHome expands a leading "~" in path to the home directory. "~" alone
// becomes the home directory; "~/rest" and "~\rest" become the home
// directory joined with rest. Only that first separator after "~" is
// special: backslashes elsewhere in rest are ordinary characters (so on
// Linux "~/sub\dir" names a single entry "sub\dir" in the home directory,
// not "sub/dir"), because paths are joined with filepath.Join without
// rewriting the rest. "~user", "a/~/b" and every other path are returned
// unchanged. An error is returned only when expansion is needed but the
// home directory cannot be determined.
func ExpandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}
