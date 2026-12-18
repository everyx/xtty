//go:build !linux

package terminal

import (
	"os"

	"github.com/nsgo-dev/nsgo/base/terminal"
)

// keepSlave has no /proc PTY identity to hold on platforms outside xTTY's
// Linux target.
func keepSlave(*terminal.Terminal, func(*os.File) bool) {}

// closeDiscarded uses NSGo's normal close outside xTTY's Linux target.
func closeDiscarded(term *terminal.Terminal, slave *os.File) {
	if slave != nil {
		_ = slave.Close()
	}
	term.Close()
}
