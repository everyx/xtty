package launch

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"xtty/internal/config"
)

func TestCommandFlags(t *testing.T) {
	root, f := newCommand()
	for _, tc := range []struct {
		name, shorthand, usage string
	}{
		{flagWorkingDirectory, "d", usageWorkingDirectory},
		{flagNewTab, "", usageNewTab},
		{flagNewWindow, "", usageNewWindow},
		{flagHold, "", usageHold},
		{flagListThemes, "", usageListThemes},
	} {
		fl := root.Flags().Lookup(tc.name)
		if fl == nil {
			t.Fatalf("flag %q is not registered", tc.name)
		}
		if fl.Shorthand != tc.shorthand {
			t.Errorf("flag %q shorthand = %q, want %q", tc.name, fl.Shorthand, tc.shorthand)
		}
		if fl.Usage != tc.usage {
			t.Errorf("flag %q usage = %q, want %q", tc.name, fl.Usage, tc.usage)
		}
	}
	if cmd, _, err := root.Find([]string{"completion"}); err != nil || cmd.Name() != "completion" {
		t.Fatalf("completion subcommand: %v, %v", cmd, err)
	}

	dir := t.TempDir()
	if err := root.ParseFlags([]string{"-d", dir, "--new-tab"}); err != nil {
		t.Fatal(err)
	}
	if f.dir != dir || !f.newTab || f.newWindow || f.hold || f.listThemes {
		t.Fatalf("parsed flags = %+v, want dir %q and --new-tab", f, dir)
	}
	root2, f2 := newCommand()
	if err := root2.ParseFlags([]string{"--list-themes"}); err != nil || !f2.listThemes {
		t.Fatalf("--list-themes parse = %+v, %v", f2, err)
	}
	root3, f3 := newCommand()
	if err := root3.ParseFlags([]string{"--hold"}); err != nil || !f3.hold {
		t.Fatalf("--hold parse = %+v, %v", f3, err)
	}
}

func TestCompletionScripts(t *testing.T) {
	markers := map[string][]string{
		"bash": {"__start_xtty", "__complete"},
		"zsh":  {"#compdef xtty", "__complete"},
		"fish": {"complete -c xtty", "__complete"},
	}
	for _, shell := range completionShells {
		script, err := Completion(shell)
		if err != nil {
			t.Fatalf("Completion(%q): %v", shell, err)
		}
		if strings.TrimSpace(script) == "" {
			t.Fatalf("Completion(%q) returned empty script", shell)
		}
		for _, want := range markers[shell] {
			if !strings.Contains(script, want) {
				t.Errorf("%s script missing %q", shell, want)
			}
		}
		if shell == "zsh" && !strings.HasPrefix(script, "#compdef xtty\n") {
			t.Errorf("zsh script must start with #compdef xtty")
		}
	}
	for _, shell := range []string{"", "powershell", "Bash"} {
		if _, err := Completion(shell); err == nil {
			t.Errorf("Completion(%q) succeeded, want error", shell)
		}
	}
}

func TestHandleCLI(t *testing.T) {
	bash, err := Completion("bash")
	if err != nil {
		t.Fatal(err)
	}
	check := func(args []string, handled bool, wantOut string, wantErr bool) {
		t.Helper()
		var out, errOut bytes.Buffer
		gotHandled, err := HandleCLI(args, &out, &errOut)
		if gotHandled != handled {
			t.Errorf("HandleCLI(%q) handled = %v, want %v", args, gotHandled, handled)
		}
		if (err != nil) != wantErr {
			t.Errorf("HandleCLI(%q) err = %v, wantErr %v", args, err, wantErr)
		}
		if out.String() != wantOut {
			t.Errorf("HandleCLI(%q) stdout = %q, want %q", args, out.String(), wantOut)
		}
	}
	check(nil, false, "", false)
	check([]string{}, false, "", false)
	check([]string{"--new-tab"}, false, "", false)
	check([]string{"--hold"}, false, "", false)
	check([]string{"-e", "true", "--help"}, false, "", false)
	check([]string{"-e", "true", "--list-themes"}, false, "", false)
	check([]string{"--list-themes", "-e", "true"}, true, "", true)
	var helpOut, helpErr bytes.Buffer
	if handled, err := HandleCLI([]string{"--help", "-e", "true"}, &helpOut, &helpErr); !handled || err != nil || helpOut.Len() == 0 {
		t.Errorf("HandleCLI(--help -e) handled=%v err=%v stdout=%q", handled, err, helpOut.String())
	}
	check([]string{"completion"}, true, "", true)
	check([]string{"completion", "nope"}, true, "", true)
	check([]string{"completion", "bash", "extra"}, true, "", true)
	check([]string{"completion", "bash"}, true, bash, false)
	for _, args := range [][]string{
		{"--help"}, {"-h"}, {"help"},
		{"--new-tab", "--help"}, {"-d", t.TempDir(), "--help"}, {"-new-tab", "--help"},
		{"--list-themes", "--help"},
	} {
		var out, errOut bytes.Buffer
		handled, err := HandleCLI(args, &out, &errOut)
		if !handled || err != nil || out.Len() == 0 {
			t.Errorf("HandleCLI(%q) handled=%v err=%v stdout=%q", args, handled, err, out.String())
		}
	}

	gotHandled, err := HandleCLI([]string{"completion", "bash"}, errWriter{}, errWriter{})
	if !gotHandled || err == nil {
		t.Fatalf("writer error: handled=%v err=%v, want handled with error", gotHandled, err)
	}
}

func TestHandleCLIListThemes(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	for _, path := range []string{
		filepath.Join(xdg, config.AppID, "themes", "My Test Theme"),
		filepath.Join(xdg, "ghostty", "themes", "Ghostty Theme"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("background = #102030\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(args []string, wantHandled bool, wantErr bool) string {
		t.Helper()
		var out, errOut bytes.Buffer
		handled, err := HandleCLI(args, &out, &errOut)
		if handled != wantHandled || (err != nil) != wantErr {
			t.Errorf("HandleCLI(%q) handled=%v err=%v, want handled=%v err=%v", args, handled, err, wantHandled, wantErr)
		}
		if errOut.Len() != 0 {
			t.Errorf("HandleCLI(%q) wrote stderr %q", args, errOut.String())
		}
		return out.String()
	}
	for _, args := range [][]string{{"--list-themes"}, {"-list-themes"}, {"--list-themes=true"}, {"-list-themes=true"}} {
		out := check(args, true, false)
		if !strings.HasSuffix(out, "\n") {
			t.Errorf("HandleCLI(%q) output does not end in newline", args)
		}
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		for _, want := range []string{"Dracula", "Catppuccin Mocha", "My Test Theme", "Ghostty Theme"} {
			if !contains(lines, want) {
				t.Errorf("HandleCLI(%q) output missing %q", args, want)
			}
		}
		for _, line := range lines {
			if line == "" || strings.Contains(line, "\t") {
				t.Errorf("HandleCLI(%q) output has malformed line %q", args, line)
			}
		}
	}
	for _, args := range [][]string{
		{"--list-themes", "--new-tab"},
		{"--list-themes", "--new-window"},
		{"--list-themes", "--hold"},
		{"--list-themes", "-d", t.TempDir()},
		{"--list-themes", "-e", "true"},
		{"--list-themes", "--"},
		{"--list-themes", "--hold=false"},
		{"--list-themes", "extra"},
		{"--list-themes=maybe"},
		{"-list-themes=maybe"},
	} {
		if out := check(args, true, true); out != "" {
			t.Errorf("HandleCLI(%q) wrote stdout %q on error", args, out)
		}
	}
	for _, args := range [][]string{
		{"--list-themes=false"},
		{"-list-themes=false"},
		{"--list-themes=false", "--new-tab"},
		{"-list-themes=false", "--new-tab"},
		{"--d", "--list-themes"},
		{"-working-directory", "--list-themes"},
	} {
		if out := check(args, false, false); out != "" {
			t.Errorf("HandleCLI(%q) wrote stdout %q", args, out)
		}
	}
	// The list propagates write errors like the completion commands.
	var errOut bytes.Buffer
	if handled, err := HandleCLI([]string{"--list-themes"}, errWriter{}, &errOut); !handled || err == nil {
		t.Fatalf("writer error: handled=%v err=%v, want handled with error", handled, err)
	}
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func shellPath(t *testing.T, shell, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), shell+"-completion")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCompletionShellSyntax(t *testing.T) {
	tests := []struct {
		shell string
		args  func(path string) []string
	}{
		{"bash", func(path string) []string { return []string{"--noprofile", "--norc", "-n", path} }},
		{"zsh", func(path string) []string { return []string{"-fn", path} }},
		{"fish", func(path string) []string { return []string{"--no-config", "-n", path} }},
	}
	for _, tc := range tests {
		bin, err := exec.LookPath(tc.shell)
		if err != nil {
			t.Logf("skipping %s syntax check: %s not installed", tc.shell, tc.shell)
			continue
		}
		script, err := Completion(tc.shell)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, tc.args(shellPath(t, tc.shell, script))...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s syntax check: %v\n%s", tc.shell, err, out)
		}
	}
}

type completionResult struct {
	items     []string
	directive cobra.ShellCompDirective
}

func runComplete(t *testing.T, args ...string) completionResult {
	t.Helper()
	var out, errOut bytes.Buffer
	cmdArgs := append([]string{cobra.ShellCompNoDescRequestCmd}, args...)
	handled, err := HandleCLI(cmdArgs, &out, &errOut)
	if !handled || err != nil {
		t.Fatalf("__complete %q: handled=%v err=%v stderr=%q", args, handled, err, errOut.String())
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[len(lines)-1], ":") {
		t.Fatalf("__complete %q output lacks directive: %q", args, out.String())
	}
	directive, err := strconv.Atoi(strings.TrimPrefix(lines[len(lines)-1], ":"))
	if err != nil {
		t.Fatalf("__complete %q directive %q: %v", args, lines[len(lines)-1], err)
	}
	return completionResult{items: lines[:len(lines)-1], directive: cobra.ShellCompDirective(directive)}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestDynamicCompletion(t *testing.T) {
	// Root: subcommand completion, no file completion.
	root := runComplete(t, "")
	if !contains(root.items, "completion") {
		t.Errorf("root completions = %q, want completion subcommand", root.items)
	}
	if root.directive&cobra.ShellCompDirectiveNoFileComp == 0 {
		t.Errorf("root directive = %v, want NoFileComp", root.directive)
	}

	// Every root flag is exposed to completion.
	flags := runComplete(t, "-")
	for _, want := range []string{"-d", "--working-directory", "--new-tab", "--new-window", "--hold", "--list-themes"} {
		if !contains(flags.items, want) {
			t.Errorf("flag completion = %q, missing %q", flags.items, want)
		}
	}

	// The completion subcommand completes its shell argument.
	shells := runComplete(t, "completion", "")
	for _, want := range completionShells {
		if !contains(shells.items, want) {
			t.Errorf("completion shell completions = %q, missing %q", shells.items, want)
		}
	}
	if shells.directive&cobra.ShellCompDirectiveNoFileComp == 0 {
		t.Errorf("completion directive = %v, want NoFileComp", shells.directive)
	}

	// --working-directory and -d complete directories only.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "dir with space"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "tree", "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "home", "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("plain", filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	t.Setenv("HOME", filepath.Join(dir, "home"))
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	// ~/su must use HOME set above.
	resHome := runComplete(t, "--working-directory", "~/su")
	if len(resHome.items) != 1 || resHome.items[0] != "~/subdir/" {
		t.Errorf("home completion = %q, want [~/subdir/]", resHome.items)
	}
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--working-directory", ""}, []string{"dir with space/", "home/", "link/", "plain/", "tree/"}},
		{[]string{"-d", "d"}, []string{"dir with space/"}},
		{[]string{"--working-directory=di"}, []string{"dir with space/"}},
		{[]string{"--working-directory=" + filepath.Join(dir, "pl")}, []string{filepath.Join(dir, "plain") + "/"}},
		{[]string{"--working-directory", "~"}, []string{"~/"}},
		{[]string{"--working-directory", "."}, []string{".hidden/"}},
		{[]string{"--working-directory", "tree/i"}, []string{"tree/inner/"}},
		{[]string{"--working-directory", "tree/"}, []string{"tree/inner/"}},
		{[]string{"--working-directory", "li"}, []string{"link/"}},
		{[]string{"--working-directory", "missing/"}, nil},
	} {
		res := runComplete(t, tc.args...)
		if res.directive&cobra.ShellCompDirectiveNoFileComp == 0 || res.directive&cobra.ShellCompDirectiveNoSpace == 0 {
			t.Errorf("%q directive = %v, want NoFileComp|NoSpace", tc.args, res.directive)
		}
		if len(res.items) != len(tc.want) {
			t.Errorf("%q completions = %q, want %q", tc.args, res.items, tc.want)
		}
		for _, want := range tc.want {
			if !contains(res.items, want) {
				t.Errorf("%q completions = %q, missing %q", tc.args, res.items, want)
			}
		}
	}
}

// --list-themes reads themes from config.AppConfigDir()/themes only; a
// theme under the pre-app-id directory is neither listed nor copied.
func TestHandleCLIListThemesUsesAppConfigDir(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", t.TempDir())
	writeListTheme := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("background = #102030\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeListTheme(filepath.Join(xdg, config.AppID, "themes", "AppConfig Theme"))
	writeListTheme(filepath.Join(xdg, "xtty", "themes", "Old Path Theme"))
	var out, errOut bytes.Buffer
	handled, err := HandleCLI([]string{"--list-themes"}, &out, &errOut)
	if !handled || err != nil {
		t.Fatalf("HandleCLI(--list-themes) handled=%v err=%v stderr=%q", handled, err, errOut.String())
	}
	if !strings.Contains(out.String(), "AppConfig Theme\n") {
		t.Errorf("--list-themes output missing theme from AppConfigDir:\n%s", out.String())
	}
	if strings.Contains(out.String(), "Old Path Theme") {
		t.Errorf("--list-themes output includes theme from the pre-app-id dir:\n%s", out.String())
	}
	copied := filepath.Join(config.AppConfigDir(), "themes", "Old Path Theme")
	if _, err := os.Stat(copied); !os.IsNotExist(err) {
		t.Errorf("--list-themes copied a pre-app-id theme to %q (stat err = %v)", copied, err)
	}
}

func TestDynamicCompletionHomeBackslash(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(filepath.Join(home, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A backslash later in the path is a literal character (matching
	// pathx.ExpandHome), so this is one entry named `lit\eral`.
	if err := os.MkdirAll(filepath.Join(home, `lit\eral`), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	res := runComplete(t, "--working-directory", `~\su`)
	if len(res.items) != 1 || res.items[0] != `~\subdir/` {
		t.Errorf(`~\su completion = %q, want [~\subdir/]`, res.items)
	}
	for _, tc := range []struct{ in, want string }{
		{`~\/su`, `~\/subdir/`},
		{`~/lit\e`, `~/lit\eral/`},
		{`~\lit\e`, `~\lit\eral/`},
	} {
		res := runComplete(t, "--working-directory", tc.in)
		if len(res.items) != 1 || res.items[0] != tc.want {
			t.Errorf("%q completion = %q, want [%q]", tc.in, res.items, tc.want)
		}
	}
	res = runComplete(t, "--working-directory", "~")
	if len(res.items) != 1 || res.items[0] != "~/" {
		t.Errorf("~ completion = %q, want [~/]", res.items)
	}
}
