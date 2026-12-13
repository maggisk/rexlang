//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package compile

import "os"

// lockFile would lock a file. Windows does not move the folder of a program that runs anyway.
func lockFile(*os.File, bool) bool { return true }
