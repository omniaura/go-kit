package slicer_test

import (
	"slices"
	"strconv"
	"testing"

	"github.com/omniaura/go-kit/slicer"
)

func TestEndpoints(t *testing.T) {
	type id int
	for _, tt := range []struct {
		name        string
		in          []id
		first, last id
	}{
		{"nil", nil, 0, 0},
		{"empty", []id{}, 0, 0},
		{"single", []id{4}, 4, 4},
		{"many", []id{4, 9, 7}, 4, 7},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := slicer.First(tt.in); got != tt.first {
				t.Errorf("First = %d, want %d", got, tt.first)
			}
			if got := slicer.Last(tt.in); got != tt.last {
				t.Errorf("Last = %d, want %d", got, tt.last)
			}
			first, last := slicer.FirstPtr(tt.in), slicer.LastPtr(tt.in)
			if first == nil || *first != tt.first || last == nil || *last != tt.last {
				t.Fatalf("unexpected endpoint pointers: first %v, last %v", first, last)
			}
			if len(tt.in) > 0 && (first != &tt.in[0] || last != &tt.in[len(tt.in)-1]) {
				t.Error("pointers must refer to the original slice elements")
			}
		})
	}
}

func TestMap(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   []int
		want []string
	}{
		{"nil", nil, []string{}},
		{"empty", []int{}, []string{}},
		{"single", []int{0}, []string{"0"}},
		{"many", []int{3, -2, 3}, []string{"3", "-2", "3"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			got := slicer.Map(tt.in, func(n int) string {
				calls++
				return strconv.Itoa(n)
			})
			if !slices.Equal(got, tt.want) || calls != len(tt.in) {
				t.Errorf("Map = %q in %d calls, want %q in %d calls", got, calls, tt.want, len(tt.in))
			}
		})
	}
}
