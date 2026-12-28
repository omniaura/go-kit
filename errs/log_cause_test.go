package errs_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/omniaura/go-kit/errs"
)

// objectError could be logged as an object, but its text was always used.
type objectError struct{}

func (objectError) Error() string                         { return "object text" }
func (objectError) MarshalZerologObject(e *zerolog.Event) { e.Str("other", "form") }

func logged(t *testing.T) (line string, fields map[string]any) {
	t.Helper()
	var out bytes.Buffer
	ctx := zerolog.New(&out).WithContext(t.Context())
	errs.Unknown.New(ctx).
		AddError(fmt.Errorf("saving: %w", errors.New("made up words"))).
		AddErrors(objectError{}, errors.New("second")).
		Emit("test")
	if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	return out.String(), fields
}

func TestErrorsAreLoggedByTheirTextByDefault(t *testing.T) {
	line, _ := logged(t)
	for _, want := range []string{`"error":"saving: made up words"`, `"error_0":"object text"`, `"error_1":"second"`} {
		if !strings.Contains(line, want) {
			t.Errorf("no %s in %s", want, line)
		}
	}
}

func TestPrivateErrorsHaveNoTextInTheLine(t *testing.T) {
	var out bytes.Buffer
	errs.Unknown.New(zerolog.New(&out).WithContext(t.Context())).AddPrivateError(errors.New("private words")).Emit("test")
	if strings.Contains(out.String(), "private words") || !strings.Contains(out.String(), `"class":"other"`) {
		t.Error(out.String())
	}
}

func TestAProcessDecidesHowErrorsAreLogged(t *testing.T) {
	setFormat(t, func(err error) any { return errs.Diagnose(err) })
	line, fields := logged(t)
	for _, words := range []string{"made up", "saving", "object text", "second"} {
		if strings.Contains(line, words) {
			t.Errorf("%q is in the line: %s", words, line)
		}
	}
	for _, key := range []string{"error", "error_0", "error_1"} {
		if d, ok := fields[key].(map[string]any); !ok || d["causes"] == nil {
			t.Errorf("%s has no diagnosis: %v", key, fields[key])
		}
	}
}

type typedNil struct{}

func (*typedNil) Error() string { return "typed nil" }

func setFormat(t *testing.T, f func(error) any) {
	t.Helper()
	previous := zerolog.ErrorMarshalFunc
	t.Cleanup(func() { zerolog.ErrorMarshalFunc = previous })
	zerolog.ErrorMarshalFunc = f
}

func TestTheFormattersAnswerIsUsedOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		form any
		want string // of the field, "" when it is left out
	}{
		"nothing":       {nil, ""},
		"another error": {errors.New("replaced"), `"replaced"`},
		"a nil pointer": {(*typedNil)(nil), ""},
		"text":          {"short", `"short"`},
		"object":        {errs.Diagnose(nil), `{"class":"none","causes":null}`},
		"both":          {objectError{}, `"object text"`},
		"other":         {[]int{1, 2}, `[1,2]`},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			setFormat(t, func(error) any { calls++; return tc.form })
			var out bytes.Buffer
			errs.Unknown.New(zerolog.New(&out).WithContext(t.Context())).AddError(errors.New("made up words")).Emit("test")
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
				t.Fatalf("%v: %s", err, out.String())
			}
			if got := string(fields["error"]); got != tc.want || strings.Contains(out.String(), "made up") {
				t.Errorf("error = %s, want %s: %s", got, tc.want, out.String())
			}
			if calls != 1 {
				t.Errorf("formatted %d times", calls)
			}
		})
	}
}

type changingError struct{ text string }

func (e *changingError) Error() string { return e.text }

// A formatter may clean an error itself, or return a new one that looks the same.
func TestTheTextIsTheFormattersNotTheOldOne(t *testing.T) {
	for name, format := range map[string]func(*changingError) error{
		"the same error, cleaned": func(err *changingError) error { err.text = "clean"; return err },
		"an equal error":          func(err *changingError) error { err.text = "clean"; return &changingError{"clean"} },
	} {
		original := &changingError{"made up words"}
		setFormat(t, func(err error) any { return format(err.(*changingError)) })
		var out bytes.Buffer
		errs.Unknown.New(zerolog.New(&out).WithContext(t.Context())).AddError(original).Emit("test")
		if !strings.Contains(out.String(), `"error":"clean"`) {
			t.Errorf("%s: %s", name, out.String())
		}
	}
}

// A nil pointer from the formatter leaves the error out, whatever the error was.
func TestANilAnswerForANilError(t *testing.T) {
	setFormat(t, func(error) any { return (*changingError)(nil) }) // its Error would panic
	for _, err := range []error{(*typedNil)(nil), sliceError(nil), errors.New("x")} {
		var out bytes.Buffer
		errs.Unknown.New(zerolog.New(&out).WithContext(t.Context())).AddError(err).Emit("test")
		if strings.Contains(out.String(), `"error":`) {
			t.Errorf("%T: %s", err, out.String())
		}
	}
}

func TestALineThatIsNotWrittenIsNotFormatted(t *testing.T) {
	setFormat(t, func(error) any { t.Error("formatted"); return nil })
	ctx := zerolog.New(&bytes.Buffer{}).Level(zerolog.Disabled).WithContext(t.Context())
	if a := recorded(t, errs.Unknown.New(ctx).AddError(errors.New("x"))).Attrs[0]; a.Err() == nil {
		t.Error("the sink did not get the error")
	}
}

// A process that takes a text out of an attribute must not get it back from the
// error.
func TestAReplacedValueIsLoggedAsItIs(t *testing.T) {
	for want, value := range map[string]any{`"error":"redacted"`: "redacted", `"class":"other"`: errs.Diagnose(errors.New("made up words"))} {
		var out bytes.Buffer
		e := errs.Unknown.New(zerolog.New(&out).WithContext(t.Context())).AddError(errors.New("made up words"))
		e.Attrs()[0].Value = value
		e.Emit("test")
		if strings.Contains(out.String(), "made up") || !strings.Contains(out.String(), want) {
			t.Errorf("want %s: %s", want, out.String())
		}
	}
}

func TestTheDefaultTextOfUnusualErrors(t *testing.T) {
	for want, err := range map[string]error{"typed nil": (*typedNil)(nil), "a b": wrapped{sliceError{"a", "b"}}, "a func": funcError(func() string { return "a func" })} {
		var out bytes.Buffer
		errs.Unknown.New(zerolog.New(&out).WithContext(t.Context())).AddError(err).Emit("test")
		if !strings.Contains(out.String(), `"error":"`+want+`"`) {
			t.Errorf("want %s: %s", want, out.String())
		}
	}
	var out bytes.Buffer
	errs.Unknown.New(zerolog.New(&out).WithContext(t.Context())).AddError(sliceError{"c", "d"}).Emit("test")
	if !strings.Contains(out.String(), `"error":"c d"`) {
		t.Error(out.String())
	}
}

type wrapped struct{ error }

// funcError is not equal even to itself.
type funcError func() string

func (e funcError) Error() string                       { return e() }
func (funcError) MarshalZerologObject(e *zerolog.Event) { e.Str("other", "form") }
