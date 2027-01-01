package ptrconv_test

import (
	"testing"

	"github.com/omniaura/go-kit/convert/ptrconv"
)

func TestStr(t *testing.T) {
	type label string
	for _, value := range []label{"", "kit"} {
		p := ptrconv.Str(value)
		if p == nil || *p != value {
			t.Errorf("Str(%q) = %v, want a pointer to %q", value, p, value)
		}
	}
}

func TestBool(t *testing.T) {
	type enabled bool
	for _, value := range []enabled{false, true} {
		p := ptrconv.Bool(value)
		if p == nil || *p != value {
			t.Errorf("Bool(%t) = %v, want a pointer to %t", value, p, value)
		}
	}
}
