package goutils

import (
	"cmp"
	"iter"
)

// MaxSeq 返回序列中的最大值；空序列返回 V 的零值。
func MaxSeq[V cmp.Ordered](seq iter.Seq[V]) V {
	return CompareSeq(seq, func(a, b V) V { return max(a, b) })
}

// MinSeq 返回序列中的最小值；空序列返回 V 的零值。
func MinSeq[V cmp.Ordered](seq iter.Seq[V]) V {
	return CompareSeq(seq, func(a, b V) V { return min(a, b) })
}

// CompareSeq 用 fn 归约序列；空序列返回零值。
func CompareSeq[V cmp.Ordered](seq iter.Seq[V], fn func(x V, y V) V) V {
	var zero V
	var m *V
	for v := range seq {
		if m == nil {
			m = new(V)
			*m = v
			continue
		}
		*m = fn(*m, v)
	}
	if m == nil {
		return zero
	}
	return *m
}
