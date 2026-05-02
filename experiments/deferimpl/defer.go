package deferimpl

//go:noinline
func SimpleDefer(trace *[]string) {
	defer func() {
		*trace = append(*trace, "defer")
	}()
	*trace = append(*trace, "body")
}

//go:noinline
func LoopDefer(n int) (out []int) {
	out = make([]int, 0, n)
	for i := 0; i < n; i++ {
		defer func(v int) {
			out = append(out, v)
		}(i)
	}
	return out
}

//go:noinline
func ArgumentEvaluation() (captured int) {
	v := 1
	defer func(x int) {
		captured = x
	}(v)
	v = 2
	return captured
}

//go:noinline
func RecoverFromPanic() (recovered any) {
	defer func() {
		recovered = recover()
	}()
	panic("boom")
}
