package page

// assert is for conditions that the source asserts.
func assert(ok bool) {
	if !ok {
		panic("page: assertion failed")
	}
}

// alignForward rounds n up to a multiple of a, a power of two.
func alignForward(n, a int) int { return (n + a - 1) &^ (a - 1) }

// alignBackward rounds n down to a multiple of a, a power of two.
func alignBackward(n, a int) int { return n &^ (a - 1) }

func divCeil(n, d int) int { return (n + d - 1) / d }

// zeroed returns a slice of n zero values. It reuses s if it is large enough,
// but not so large that most of it would be wasted.
func zeroed[T any](s []T, n int) []T {
	if cap(s) < n || cap(s) > 2*n+64 {
		return make([]T, n)
	}
	s = s[:n]
	clear(s)
	return s
}
