//go:build nsgotest

package app

// The nsgo root package links the platform's test host, so a run under
// NSGO_TEST_TARGET opens a real window and can capture its pixels.

import (
	_ "github.com/nsgo-dev/nsgo"
)
