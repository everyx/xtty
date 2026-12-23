package intent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func ay(s string) []byte { return append([]byte(s), 0) }

func aay(args ...string) [][]byte {
	out := make([][]byte, len(args))
	for i, arg := range args {
		out[i] = ay(arg)
	}
	return out
}

func makeExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeLaunchShell(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	req, failures := decodeLaunch(nil, nil, map[string]dbus.Variant{
		"keep-terminal-open": dbus.MakeVariant(true),
		"unknown-option":     dbus.MakeVariant("ignored"),
	})
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	want := Request{Commands: []Command{{Dir: home}}, KeepOpen: true}
	if !reflect.DeepEqual(req, want) {
		t.Fatalf("decodeLaunch = %+v, want %+v", req, want)
	}
}

func TestDecodeLaunchCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sub := filepath.Join(home, "project")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(sub, "run.sh")
	makeExecutable(t, script)
	commands := []map[string]dbus.Variant{{
		"exec":              dbus.MakeVariant(aay("./run.sh", "--flag", "arg")),
		"env":               dbus.MakeVariant(aay("FOO=bar", "TERM=vt100")),
		"working_directory": dbus.MakeVariant(ay("project")),
	}}
	req, failures := decodeLaunch(commands, nil, map[string]dbus.Variant{})
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	if len(req.Commands) != 1 {
		t.Fatalf("commands = %+v, want 1", req.Commands)
	}
	got := req.Commands[0]
	if !reflect.DeepEqual(got.Argv, []string{"/bin/sh", "-c", `exec "$0" "$@"`, "./run.sh", "--flag", "arg"}) {
		t.Errorf("argv = %q, want shell wrapper preserving ./run.sh", got.Argv)
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Env, []string{"FOO=bar", "TERM=vt100"}) {
		t.Errorf("env = %q, want [FOO=bar TERM=vt100]", got.Env)
	}
	if got.Dir != sub {
		t.Errorf("dir = %q, want %q", got.Dir, sub)
	}
}

func TestDecodeLaunchResolvesBareNameFromRequestPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := t.TempDir()
	tool := filepath.Join(bin, "xtty-intent-tool")
	makeExecutable(t, tool)
	commands := []map[string]dbus.Variant{{
		"exec": dbus.MakeVariant(aay("xtty-intent-tool", "x")),
		"env":  dbus.MakeVariant(aay("PATH=" + bin)),
	}}
	req, failures := decodeLaunch(commands, nil, nil)
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	got := req.Commands[0]
	if !reflect.DeepEqual(got.Argv, []string{"/bin/sh", "-c", `exec "$0" "$@"`, "xtty-intent-tool", "x"}) {
		t.Errorf("argv = %q, want shell wrapper preserving xtty-intent-tool", got.Argv)
	}
	if got.Dir != home {
		t.Errorf("dir = %q, want home %q", got.Dir, home)
	}
}

func TestDecodeLaunchDesktopEntryPathFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := filepath.Join(home, "work")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	entryPath := filepath.Join(t.TempDir(), "editor.desktop")
	if err := os.WriteFile(entryPath, []byte("[Desktop Entry]\nType=Application\nName=Editor\nPath=work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req, failures := decodeLaunch([]map[string]dbus.Variant{{}}, ay(entryPath), nil)
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	if len(req.Commands) != 1 || req.Commands[0].Argv != nil || req.Commands[0].Dir != project {
		t.Fatalf("commands = %+v, want shell in %q", req.Commands, project)
	}
}

func TestDecodeLaunchMultipleCommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir1, dir2 := t.TempDir(), t.TempDir()
	script := filepath.Join(dir1, "cmd.sh")
	makeExecutable(t, script)
	commands := []map[string]dbus.Variant{
		{
			"exec":              dbus.MakeVariant(aay("./cmd.sh", "one")),
			"working_directory": dbus.MakeVariant(ay(dir1)),
		},
		{
			"working_directory": dbus.MakeVariant(ay(dir2)),
		},
	}
	req, failures := decodeLaunch(commands, nil, map[string]dbus.Variant{"keep-terminal-open": dbus.MakeVariant(true)})
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	want := Request{KeepOpen: true, Commands: []Command{
		{Argv: []string{"/bin/sh", "-c", `exec "$0" "$@"`, "./cmd.sh", "one"}, Dir: dir1},
		{Dir: dir2},
	}}
	if _, err := os.Stat(script); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(req, want) {
		t.Fatalf("decodeLaunch = %+v, want %+v", req, want)
	}
}

func TestDecodeLaunchPreservesArgv0(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	commands := []map[string]dbus.Variant{{
		"exec": dbus.MakeVariant(aay("sh", "-c", `printf '%s\n' "$0"`)),
	}}
	req, failures := decodeLaunch(commands, nil, nil)
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	argv := req.Commands[0].Argv
	if len(argv) < 5 || argv[0] != "/bin/sh" || argv[1] != "-c" || argv[3] != "sh" || argv[4] != "-c" {
		t.Fatalf("argv = %q, want shell argv[0] wrapper", argv)
	}
	out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
	if err != nil {
		t.Fatalf("run wrapped command: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "sh" {
		t.Fatalf("child argv[0] = %q, want sh", strings.TrimSpace(string(out)))
	}
}

func TestDecodeLaunchLeadingDashExecUsesResolvedPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := t.TempDir()
	tool := filepath.Join(bin, "-tool")
	makeExecutable(t, tool)
	commands := []map[string]dbus.Variant{{
		"exec": dbus.MakeVariant(aay("-tool", "arg")),
		"env":  dbus.MakeVariant(aay("PATH=" + bin)),
	}}
	req, failures := decodeLaunch(commands, nil, nil)
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	if got, want := req.Commands[0].Argv, []string{tool, "arg"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}

func TestDecodeLaunchRelativePathUsesWorkingDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	inBin := filepath.Join(bin, "path-tool")
	makeExecutable(t, inBin)
	inDir := filepath.Join(dir, "dir-tool")
	makeExecutable(t, inDir)

	for _, tc := range []struct {
		name string
		path string
		exec string
		want string
	}{
		{"relative bin", "bin", "path-tool", inBin},
		{"dot", ".", "dir-tool", inDir},
		{"colon", ":", "dir-tool", inDir},
		{"empty", "", "dir-tool", inDir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			commands := []map[string]dbus.Variant{{
				"exec":              dbus.MakeVariant(aay(tc.exec, "arg")),
				"env":               dbus.MakeVariant(aay("PATH=" + tc.path)),
				"working_directory": dbus.MakeVariant(ay(dir)),
			}}
			req, failures := decodeLaunch(commands, nil, nil)
			if len(failures) != 0 {
				t.Fatalf("decodeLaunch failures: %v", failures)
			}
			want := []string{"/bin/sh", "-c", `exec "$0" "$@"`, tc.exec, "arg"}
			if got := req.Commands[0].Argv; !reflect.DeepEqual(got, want) {
				t.Fatalf("argv = %q, want %q", got, want)
			}
			if !isExecutable(tc.want) {
				t.Fatalf("expected target %q is not executable", tc.want)
			}
		})
	}
}

func TestDecodeLaunchEmptyExecMeansShell(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	commands := []map[string]dbus.Variant{{
		"exec":              dbus.MakeVariant([][]byte{}),
		"working_directory": dbus.MakeVariant(ay(dir)),
	}}
	req, failures := decodeLaunch(commands, nil, nil)
	if len(failures) != 0 {
		t.Fatalf("decodeLaunch failures: %v", failures)
	}
	if len(req.Commands) != 1 || req.Commands[0].Argv != nil || req.Commands[0].Dir != dir {
		t.Fatalf("commands = %+v, want shell in %q", req.Commands, dir)
	}
}

func TestDecodeLaunchPartialFailuresKeepValidCommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	commands := []map[string]dbus.Variant{
		{"exec": dbus.MakeVariant(aay("/bin/sh", "-c", "printf ok"))},
		{"env": dbus.MakeVariant(aay("NOPE"))},
	}
	req, failures := decodeLaunch(commands, nil, map[string]dbus.Variant{"keep-terminal-open": dbus.MakeVariant(true)})
	if len(failures) != 1 {
		t.Fatalf("failures = %v, want 1", failures)
	}
	if len(req.Commands) != 1 || !reflect.DeepEqual(req.Commands[0].Argv, []string{"/bin/sh", "-c", "printf ok"}) || !req.KeepOpen {
		t.Fatalf("valid request = %+v, want one /bin/sh command with keep-open", req)
	}
}

func TestDecodeLaunchRejectsInvalidInput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	goodDir := t.TempDir()
	notExecutable := filepath.Join(goodDir, "plain")
	if err := os.WriteFile(notExecutable, []byte("plain"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(goodDir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	badEntry := filepath.Join(goodDir, "bad.desktop")
	if err := os.WriteFile(badEntry, []byte("[Desktop Entry]\nType=Application\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	goodEntry := filepath.Join(goodDir, "good.desktop")
	if err := os.WriteFile(goodEntry, []byte("[Desktop Entry]\nType=Application\nName=Good\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	relativeEntry := "relative.desktop"
	for _, tc := range []struct {
		name     string
		commands []map[string]dbus.Variant
		entry    []byte
		options  map[string]dbus.Variant
	}{
		{
			name:     "env missing equals",
			commands: []map[string]dbus.Variant{{"env": dbus.MakeVariant(aay("NOPE"))}},
		},
		{
			name:     "env empty key",
			commands: []map[string]dbus.Variant{{"env": dbus.MakeVariant(aay("=value"))}},
		},
		{
			name:     "env wrong type",
			commands: []map[string]dbus.Variant{{"env": dbus.MakeVariant("K=V")}},
		},
		{
			name:     "exec wrong type",
			commands: []map[string]dbus.Variant{{"exec": dbus.MakeVariant("sh")}},
		},
		{
			name:     "exec empty first argument",
			commands: []map[string]dbus.Variant{{"exec": dbus.MakeVariant(aay("", "arg"))}},
		},
		{
			name:     "working directory wrong type",
			commands: []map[string]dbus.Variant{{"working_directory": dbus.MakeVariant("dir")}},
		},
		{
			name:     "working directory missing",
			commands: []map[string]dbus.Variant{{"working_directory": dbus.MakeVariant(ay(filepath.Join(goodDir, "missing")))}},
		},
		{
			name:     "working directory is file",
			commands: []map[string]dbus.Variant{{"working_directory": dbus.MakeVariant(ay(file))}},
		},
		{
			name:     "invalid desktop entry missing",
			entry:    ay(filepath.Join(goodDir, "missing.desktop")),
			commands: []map[string]dbus.Variant{{}},
		},
		{
			name:     "invalid desktop entry no name",
			entry:    ay(badEntry),
			commands: []map[string]dbus.Variant{{}},
		},
		{
			name:     "desktop entry relative path",
			entry:    ay(relativeEntry),
			commands: []map[string]dbus.Variant{{}},
		},
		{
			name:     "desktop entry special file",
			entry:    ay("/dev/zero"),
			commands: []map[string]dbus.Variant{{}},
		},
		{
			name:     "invalid option type",
			commands: []map[string]dbus.Variant{{}},
			options:  map[string]dbus.Variant{"keep-terminal-open": dbus.MakeVariant("yes")},
		},
		{
			name:     "exec missing",
			commands: []map[string]dbus.Variant{{"exec": dbus.MakeVariant(aay("xtty-no-such-command"))}},
		},
		{
			name:     "exec not executable",
			commands: []map[string]dbus.Variant{{"exec": dbus.MakeVariant(aay(notExecutable))}},
		},
		{
			name:     "relative exec missing",
			commands: []map[string]dbus.Variant{{"exec": dbus.MakeVariant(aay("./missing.sh")), "working_directory": dbus.MakeVariant(ay(goodDir))}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, failures := decodeLaunch(tc.commands, tc.entry, tc.options); len(failures) == 0 {
				t.Fatalf("decodeLaunch(%q) succeeded, want error", tc.name)
			}
		})
	}
	if _, failures := decodeLaunch([]map[string]dbus.Variant{{}}, ay(goodEntry), nil); len(failures) != 0 {
		t.Fatalf("valid desktop entry failed: %v", failures)
	}
}

func TestServiceOverPrivateBus(t *testing.T) {
	if os.Getenv("XTTY_INTENT_BUS_TEST") == "1" {
		testServiceOverPrivateBus(t)
		return
	}
	bus, err := exec.LookPath("dbus-run-session")
	if err != nil {
		t.Skip("dbus-run-session is needed for a private test bus")
	}
	cmd := exec.Command(bus, "--", os.Args[0], "-test.run=^TestServiceOverPrivateBus$", "-test.v")
	cmd.Env = append(os.Environ(), "XTTY_INTENT_BUS_TEST=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("private bus test failed: %v\n%s", err, out)
	}
}

func testServiceOverPrivateBus(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	launches := make(chan Request, 4)
	activations := make(chan struct{}, 4)
	opens := make(chan []string, 4)
	if err := Connect(ctx, Handlers{
		Launch:   func(req Request) { launches <- req },
		Activate: func() { activations <- struct{}{} },
		Open:     func(uris []string) { opens <- uris },
	}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("client ConnectSessionBus: %v", err)
	}
	defer client.Close()
	obj := client.Object(BusName, ObjectPath)

	dir := t.TempDir()
	commands := []map[string]dbus.Variant{{
		"exec":              dbus.MakeVariant(aay("/bin/sh", "-c", "printf hi")),
		"env":               dbus.MakeVariant(aay("FOO=bar")),
		"working_directory": dbus.MakeVariant(ay(dir)),
	}}
	options := map[string]dbus.Variant{"keep-terminal-open": dbus.MakeVariant(true)}
	call := obj.Call(TerminalInterface+".LaunchCommand", 0, commands, []byte{}, options, map[string]dbus.Variant{})
	if call.Err != nil {
		t.Fatalf("LaunchCommand: %v", call.Err)
	}
	select {
	case req := <-launches:
		want := Request{KeepOpen: true, Commands: []Command{{
			Argv: []string{"/bin/sh", "-c", "printf hi"},
			Env:  []string{"FOO=bar"},
			Dir:  dir,
		}}}
		if !reflect.DeepEqual(req, want) {
			t.Fatalf("LaunchCommand request = %+v, want %+v", req, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("LaunchCommand did not reach handler")
	}

	bad := []map[string]dbus.Variant{{"env": dbus.MakeVariant(aay("NOPE"))}}
	call = obj.Call(TerminalInterface+".LaunchCommand", 0, bad, []byte{}, map[string]dbus.Variant{}, map[string]dbus.Variant{})
	if call.Err == nil {
		t.Fatal("LaunchCommand accepted invalid env")
	}
	if dbusErr, ok := call.Err.(dbus.Error); !ok || dbusErr.Name != "org.freedesktop.DBus.Error.InvalidArgs" {
		t.Fatalf("invalid env error = %T %v, want InvalidArgs", call.Err, call.Err)
	}

	partial := []map[string]dbus.Variant{
		{"exec": dbus.MakeVariant(aay("/bin/sh", "-c", "printf ok"))},
		{"env": dbus.MakeVariant(aay("NOPE"))},
	}
	call = obj.Call(TerminalInterface+".LaunchCommand", 0, partial, []byte{}, map[string]dbus.Variant{}, map[string]dbus.Variant{})
	if call.Err == nil {
		t.Fatal("LaunchCommand accepted a partial invalid batch without reporting it")
	}
	select {
	case req := <-launches:
		if len(req.Commands) != 1 || !reflect.DeepEqual(req.Commands[0].Argv, []string{"/bin/sh", "-c", "printf ok"}) {
			t.Fatalf("partial launch request = %+v, want valid command", req)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("valid command in partial batch did not reach handler")
	}

	if call := obj.Call(ApplicationInterface+".Activate", 0, map[string]dbus.Variant{}); call.Err != nil {
		t.Fatalf("Activate: %v", call.Err)
	}
	select {
	case <-activations:
	case <-time.After(5 * time.Second):
		t.Fatal("Activate did not reach handler")
	}
	if call := obj.Call(ApplicationInterface+".Open", 0, []string{"file:///tmp/x"}, map[string]dbus.Variant{}); call.Err != nil {
		t.Fatalf("Open: %v", call.Err)
	}
	select {
	case uris := <-opens:
		if !reflect.DeepEqual(uris, []string{"file:///tmp/x"}) {
			t.Fatalf("Open uris = %q", uris)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Open did not reach handler")
	}
	if call := obj.Call(ApplicationInterface+".ActivateAction", 0, "new-window", []dbus.Variant{}, map[string]dbus.Variant{}); call.Err == nil {
		t.Fatal("ActivateAction accepted unknown action")
	}

	// A second service must not steal the already-owned bus name.
	if err := Connect(context.Background(), Handlers{}); err == nil {
		t.Fatal("second Connect claimed an owned bus name")
	}

	// Cancelling the context releases the bus name.
	cancel()
	busObj := client.Object("org.freedesktop.DBus", "/org/freedesktop/DBus")
	deadline := time.Now().Add(3 * time.Second)
	for {
		var owned bool
		if err := busObj.Call("org.freedesktop.DBus.NameHasOwner", 0, BusName).Store(&owned); err != nil {
			t.Fatalf("NameHasOwner: %v", err)
		}
		if !owned {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("bus name still owned after context cancellation")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestMissingServiceCallFails(t *testing.T) {
	if os.Getenv("XTTY_INTENT_BUS_TEST") == "2" {
		testMissingServiceCallFails(t)
		return
	}
	bus, err := exec.LookPath("dbus-run-session")
	if err != nil {
		t.Skip("dbus-run-session is needed for a private test bus")
	}
	cmd := exec.Command(bus, "--", os.Args[0], "-test.run=^TestMissingServiceCallFails$", "-test.v")
	cmd.Env = append(os.Environ(), "XTTY_INTENT_BUS_TEST=2")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("private bus test failed: %v\n%s", err, out)
	}
}

func testMissingServiceCallFails(t *testing.T) {
	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	obj := client.Object(BusName, ObjectPath)
	call := obj.Call(TerminalInterface+".LaunchCommand", dbus.FlagNoAutoStart,
		[]map[string]dbus.Variant{}, []byte{}, map[string]dbus.Variant{}, map[string]dbus.Variant{})
	if call.Err == nil {
		t.Fatal("call without a service succeeded")
	}
	dbusErr, ok := call.Err.(dbus.Error)
	if !ok || !strings.Contains(dbusErr.Name, "ServiceUnknown") && !strings.Contains(dbusErr.Name, "NameHasNoOwner") {
		t.Fatalf("missing service error = %T %v", call.Err, call.Err)
	}
}
