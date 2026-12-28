package errs

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestWrappersAreNotTheCaller(t *testing.T) {
	for pkg, want := range map[string]bool{
		ownPackage: true, ownPackage + "/validation": true, "example.com/app/types/errs": true,
		"example.com/app/orders": false, ownPackage + "x": false, "main": false, "example.com/app/v2": false,
	} {
		if wrapper(pkg) != want {
			t.Errorf("wrapper(%q) = %v", pkg, !want)
		}
	}
	if got := (callers{}).String(); got != "" {
		t.Errorf("without New: %q", got)
	}
}

func helper(t *testing.T, depth int) *Error {
	if depth == 0 {
		return Unknown.New(t.Context())
	}
	return helper(t, depth-1)
}

// An application's helpers for errors can call each other. All of this file counts
// as such a helper, so the caller is what runs the test.
func TestTheCallerBehindSeveralWrappers(t *testing.T) {
	if got := helper(t, 5).callers.String(); !strings.HasPrefix(got, "testing/testing.go:") {
		t.Errorf("caller = %q", got)
	}
}

// With more wrappers than frames are kept, the place is not known.
func TestAnUnknownCallerIsLeftOutOfTheLine(t *testing.T) {
	e := helper(t, 10)
	var out bytes.Buffer
	e.ctx = zerolog.New(&out).WithContext(t.Context())
	e.Record(false).Emit("test")
	if out.Len() == 0 || strings.Contains(out.String(), "error_at") {
		t.Errorf("line = %q", out.String())
	}
}
