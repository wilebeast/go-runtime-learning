GO ?= /usr/local/go/bin/go

test:
	$(GO) test ./...

test-gmp:
	$(GO) test ./experiments/gmp -v

test-defer:
	$(GO) test ./experiments/deferimpl -v

test-escape:
	$(GO) test ./experiments/escape -v

escape-analysis:
	$(GO) test ./experiments/escape -gcflags='go-runtime-learning/experiments/escape=-m=2'

schedtrace:
	GODEBUG=schedtrace=200,scheddetail=1 $(GO) test ./experiments/gmp -run TestSchedulerTrace -v

thread-trace:
	GODEBUG=schedtrace=200,scheddetail=1 $(GO) test ./experiments/gmp -run TestThreadsCanExceedGOMAXPROCS -v

thread-trace-bin:
	$(GO) test -c ./experiments/gmp -o gmp.test
	GODEBUG=schedtrace=200,scheddetail=1 ./gmp.test -test.run TestThreadsCanExceedGOMAXPROCS -test.v

disasm-defer:
	$(GO) test -c ./experiments/deferimpl -o deferimpl.test
	$(GO) tool objdump -s 'go-runtime-learning/experiments/deferimpl.SimpleDefer' ./deferimpl.test
	$(GO) tool objdump -s 'go-runtime-learning/experiments/deferimpl.LoopDefer' ./deferimpl.test

study:
	bash scripts/run_runtime_study.sh
