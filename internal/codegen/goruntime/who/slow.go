//go:build !amd64 && !arm64

package who

import (
	"runtime"
	"strconv"
	"strings"
)

// Runs is the same as in fast.go. It reads the number in "goroutine 7 [running]:", which is the first line of a
// stack trace. That takes about a microsecond.
func Runs() uintptr {
	var buffer [64]byte
	text := string(buffer[:runtime.Stack(buffer[:], false)])
	number, err := strconv.ParseUint(strings.Fields(text)[1], 10, 0)
	if err != nil {
		panic("a stack trace looks different than expected: " + text)
	}
	return uintptr(number)
}
