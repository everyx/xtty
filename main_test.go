package main

import (
	"reflect"
	"testing"
)

func TestStripDbusActivated(t *testing.T) {
	args, ok := stripDbusActivated([]string{"--dbus-activated", "--new-tab"})
	if !ok || !reflect.DeepEqual(args, []string{"--new-tab"}) {
		t.Fatalf("stripDbusActivated = %q, %v; want [--new-tab], true", args, ok)
	}
	for _, tc := range [][]string{
		{"-d", "/tmp"},
		{"-d", "--dbus-activated"},
		{"-e", "/bin/echo", "--dbus-activated"},
		{"--", "/bin/echo", "--dbus-activated"},
	} {
		got, ok := stripDbusActivated(tc)
		if ok || !reflect.DeepEqual(got, tc) {
			t.Fatalf("stripDbusActivated(%q) = %q, %v; want unchanged, false", tc, got, ok)
		}
	}
}
