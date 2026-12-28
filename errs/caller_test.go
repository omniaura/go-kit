package errs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/omniaura/go-kit/errs"
	"github.com/rs/zerolog"
)

// sliceError can't be compared with ==.
type sliceError []string

func (e sliceError) Error() string { return strings.Join(e, " ") }

func TestAttrsStayComparable(t *testing.T) {
	attrs := errs.Unknown.New(t.Context()).AddError(sliceError{"a", "b"}).AddError(sliceError{"a", "b"}).Attrs()
	seen := map[errs.Attr]bool{attrs[0]: true}
	if same := attrs[0]; !seen[same] || attrs[0].Err() == nil {
		t.Error("an attribute is not equal to itself")
	}
	_ = attrs[0] == attrs[1] // must not panic
}

// Whoever takes a text out of an attribute takes the error out too.
func TestAReplacedValueHasNoErr(t *testing.T) {
	for _, value := range []any{"redacted", 7, nil, errs.Diagnose(errors.New("words"))} {
		e := errs.Unknown.New(t.Context()).AddError(errors.New("words"))
		e.Attrs()[0].Value = value
		if a := recorded(t, e).Attrs[0]; a.Err() != nil {
			t.Errorf("%v: still has %v", value, a.Err())
		}
	}
}

// recorded returns what a Sink gets for e.
func recorded(t *testing.T, e *errs.Error) errs.Record {
	t.Helper()
	var got []errs.Record
	errs.AddSink(errs.SinkFunc(func(_ context.Context, r errs.Record) { got = append(got, r) }))
	t.Cleanup(errs.ResetSinks)
	e.Record(true).Emit("test")
	if len(got) != 1 {
		t.Fatalf("%d records", len(got))
	}
	return got[0]
}

func generic[T any](ctx context.Context, _ T) *errs.Error { return errs.Unknown.New(ctx) }

func line(t *testing.T) string {
	t.Helper()
	_, _, n, _ := runtime.Caller(1)
	return "github.com/omniaura/go-kit/errs_test/caller_test.go:" + strconv.Itoa(n)
}

func TestRecordNamesTheCallerOfNew(t *testing.T) {
	made, at := errs.Unknown.New(t.Context()), line(t)
	if got := recorded(t, made).Caller; got != at {
		t.Errorf("New: %q, want %q", got, at)
	}
	made, at = errs.AsError(t.Context(), errors.New("x")), line(t) // made inside the package
	if got := recorded(t, made).Caller; got != at {
		t.Errorf("AsError: %q, want %q", got, at)
	}
	closure := func() (*errs.Error, string) {
		return errs.Unknown.New(t.Context()), line(t)
	}
	made, at = closure()
	if got := recorded(t, made).Caller; got != at {
		t.Errorf("closure: %q, want %q", got, at)
	}
	value := errs.Unknown.New
	made, at = value(t.Context()), line(t)
	if got := recorded(t, made).Caller; got != at {
		t.Errorf("method value: %q, want %q", got, at)
	}
	var promoted interface {
		New(context.Context) *errs.Error
	} = &struct{ errs.ErrorFactory }{errs.Unknown} // its New is written by the compiler
	made, at = promoted.New(t.Context()), line(t)
	if got := recorded(t, made).Caller; got != at {
		t.Errorf("promoted method: %q, want %q", got, at)
	}
	made = generic(t.Context(), struct {
		A int `json:"a/b["`
	}{})
	if got := recorded(t, made).Caller; !strings.HasPrefix(got, "github.com/omniaura/go-kit/errs_test/caller_test.go:") {
		t.Errorf("generic: %q", got)
	}
}

// Most 4xx errors have no record, so the line is all there is. The logger's own
// caller field names this package.
func TestTheLogLineNamesTheCallerOfNew(t *testing.T) {
	bad := errs.NewFactory(http.StatusBadRequest, "bad request")
	for name, send := range map[string]func(*errs.Error){
		"Emit":  func(e *errs.Error) { e.Emit("test") },
		"Abort": func(e *errs.Error) { e.Abort(httptest.NewRecorder()) },
	} {
		var out bytes.Buffer
		made, at := bad.New(zerolog.New(&out).With().Caller().Logger().WithContext(t.Context())), line(t)
		send(made)
		var fields map[string]any
		if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
			t.Fatalf("%s: %v: %s", name, err, out.String())
		}
		if fields["error_at"] != at || strings.Count(out.String(), `"error_at":`) != 1 {
			t.Errorf("%s: want one error_at %q in %s", name, at, out.String())
		}
		if caller, _ := fields["caller"].(string); !strings.Contains(caller, "emit.go:") {
			t.Errorf("%s: the logger's caller = %q", name, caller)
		}
	}
}

// Those errors have no record either.
func TestTheLinesOfAClientThatLeftNameTheCallerOfNew(t *testing.T) {
	var out bytes.Buffer
	ctx, cancel := context.WithCancel(zerolog.New(&out).WithContext(t.Context()))
	check := func(message, at string) {
		t.Helper()
		if got := out.String(); strings.Count(got, `"error_at":"`+at+`"`) != 1 || strings.Count(got, "error_at") != 1 || !strings.Contains(got, message) {
			t.Errorf("want %q once, with %q, in %s", at, message, got)
		}
		out.Reset()
	}
	made, at := errs.Unknown.New(ctx), line(t)
	made.AddError(context.Canceled).Abort(&goneWriter{})
	check("client gone while writing error response", at)
	cancel()
	made, at = errs.Unknown.New(ctx), line(t)
	made.AddError(context.Canceled).Abort(httptest.NewRecorder())
	check("client canceled the request", at)
}

// A logger that leaves the line out gives a nil event. A Sink still gets the place.
func TestALineThatIsLeftOutDoesNotCostTheRecordItsCaller(t *testing.T) {
	var out bytes.Buffer
	bad := errs.NewFactory(http.StatusBadRequest, "bad request")
	for name, logger := range map[string]zerolog.Logger{
		"level":   zerolog.New(&out).Level(zerolog.ErrorLevel),
		"sampler": zerolog.New(&out).Sample(zerolog.RandomSampler(0)),
	} {
		ctx := logger.WithContext(t.Context())
		if zerolog.Ctx(ctx).Warn().Enabled() {
			t.Fatalf("%s: the logger writes warnings", name)
		}
		bad.New(ctx).Emit("test")
		made, at := bad.New(ctx), line(t)
		if got := recorded(t, made).Caller; got != at {
			t.Errorf("%s: %q, want %q", name, got, at)
		}
		errs.ResetSinks()
	}
	if out.Len() != 0 {
		t.Errorf("a line was written: %s", out.String())
	}
}

func TestAttrsCarryTheErrorsBehindTheirTexts(t *testing.T) {
	one, two := errors.New("one"), errors.New("two")
	r := recorded(t, errs.Unknown.New(t.Context()).
		AddError(one).AddErrors(nil, two).
		AddPrivateError(errors.New("private")).AddMessage("note").AddAttrs(errs.Any("other", one)))
	want := map[string]error{"error_1": two}
	first := true
	for _, a := range r.Attrs {
		switch {
		case a.Key == "error" && first:
			first = false
			if a.Err() != one || a.Value != "one" {
				t.Errorf("AddError: %v, %v", a.Err(), a.Value)
			}
		case a.Err() != want[a.Key]:
			t.Errorf("%s: %v", a.Key, a.Err())
		}
	}
	if first || len(r.Attrs) != 5 {
		t.Errorf("attributes: %v", r.Attrs)
	}
}
