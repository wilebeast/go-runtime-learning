package escape

import "fmt"

type Box struct {
	Value int
}

func StackOnlyValue(a, b int) int {
	x := a + b
	y := x * 2
	return y
}

func ReturnPointer(v int) *int {
	x := v
	return &x
}

func CaptureByClosure(v int) func() int {
	x := v
	return func() int {
		x++
		return x
	}
}

func InterfaceBoxing(v int) any {
	x := Box{Value: v}
	return x
}

func SendPointerToGoroutine(v int) <-chan int {
	ch := make(chan int, 1)
	x := v
	go func(p *int) {
		ch <- *p
		close(ch)
	}(&x)
	return ch
}

func LargeArray() []byte {
	var buf [1 << 20]byte
	buf[0] = 7
	return buf[:1]
}

func FormatValue(v int) string {
	x := Box{Value: v}
	return fmt.Sprintf("%v", x)
}
