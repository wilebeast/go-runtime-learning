#!/usr/bin/env bash
set -euo pipefail

if command -v go >/dev/null 2>&1; then
  GO_BIN="$(command -v go)"
elif [[ -x /usr/local/go/bin/go ]]; then
  GO_BIN=/usr/local/go/bin/go
else
  echo "go not found. Install Go or set PATH to include the Go binary." >&2
  exit 1
fi

echo "== Go toolchain =="
"$GO_BIN" version

echo
echo "== Unit tests =="
"$GO_BIN" test ./...

echo
echo "== Escape analysis for experiments/escape =="
"$GO_BIN" test ./experiments/escape -gcflags='go-runtime-learning/experiments/escape=-m=2' 2>&1 \
  | grep -E 'experiments/escape/escape.go|moved to heap|escapes to heap|does not escape|capturing by'

echo
echo "== Scheduler trace sample =="
GODEBUG=schedtrace=200,scheddetail=1 "$GO_BIN" test ./experiments/gmp -run TestSchedulerTrace -v 2>&1 \
  | sed -n '1,80p'

echo
echo "== Defer disassembly sample =="
"$GO_BIN" test -c ./experiments/deferimpl -o deferimpl.test
"$GO_BIN" tool objdump -s 'go-runtime-learning/experiments/deferimpl.SimpleDefer' ./deferimpl.test | sed -n '1,90p'
echo
echo "-- LoopDefer symbols --"
"$GO_BIN" tool objdump -s 'go-runtime-learning/experiments/deferimpl.LoopDefer' ./deferimpl.test | sed -n '1,120p'
