package terminal

import (
	"path/filepath"
	"testing"
)

// TestShellName checks a tab's last fallback name: the program's base name,
// or "shell" for the login shell the system picks.
func TestShellName(t *testing.T) {
	for _, c := range []struct {
		shell []string
		want  string
	}{
		{nil, "shell"},
		{[]string{""}, "shell"},
		{[]string{"/bin/bash"}, "bash"},
		{[]string{"/usr/bin/fish", "-l"}, "fish"},
	} {
		if got := ShellName(c.shell); got != c.want {
			t.Errorf("ShellName(%q) = %q, want %q", c.shell, got, c.want)
		}
	}
}

// TestInitialDir checks a terminal opens in the directory it is given, or the
// home directory when it is empty.
func TestInitialDir(t *testing.T) {
	if got := InitialDir("/tmp/project"); got != "/tmp/project" {
		t.Errorf("InitialDir(/tmp/project) = %q", got)
	}
	if got := InitialDir(""); got == "" || !filepath.IsAbs(got) {
		t.Errorf("InitialDir(\"\") = %q, want a home directory", got)
	}
}

// TestNewKey checks panel names are unique and ordered.
func TestNewKey(t *testing.T) {
	m := NewManager()
	if a, b := m.NewKey(), m.NewKey(); a != "term-1" || b != "term-2" {
		t.Fatalf("NewKey = %q, %q, want term-1, term-2", a, b)
	}
	if _, ok := m.Get("term-1"); ok {
		t.Fatal("Get found a session that was never started")
	}
}
