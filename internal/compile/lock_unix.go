//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package compile

import (
	"os"
	"syscall"
)

// lockFile locks a file until it is closed, for this one alone or together with others. It waits for one
// that has it alone, but does not wait to have it alone.
func lockFile(f *os.File, alone bool) bool {
	how := syscall.LOCK_SH
	if alone {
		how = syscall.LOCK_EX | syscall.LOCK_NB
	}
	for {
		if err := syscall.Flock(int(f.Fd()), how); err != syscall.EINTR {
			return err == nil
		}
	}
}
