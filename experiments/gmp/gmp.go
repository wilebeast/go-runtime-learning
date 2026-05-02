package gmp

import (
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// BusyWork burns CPU cycles long enough for the scheduler to have work to distribute.
func BusyWork(iterations int) uint64 {
	var sum uint64
	for i := 0; i < iterations; i++ {
		sum += uint64((i * 31) ^ (i >> 3))
	}
	return sum
}

// RunCPUBoundTasks launches workers that contend for P resources.
func RunCPUBoundTasks(workers, iterations int) time.Duration {
	start := time.Now()
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_ = BusyWork(iterations)
		}()
	}
	wg.Wait()
	return time.Since(start)
}

// RunBlockingTasks shows that blocked goroutines do not prevent others from running.
func RunBlockingTasks(workers int, sleep time.Duration) int64 {
	var finished int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			time.Sleep(sleep)
			atomic.AddInt64(&finished, 1)
		}()
	}
	wg.Wait()
	return finished
}

// Snapshot exposes a few scheduler-adjacent values for tests.
type Snapshot struct {
	GOMAXPROCS int
	CPUs       int
	Goroutines int
}

func ReadSnapshot() Snapshot {
	return Snapshot{
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		CPUs:       runtime.NumCPU(),
		Goroutines: runtime.NumGoroutine(),
	}
}

// RunSyscallBlockers starts goroutines that block in real read syscalls.
// Blocked syscalls pin Ms to OS threads, while the runtime may create or wake
// another M to keep the P executing runnable goroutines.
func RunSyscallBlockers(blockers int, hold time.Duration) int64 {
	var entered int64
	readers := make([]*os.File, 0, blockers)
	writers := make([]*os.File, 0, blockers)
	var wg sync.WaitGroup
	wg.Add(blockers)

	for i := 0; i < blockers; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			panic(err)
		}
		readers = append(readers, r)
		writers = append(writers, w)

		go func(reader *os.File) {
			defer wg.Done()
			defer reader.Close()

			atomic.AddInt64(&entered, 1)
			var buf [1]byte
			_, _ = reader.Read(buf[:])
		}(r)
	}

	for atomic.LoadInt64(&entered) != int64(blockers) {
		runtime.Gosched()
	}

	time.Sleep(hold)

	for _, w := range writers {
		_ = w.Close()
	}

	wg.Wait()
	return atomic.LoadInt64(&entered)
}
