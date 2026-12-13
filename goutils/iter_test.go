package goutils

import (
	"iter"
	"slices"
	"testing"
)

func seqOf[T any](vals ...T) iter.Seq[T] {
	return slices.Values(vals)
}

func TestMinMaxSeq(t *testing.T) {
	if got := MinSeq(seqOf[uint16]()); got != 0 {
		t.Fatalf("empty MinSeq = %d, want 0", got)
	}
	if got := MaxSeq(seqOf[int]()); got != 0 {
		t.Fatalf("empty MaxSeq = %d, want 0", got)
	}

	ports := seqOf[uint16](10005, 10001, 10003, 10002)
	if got := MinSeq(ports); got != 10001 {
		t.Fatalf("MinSeq(ports) = %d, want 10001", got)
	}
	if got := MaxSeq(ports); got != 10005 {
		t.Fatalf("MaxSeq(ports) = %d, want 10005", got)
	}

	signed := seqOf[int](3, -1, -5, 2)
	if got := MinSeq(signed); got != -5 {
		t.Fatalf("MinSeq(signed) = %d, want -5", got)
	}
	if got := MaxSeq(signed); got != 3 {
		t.Fatalf("MaxSeq(signed) = %d, want 3", got)
	}
}

func TestCompareSeq(t *testing.T) {
	join := func(x, y string) string { return x + y }
	if got := CompareSeq(seqOf("a", "b", "c"), join); got != "abc" {
		t.Fatalf("CompareSeq() = %q, want %q", got, "abc")
	}
	if got := CompareSeq(seqOf[string](), join); got != "" {
		t.Fatalf("CompareSeq(empty) = %q, want empty string", got)
	}
}
