# Go Runtime Study Paper: GMP, defer, Escape Analysis

Author: runtime learning workspace
Toolchain used in verification: Go 1.24.0 linux/amd64 (`/usr/local/go/bin/go`)

## Abstract

This paper answers three Go runtime questions with theory, source-code anchors, and reproducible experiments:

7. How does the GMP scheduler schedule goroutines?
8. How is `defer` implemented under the hood?
9. When does a variable escape to the heap?

The conclusion is:

- GMP schedules Gs through Ps, and Ms execute only after acquiring a P. The scheduler first uses a P-local run queue, then the global run queue, netpoll, and work stealing.
- `defer` has fixed semantics but multiple implementation paths. Simple defers can be open-coded by the compiler; dynamic defers, such as defers in loops, use runtime `_defer` machinery.
- A variable escapes when the compiler cannot prove its lifetime is bounded by the current stack frame, or when the object is too large or must be referenced from another goroutine, closure, interface value, or returned pointer.

## Repository Map

- `experiments/gmp`: scheduler experiments and schedtrace entry point.
- `experiments/deferimpl`: `defer` semantic tests and disassembly targets.
- `experiments/escape`: escape-analysis examples and tests.
- `scripts/run_runtime_study.sh`: one-command experiment runner.
- `Makefile`: short commands for each experiment class.

## Method

The study uses three evidence layers:

1. Theory: runtime model, compiler behavior, and invariants.
2. Source: Go runtime and compiler source files from `/usr/local/go/src`.
3. Experiments: `go test`, `GODEBUG=schedtrace`, `go test -gcflags=-m=2`, and `go tool objdump`.

Run everything:

```bash
make study
```

or:

```bash
bash scripts/run_runtime_study.sh
```

## 7. GMP 模型如何调度？

### Theory

GMP is the core execution model of the Go runtime:

- G: goroutine. It stores stack bounds, scheduling status, panic/defer state, and saved registers.
- M: machine. It is an OS thread.
- P: processor. It is the runtime scheduling context. It owns a local run queue, timers, and allocator cache (`mcache`).

An M must hold a P to execute Go code. A runnable G is not normally handed directly to an arbitrary OS thread; it is placed onto a P's queue or the global queue, and an M bound to a P eventually runs it.

The simplified scheduling loop is:

1. `schedule` asks for a runnable G.
2. `findRunnable` searches local run queue, global run queue, timers, netpoll, and other Ps.
3. If local and global work are empty, the P attempts work stealing from another P.
4. The M runs the selected G.
5. If the G blocks in syscall, the P is detached so another M can keep executing Go work.
6. If the G blocks on channel, mutex, timer, or network I/O, it is parked and later made runnable.

This is why Go can multiplex many goroutines onto fewer OS threads without one blocking goroutine freezing the whole program.

### Runtime Source Anchors

Read these files in the Go source tree:

- `/usr/local/go/src/runtime/runtime2.go`
  - `type g struct`
  - `type m struct`
  - `type p struct`
- `/usr/local/go/src/runtime/proc.go`
  - `schedule`
  - `findRunnable`
  - `runqget`
  - `runqput`
  - `globrunqget`
  - `stealWork`
  - `entersyscall`
  - `exitsyscall`
  - `sysmon`

The important source-level idea is that `schedule` does not merely pop a goroutine from one global list. It coordinates local queues, global queues, netpoll readiness, timers, spinning Ms, syscall handoff, and steal attempts.

### Experiment

Source:

- `experiments/gmp/gmp.go`
- `experiments/gmp/gmp_test.go`

Run:

```bash
make test-gmp
make schedtrace
make thread-trace
make thread-trace-bin
```

Equivalent raw command:

```bash
GODEBUG=schedtrace=200,scheddetail=1 /usr/local/go/bin/go test ./experiments/gmp -run TestSchedulerTrace -v
```

To demonstrate that OS thread count can exceed `GOMAXPROCS`:

```bash
GODEBUG=schedtrace=200,scheddetail=1 /usr/local/go/bin/go test ./experiments/gmp -run TestThreadsCanExceedGOMAXPROCS -v
```

For cleaner output without build-time schedtrace noise:

```bash
/usr/local/go/bin/go test -c ./experiments/gmp -o gmp.test
GODEBUG=schedtrace=200,scheddetail=1 ./gmp.test -test.run TestThreadsCanExceedGOMAXPROCS -test.v
```

Observed schedtrace excerpt on this machine:

```text
SCHED 0ms: gomaxprocs=8 idleprocs=6 threads=4 spinningthreads=1 runqueue=0
  P0: status=1 schedtick=3 m=3 runqsize=0
  P1: status=1 schedtick=0 m=2 runqsize=0
  P2: status=0 m=nil runqsize=0
  M3: p=0 curg=nil spinning=false blocked=false
  M2: p=1 curg=nil spinning=true blocked=false
  G1: status=1(chan receive)
```

Interpretation:

- `gomaxprocs=8`: the runtime created eight Ps.
- `idleprocs=6`: only two Ps were active at that instant.
- `threads=4`: the runtime used four OS threads.
- `P0` and `P1` had attached Ms; other Ps were idle.
- `spinningthreads=1`: one M was actively searching for work.
- `G1: status=1(chan receive)`: a goroutine was runnable or waiting around channel coordination depending on the exact trace instant.

The test also compares CPU-bound work under different `GOMAXPROCS` values. The test avoids asserting wall-clock speedup because CI and local desktops are noisy, but it records durations and proves the same workload remains correct under different P counts.

The syscall-blocking experiment sets `GOMAXPROCS(1)`, then starts several goroutines that block in `read` syscalls on pipes. Those goroutines pin their Ms to real OS threads in the kernel. The runtime detaches the single P from a blocked M and hands that P to another M so CPU-bound goroutines can still run. The result is the key observation:

- `gomaxprocs=1` limits the number of Ps, not the number of OS threads.
- blocked syscall threads still exist as Ms.
- therefore `threads` in `schedtrace` can become greater than `gomaxprocs`.

On this workspace, the clean test-binary run showed the expected pattern: `gomaxprocs=1` while `threads=6`.

### Answer

GMP scheduling is a two-level dispatch system. Ps own runnable queues and scheduling resources; Ms execute Go code only while attached to a P; Gs move between runnable, running, waiting, syscall, and dead states. The scheduler favors local work, occasionally checks global work for fairness, uses netpoll and timers for asynchronous readiness, steals work from other Ps when idle, and detaches Ps from Ms that enter blocking syscalls.

## 8. defer 在 Go 里的底层实现？

### Theory

`defer` guarantees:

- The deferred call runs when the surrounding function returns.
- Multiple defers run in last-in-first-out order.
- Arguments are evaluated when the `defer` statement executes.
- `recover` only works when called from a deferred function in the panicking goroutine.

Implementation has evolved. Modern Go has two main implementation shapes:

1. Runtime-managed defer:
   - The compiler emits calls that allocate/register a runtime `_defer`.
   - Runtime stores the deferred call on the current G.
   - Function exit or panic unwinding calls deferred functions in reverse order.
   - Dynamic cases, such as `defer` inside a loop, commonly use this path.
2. Open-coded defer:
   - The compiler records defer state in the function frame.
   - Return paths directly call deferred functions.
   - This avoids allocating a `_defer` object for many simple functions.

So the accurate answer is not "`defer` is always a linked list." The semantic model is LIFO, but the generated implementation depends on code shape.

### Runtime Source Anchors

Read:

- `/usr/local/go/src/runtime/runtime2.go`
  - `type _defer struct`
- `/usr/local/go/src/runtime/panic.go`
  - `deferproc`
  - `deferreturn`
  - `gopanic`
  - `gorecover`
- `/usr/local/go/src/cmd/compile/internal/ssagen/ssa.go`
  - compiler lowering and open-coded defer generation paths

### Experiment

Source:

- `experiments/deferimpl/defer.go`
- `experiments/deferimpl/defer_test.go`

Run:

```bash
make test-defer
make disasm-defer
```

Semantic tests prove:

- `SimpleDefer` produces `["body", "defer"]`.
- `LoopDefer(4)` produces `[3, 2, 1, 0]`.
- `ArgumentEvaluation` returns `1`, proving arguments are captured at defer time.
- `RecoverFromPanic` returns `"boom"`, proving recovery from the deferred frame.

Disassembly target:

```bash
/usr/local/go/bin/go test -c ./experiments/deferimpl -o deferimpl.test
/usr/local/go/bin/go tool objdump -s 'go-runtime-learning/experiments/deferimpl.SimpleDefer' ./deferimpl.test
/usr/local/go/bin/go tool objdump -s 'go-runtime-learning/experiments/deferimpl.LoopDefer' ./deferimpl.test
```

Observed `SimpleDefer` evidence:

```text
MOVB $0x1, 0x47(SP)
...
CALL AX
...
CALL runtime.deferreturn(SB)
```

Interpretation:

- The stack byte is the open-coded defer state.
- The direct `CALL AX` on the return path is the deferred function invocation.
- `runtime.deferreturn` remains as a safety/unwind path.

In contrast, a loop defer has dynamic cardinality. It cannot be fully open-coded in the same way because the number of deferred calls depends on runtime loop execution, so it is the natural case to inspect for runtime defer machinery.

### Answer

`defer` is compiled into return-path logic. For simple static defers, Go uses open-coded defer: state is stored in the stack frame and the deferred function is called directly on return. For dynamic defers, especially inside loops, the compiler/runtime use `_defer` records managed by functions such as `deferproc` and `deferreturn`. Panic unwinding uses the same per-goroutine defer chain semantics to execute defers and enable `recover`.

## 9. 什么情况下变量会逃逸到堆？

### Theory

Go prefers stack allocation because stack allocation is cheap and reclaimed automatically when the goroutine stack frame is gone. Escape analysis decides whether this is safe.

A value escapes when the compiler cannot prove it dies before the current stack frame disappears. Common cases:

- Returning the address of a local variable.
- Capturing a local variable in a closure that outlives the function.
- Passing a pointer or captured variable into a new goroutine.
- Boxing a value into an interface that must outlive the frame.
- Passing a value to APIs such as `fmt.Sprintf` that store it in an interface slice.
- Creating an object too large for the stack.
- Storing pointers into heap objects.

Important correction: `new` and `make` do not automatically mean heap allocation. Returning a pointer often causes escape, but allocation placement is a compiler data-flow decision, not a syntax decision.

### Compiler Source Anchors

Read:

- `/usr/local/go/src/cmd/compile/internal/escape`
- `/usr/local/go/src/cmd/compile/internal/ir`
- `/usr/local/go/src/cmd/compile/internal/ssa`

The compiler performs interprocedural data-flow analysis. It tracks whether values flow to result parameters, heap locations, closure storage, goroutine arguments, interface boxes, and unknown callees.

### Experiment

Source:

- `experiments/escape/escape.go`
- `experiments/escape/escape_test.go`

Run:

```bash
make test-escape
make escape-analysis
```

Equivalent raw command:

```bash
/usr/local/go/bin/go test ./experiments/escape -gcflags='go-runtime-learning/experiments/escape=-m=2'
```

Observed evidence:

```text
experiments/escape/escape.go:16:2: moved to heap: x
experiments/escape/escape.go:22:9: func literal escapes to heap
experiments/escape/escape.go:21:2: moved to heap: x
experiments/escape/escape.go:30:9: x escapes to heap
experiments/escape/escape.go:35:2: moved to heap: x
experiments/escape/escape.go:44:6: moved to heap: buf
experiments/escape/escape.go:51:27: x escapes to heap
```

Mapping:

- `ReturnPointer`: local `x` moves to heap because `&x` is returned.
- `CaptureByClosure`: closure and captured `x` escape because the returned function keeps `x` alive.
- `InterfaceBoxing`: `x` escapes because it is returned as `any`.
- `SendPointerToGoroutine`: local `x` moves to heap because another goroutine receives `&x`.
- `LargeArray`: `buf` moves to heap because it is too large for the stack and a slice of it is returned.
- `FormatValue`: `x` escapes through formatting/interface argument handling.

### Answer

A variable escapes to the heap when its address or value flows somewhere that may outlive the current function frame, or when the compiler cannot prove stack lifetime is safe. The usual visible triggers are returned pointers, closure captures, goroutine handoff, interface boxing, storing into heap objects, large stack candidates, and calls through APIs with unknown or long-lived storage behavior.

## Unified Experiment Report

Commands run in this workspace:

```bash
/usr/local/go/bin/go version
/usr/local/go/bin/go test ./...
/usr/local/go/bin/go test ./experiments/escape -gcflags='go-runtime-learning/experiments/escape=-m=2'
GODEBUG=schedtrace=200,scheddetail=1 /usr/local/go/bin/go test ./experiments/gmp -run TestSchedulerTrace -v
GODEBUG=schedtrace=200,scheddetail=1 /usr/local/go/bin/go test ./experiments/gmp -run TestThreadsCanExceedGOMAXPROCS -v
/usr/local/go/bin/go test -c ./experiments/deferimpl -o deferimpl.test
/usr/local/go/bin/go tool objdump -s 'go-runtime-learning/experiments/deferimpl.SimpleDefer' ./deferimpl.test
```

Verification results:

```text
go version go1.24.0 linux/amd64
ok  	go-runtime-learning/experiments/deferimpl
ok  	go-runtime-learning/experiments/escape
ok  	go-runtime-learning/experiments/gmp
```

## Final Summary

GMP is Go's cooperative-plus-preemptive user-space scheduling design around G, M, and P. `defer` is a language guarantee implemented either by compiler-generated open-coded return logic or by runtime `_defer` records. Escape analysis is the compiler proof that decides whether an object can stay on the stack; heap allocation is used when that proof fails or when object size/lifetime requires it.

These three topics connect tightly: the scheduler manages goroutine execution and stack growth, `defer` stores per-goroutine cleanup/recovery state, and escape analysis decides whether data referenced by goroutines, closures, and deferred calls must survive beyond a stack frame.
