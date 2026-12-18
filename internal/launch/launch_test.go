package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNoRequest(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"--"}} {
		if req, ok, err := Parse(args); err != nil || ok || req != (Request{}) {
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
	if err != nil || got != req {
		t.Fatalf("Unmarshal = %+v, %v; want %+v", got, err, req)
	}
	if _, err := Unmarshal([]byte(`{"action":"bogus"}`)); err == nil {
		t.Fatal("Unmarshal accepted unknown action")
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
		if err != nil || ok != tc.wantOK || got != tc.want {
			t.Errorf("Parse(%q) = %+v, %v, %v; want %+v, %v", tc.args, got, ok, err, tc.want, tc.wantOK)
		}
	}
}
