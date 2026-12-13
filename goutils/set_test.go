package goutils

import (
	"slices"
	"testing"
)

func TestIntersect(t *testing.T) {
	tests := []struct {
		name string
		a    []int
		b    []int
		want []int
	}{
		{
			name: "deduplicates and keeps first slice order",
			a:    []int{3, 1, 3, 2, 1},
			b:    []int{1, 3, 3, 4},
			want: []int{3, 1},
		},
		{name: "no common values", a: []int{1, 2}, b: []int{3, 4}, want: []int{}},
		{name: "nil first slice", a: nil, b: []int{1}, want: []int{}},
		{name: "empty second slice", a: []int{1}, b: []int{}, want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Intersect(tt.a, tt.b); !slices.Equal(got, tt.want) {
				t.Fatalf("Intersect(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
