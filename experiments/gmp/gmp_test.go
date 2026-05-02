package gmp

import (
	"fmt"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"
)

func TestSchedulerSnapshot(t *testing.T) {
	s := ReadSnapshot()
	fmt.Println(s.CPUs, s.GOMAXPROCS, s.Goroutines)
	if s.GOMAXPROCS < 1 {
		t.Fatalf("invalid GOMAXPROCS: %d", s.GOMAXPROCS)
	}
	if s.CPUs < 1 {
		t.Fatalf("invalid CPUs: %d", s.CPUs)
	}
	if s.Goroutines < 1 {
		t.Fatalf("invalid Goroutines: %d", s.Goroutines)
	}
}

func TestBlockingTasksComplete(t *testing.T) {
	const workers = 8
	done := RunBlockingTasks(workers, 10*time.Millisecond)
	if done != workers {
		t.Fatalf("finished=%d workers=%d", done, workers)
	}
}

func TestParallelismHint(t *testing.T) {
	if runtime.NumCPU() < 2 {
		t.Skip("parallel comparison is only meaningful on machines with at least 2 CPUs")
	}

	prev := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(prev)

	const workers = 8
	const iterations = 2_000_000

	runtime.GOMAXPROCS(1)
	serialLike := RunCPUBoundTasks(workers, iterations)

	runtime.GOMAXPROCS(2)
	moreParallel := RunCPUBoundTasks(workers, iterations)

	t.Logf("GOMAXPROCS=1 duration=%s", serialLike)
	t.Logf("GOMAXPROCS=2 duration=%s", moreParallel)

	if moreParallel <= 0 || serialLike <= 0 {
		t.Fatal("durations must be positive")
	}
}

func TestSchedulerTrace(t *testing.T) {
	t.Log("run this test with GODEBUG=schedtrace=1000,scheddetail=1 to inspect scheduler state")
	const workers = 16
	const iterations = 1_000_000
	_ = RunCPUBoundTasks(workers, iterations)
}

func TestThreadsCanExceedGOMAXPROCS(t *testing.T) {
	prev := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(prev)

	runtime.GOMAXPROCS(1)
	t.Log("run with GODEBUG=schedtrace=200,scheddetail=1 to observe threads > gomaxprocs")
	t.Log("the test blocks goroutines in read syscalls, then keeps runnable work available")

	const blockers = 6
	const hold = 600 * time.Millisecond

	done := make(chan int64, 1)
	go func() {
		done <- RunSyscallBlockers(blockers, hold)
	}()

	time.Sleep(150 * time.Millisecond)
	_ = RunCPUBoundTasks(4, 1_500_000)

	t.Logf("GOMAXPROCS=%d goroutines=%d threadcreate_count=%d", runtime.GOMAXPROCS(0), runtime.NumGoroutine(), pprof.Lookup("threadcreate").Count())
	t.Log("expect schedtrace to show threads greater than gomaxprocs while the read syscalls are blocked")

	if entered := <-done; entered != blockers {
		t.Fatalf("entered=%d blockers=%d", entered, blockers)
	}
}
