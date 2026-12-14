//go:build amd64 || arm64

package who

// Runs returns a number for the goroutine that calls it. No other one has the same as long as this one runs. It is
// the address of what Go knows about the goroutine, which is always in a certain register or place. Go has
// no function for this.
func Runs() uintptr
