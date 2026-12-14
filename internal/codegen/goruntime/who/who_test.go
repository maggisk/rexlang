package who

import (
	"sync"
	"testing"
)

// Goroutines that run at the same time have different numbers, and each keeps its own, also when its stack moves.
func TestRuns(t *testing.T) {
	var lock sync.Mutex
	seen := map[uintptr]bool{Runs(): true}
	var started, done sync.WaitGroup
	stop := make(chan bool)
	for range 1000 {
		started.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			me := Runs()
			lock.Lock()
			if seen[me] {
				t.Errorf("two goroutines are called %x", me)
			}
			seen[me] = true
			lock.Unlock()
			started.Done()
			<-stop
			if deep(1000); Runs() != me {
				t.Errorf("%x is %x now", me, Runs())
			}
		}()
	}
	started.Wait()
	close(stop)
	done.Wait()
}

func deep(n int) byte {
	var room [256]byte
	if n > 0 {
		room[n%256] = deep(n - 1)
	}
	return room[0]
}
