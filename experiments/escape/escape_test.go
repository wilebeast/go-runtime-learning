package escape

import "testing"

func TestStackOnlyValue(t *testing.T) {
	if got := StackOnlyValue(2, 3); got != 10 {
		t.Fatalf("got=%d want=10", got)
	}
}

func TestReturnPointer(t *testing.T) {
	p := ReturnPointer(7)
	if *p != 7 {
		t.Fatalf("got=%d want=7", *p)
	}
}

func TestCaptureByClosure(t *testing.T) {
	fn := CaptureByClosure(10)
	if got := fn(); got != 11 {
		t.Fatalf("first got=%d want=11", got)
	}
	if got := fn(); got != 12 {
		t.Fatalf("second got=%d want=12", got)
	}
}

func TestInterfaceBoxing(t *testing.T) {
	v := InterfaceBoxing(9)
	box, ok := v.(Box)
	if !ok {
		t.Fatalf("unexpected type: %T", v)
	}
	if box.Value != 9 {
		t.Fatalf("got=%d want=9", box.Value)
	}
}

func TestSendPointerToGoroutine(t *testing.T) {
	ch := SendPointerToGoroutine(5)
	if got := <-ch; got != 5 {
		t.Fatalf("got=%d want=5", got)
	}
}

func TestLargeArray(t *testing.T) {
	buf := LargeArray()
	if len(buf) != 1 || buf[0] != 7 {
		t.Fatalf("buf=%v", buf)
	}
}

func TestFormatValue(t *testing.T) {
	if got := FormatValue(3); got != "{3}" {
		t.Fatalf("got=%q want=%q", got, "{3}")
	}
}
