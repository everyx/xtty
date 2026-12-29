package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNoRequest(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"--"}} {
		if req, ok, err := Parse(args); err != nil || ok || !req.Equal(Request{}) {
			t.Errorf("Parse(%q) = %+v, %v, %v; want no request", args, req, ok, err)
		}
	}
}

func TestParseWorkingDirectoryForms(t *testing.T) {
	dir := t.TempDir()
	req, ok, err := Parse([]string{"--working-directory", dir})
	if err != nil || !ok || req.Dir != dir || req.Action != ActionDefault {
		t.Fatalf("--working-directory = %+v, %v, %v", req, ok, err)
	}
	req, ok, err = Parse([]string{"-d", dir, "--new-tab"})
	if err != nil || !ok || req.Dir != dir || req.Action != ActionNewTab {
		t.Fatalf("-d/--new-tab = %+v, %v, %v", req, ok, err)
	}
	req, ok, err = Parse([]string{"--working-directory=" + dir, "--new-window"})
	if err != nil || !ok || req.Dir != dir || req.Action != ActionNewWindow {
		t.Fatalf("inline --working-directory/--new-window = %+v, %v, %v", req, ok, err)
	}
	req, ok, err = Parse([]string{"--new-tab"})
	if err != nil || !ok || req.Dir != "" || req.Action != ActionNewTab {
		t.Fatalf("--new-tab without dir = %+v, %v, %v", req, ok, err)
	}
}

func TestParseRelativeAndHomeDir(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "目录 with space")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	req, ok, err := Parse([]string{"-d", "目录 with space"})
	if err != nil || !ok || req.Dir != sub {
		t.Fatalf("relative dir = %+v, %v, %v; want %q", req, ok, err, sub)
	}
	t.Setenv("HOME", root)
	req, ok, err = Parse([]string{"-d", "~/目录 with space"})
	if err != nil || !ok || req.Dir != sub {
		t.Fatalf("home dir = %+v, %v, %v; want %q", req, ok, err, sub)
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing flag", []string{"--nope"}},
		{"missing dir", []string{"--working-directory"}},
		{"empty dir", []string{"--working-directory="}},
		{"nonexistent", []string{"-d", filepath.Join(dir, "missing")}},
		{"not directory", []string{"-d", file}},
		{"both actions", []string{"--new-tab", "--new-window"}},
		{"list themes", []string{"--list-themes"}},
		{"legacy list themes", []string{"-list-themes"}},
		{"list themes with launch flag", []string{"--list-themes", "--new-tab"}},
		{"extra arg", []string{dir}},
		{"extra after flags", []string{"--new-tab", dir}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Parse(tc.args); err == nil {
				t.Fatalf("Parse(%q) succeeded, want error", tc.args)
			}
		})
	}
}

func TestRequestEqual(t *testing.T) {
	base := Request{Dir: "/tmp", Action: ActionNewTab, Command: []string{"/bin/sh", "-c"}, Hold: true}
	if !base.Equal(base) {
		t.Fatal("request does not equal itself")
	}
	for _, other := range []Request{
		{Dir: "/var", Action: ActionNewTab, Command: []string{"/bin/sh", "-c"}, Hold: true},
		{Dir: "/tmp", Action: ActionNewWindow, Command: []string{"/bin/sh", "-c"}, Hold: true},
		{Dir: "/tmp", Action: ActionNewTab, Command: []string{"/bin/sh", "-c", "x"}, Hold: true},
		{Dir: "/tmp", Action: ActionNewTab, Command: []string{"/bin/sh", "-c"}, Hold: false},
		{Dir: "/tmp", Action: ActionNewTab},
	} {
		if base.Equal(other) {
			t.Errorf("%+v equals %+v, want different", base, other)
		}
	}
}

func TestPayloadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	req, ok, err := Parse([]string{"--working-directory", dir, "--new-tab"})
	if err != nil || !ok {
		t.Fatalf("Parse = %+v, %v, %v", req, ok, err)
	}
	payload, err := req.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unmarshal(payload)
	if err != nil || !got.Equal(req) {
		t.Fatalf("Unmarshal = %+v, %v; want %+v", got, err, req)
	}
	cmdReq := Request{Dir: dir, Action: ActionNewWindow, Command: []string{"/bin/sh", "-c", "exit 0"}, Hold: true}
	payload, err = cmdReq.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	got, err = Unmarshal(payload)
	if err != nil || !got.Equal(cmdReq) {
		t.Fatalf("command Unmarshal = %+v, %v; want %+v", got, err, cmdReq)
	}
	for _, data := range []string{
		`{"action":"bogus"}`,
		`{"command":[""]}`,
		`{"command":["sh","a\u0000b"]}`,
		`{"command":["sh"]}`,
	} {
		if _, err := Unmarshal([]byte(data)); err == nil {
			t.Errorf("Unmarshal(%s) succeeded, want error", data)
		}
	}
}

func TestParseLegacyFlagForms(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		args   []string
		want   Request
		wantOK bool
	}{
		{[]string{"-new-tab"}, Request{Action: ActionNewTab}, true},
		{[]string{"-new-window"}, Request{Action: ActionNewWindow}, true},
		{[]string{"-working-directory", dir, "-new-tab"}, Request{Dir: dir, Action: ActionNewTab}, true},
		{[]string{"-working-directory=" + dir}, Request{Dir: dir}, true},
		{[]string{"--d", dir}, Request{Dir: dir}, true},
		{[]string{"--d=" + dir, "-new-tab"}, Request{Dir: dir, Action: ActionNewTab}, true},
		{[]string{"-new-tab=false"}, Request{}, false},
	}
	for _, tc := range cases {
		got, ok, err := Parse(tc.args)
		if err != nil || ok != tc.wantOK || !got.Equal(tc.want) {
			t.Errorf("Parse(%q) = %+v, %v, %v; want %+v, %v", tc.args, got, ok, err, tc.want, tc.wantOK)
		}
	}
}

func TestParseCommandForms(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	absDir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want Request
	}{
		{
			name: "exec marker keeps arguments verbatim",
			args: []string{"-e", exe, "-new-tab", "--list-themes"},
			want: Request{Command: []string{exe, "-new-tab", "--list-themes"}},
		},
		{
			name: "dash marker with directory and action",
			args: []string{"-d", dir, "--new-tab", "--", exe, "--new-window"},
			want: Request{Dir: absDir, Action: ActionNewTab, Command: []string{exe, "--new-window"}},
		},
		{
			name: "hold with command",
			args: []string{"--hold", "-d", dir, "-e", exe, "arg"},
			want: Request{Dir: absDir, Command: []string{exe, "arg"}, Hold: true},
		},
		{
			name: "legacy hold flag",
			args: []string{"-hold", "--", exe},
			want: Request{Command: []string{exe}, Hold: true},
		},
		{
			name: "hold without command holds the shell",
			args: []string{"--hold"},
			want: Request{Hold: true},
		},
		{
			name: "dash marker without command keeps directory launch",
			args: []string{"-d", dir, "--"},
			want: Request{Dir: absDir},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok, err := Parse(tc.args)
			if err != nil || !ok || !got.Equal(tc.want) {
				t.Fatalf("Parse(%q) = %+v, %v, %v; want %+v, true", tc.args, got, ok, err, tc.want)
			}
		})
	}
}

func TestParseResolvesCommandPaths(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Parse([]string{"-d", dir, "-e", "./run.sh", "-x"})
	if err != nil || !ok || got.Command[0] != script || got.Command[1] != "-x" {
		t.Fatalf("relative command = %+v, %v, %v; want %q with -x", got, ok, err, script)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	got, ok, err = Parse([]string{"--", "./run.sh"})
	if err != nil || !ok || got.Command[0] != script {
		t.Fatalf("relative command without -d = %+v, %v, %v; want %q", got, ok, err, script)
	}
	if err := os.Chdir(wd); err != nil {
		t.Fatal(err)
	}

	bin := t.TempDir()
	tool := filepath.Join(bin, "xtty-tool")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	got, ok, err = Parse([]string{"-e", "xtty-tool", "arg"})
	if err != nil || !ok || got.Command[0] != tool || got.Command[1] != "arg" {
		t.Fatalf("PATH command = %+v, %v, %v; want %q with arg", got, ok, err, tool)
	}
}

func TestParseCommandErrors(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"exec without command", []string{"-e"}},
		{"exec with options only", []string{"-d", dir, "-e"}},
		{"positional before exec", []string{"htop", "-e", exe}},
		{"missing command", []string{"-e", filepath.Join(dir, "missing")}},
		{"empty command", []string{"--", ""}},
		{"nul in command", []string{"-e", exe, "a\x00b"}},
		{"list themes with command", []string{"--list-themes", "-e", exe}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Parse(tc.args); err == nil {
				t.Fatalf("Parse(%q) succeeded, want error", tc.args)
			}
		})
	}
}

func TestWantsListThemes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"--list-themes"}, true},
		{[]string{"-list-themes"}, true},
		{[]string{"--list-themes=true"}, true},
		{[]string{"--list-themes=1"}, true},
		{[]string{"--list-themes=false"}, false},
		{[]string{"-list-themes=false"}, false},
		{[]string{"--list-themes=maybe"}, true},
		{[]string{"--new-tab", "--list-themes"}, true},
		{[]string{"--working-directory", "--list-themes"}, false},
		{[]string{"-working-directory", "--list-themes"}, false},
		{[]string{"--d", "--list-themes"}, false},
		{[]string{"-d", "--list-themes"}, false},
		{[]string{"--", "--list-themes"}, false},
		{[]string{"--list-themes", "--", "x"}, true},
		{[]string{"-e", "echo", "--list-themes"}, false},
		{[]string{"--list-themes", "-e", "echo"}, true},
	} {
		if got := wantsListThemes(tc.args); got != tc.want {
			t.Errorf("wantsListThemes(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestParseListThemesFalseIsNotALaunchRequest(t *testing.T) {
	if req, ok, err := Parse([]string{"--list-themes=false", "--new-tab"}); err != nil || !ok || req.Action != ActionNewTab {
		t.Fatalf("--list-themes=false --new-tab = %+v, %v, %v", req, ok, err)
	}
	for _, args := range [][]string{{"--list-themes=false"}, {"-list-themes=false"}} {
		if req, ok, err := Parse(args); err != nil || ok || !req.Equal(Request{}) {
			t.Errorf("Parse(%q) = %+v, %v, %v; want no launch request", args, req, ok, err)
		}
	}
}

func TestParseHomeDirForms(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub dir")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// A backslash after the first separator is a literal character on
	// Linux, so this is one entry named `sub\dir` in the home directory.
	literal := filepath.Join(root, `sub\dir`)
	if err := os.Mkdir(literal, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	for _, tc := range []struct{ in, want string }{
		{"~", root},
		{"~/sub dir", sub},
		{`~\sub dir`, sub},
		{`~/sub\dir`, literal},
		{`~\sub\dir`, literal},
		{`~\/sub dir`, sub},
	} {
		req, ok, err := Parse([]string{"-d", tc.in})
		if err != nil || !ok || req.Dir != tc.want {
			t.Errorf("Parse(-d %q) = %+v, %v, %v; want dir %q", tc.in, req, ok, err, tc.want)
		}
	}
}
