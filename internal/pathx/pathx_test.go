package pathx

import (
	"path/filepath"
	"testing"
)

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct{ in, want string }{
		{"~", home},
		{"~/", home},
		{`~\`, home},
		{"~/sub/dir", filepath.Join(home, "sub", "dir")},
		{`~\sub dir`, filepath.Join(home, "sub dir")},
		// Only the separator right after "~" is special: a backslash
		// later in the path is an ordinary character on Linux, so it
		// stays inside a single path element.
		{`~\sub\dir`, filepath.Join(home, `sub\dir`)},
		{`~/sub\dir`, filepath.Join(home, `sub\dir`)},
		{`~\/sub`, filepath.Join(home, "sub")},
		{"~user", "~user"},
		{"~user/sub", "~user/sub"},
		{"a/~/b", "a/~/b"},
		{"/tmp/~", "/tmp/~"},
		{"relative/path", "relative/path"},
		{"", ""},
	} {
		got, err := ExpandHome(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ExpandHome(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}
