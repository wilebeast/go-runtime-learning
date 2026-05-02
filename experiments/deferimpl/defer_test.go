package deferimpl

import (
	"reflect"
	"testing"
)

func TestSimpleDeferOrder(t *testing.T) {
	trace := make([]string, 0, 2)
	SimpleDefer(&trace)
	want := []string{"body", "defer"}
	if !reflect.DeepEqual(trace, want) {
		t.Fatalf("trace=%v want=%v", trace, want)
	}
}

func TestLoopDeferLIFO(t *testing.T) {
	got := LoopDefer(4)
	want := []int{3, 2, 1, 0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got=%v want=%v", got, want)
	}
}

func TestArgumentEvaluationTime(t *testing.T) {
	if got := ArgumentEvaluation(); got != 1 {
		t.Fatalf("captured=%d want=1", got)
	}
}

func TestRecoverFromPanic(t *testing.T) {
	if got := RecoverFromPanic(); got != "boom" {
		t.Fatalf("recover=%v want=boom", got)
	}
}
