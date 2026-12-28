package errs

import (
	"reflect"

	"github.com/rs/zerolog"
)

// Attr is a server-only key/value: logged and recorded, never sent to clients.
type Attr struct {
	Value any
	cause *cause // a pointer, so that Attr stays comparable whatever the error is
	Key   string
}

// cause is the error whose text is an attribute's Value.
type cause struct {
	err  error
	text string
}

func causeAttr(key string, err error) Attr {
	c := &cause{err: err, text: err.Error()}
	return Attr{Key: key, Value: c.text, cause: c}
}

// Err returns the error whose text AddError or AddErrors put in Value, or nil. A
// Sink that must not keep error texts, which can repeat what a user wrote, stores
// Diagnose(a.Err()) instead of Value, and never the text of Err itself or of what
// it wraps, which can be an error added with AddPrivateError. Do that before
// Record returns: the caller may still change the error.
//
// An error added with AddPrivateError has no Err: its Value is already a
// Diagnostic. Neither has an attribute whose Value was replaced, for example to
// take a text out.
func (a Attr) Err() error {
	if a.cause == nil {
		return nil
	}
	if text, ok := a.Value.(string); !ok || text != a.cause.text {
		return nil
	}
	return a.cause.err
}

// String creates a string attribute.
func String(key, value string) Attr { return Attr{Key: key, Value: value} }

// Int creates an int attribute.
func Int(key string, value int) Attr { return Attr{Key: key, Value: value} }

// Int64 creates an int64 attribute.
func Int64(key string, value int64) Attr { return Attr{Key: key, Value: value} }

// Bool creates a bool attribute.
func Bool(key string, value bool) Attr { return Attr{Key: key, Value: value} }

// Any creates an attribute with any value.
func Any(key string, value any) Attr { return Attr{Key: key, Value: value} }

func applyAttrs(e *zerolog.Event, attrs []Attr) *zerolog.Event {
	for _, attr := range attrs {
		if err := attr.Err(); err != nil {
			e = applyCause(e, attr.Key, err)
			continue
		}
		switch v := attr.Value.(type) {
		case string:
			e = e.Str(attr.Key, v)
		case int:
			e = e.Int(attr.Key, v)
		case int64:
			e = e.Int64(attr.Key, v)
		case float64:
			e = e.Float64(attr.Key, v)
		case bool:
			e = e.Bool(attr.Key, v)
		case error:
			e = e.AnErr(attr.Key, v)
		case []string:
			e = e.Strs(attr.Key, v)
		default:
			e = e.Interface(attr.Key, v)
		}
	}
	return e
}

// applyCause logs an error through zerolog.ErrorMarshalFunc, so that a process
// decides there how all its errors are logged, for example with Diagnose. An error
// it gives back is logged by its text, even if it could log itself as an object.
// By default that is the error itself, so the line has its text.
func applyCause(e *zerolog.Event, key string, err error) *zerolog.Event {
	if !e.Enabled() {
		return e
	}
	switch form := zerolog.ErrorMarshalFunc(err).(type) {
	case nil:
		return e
	case error:
		// A nil pointer means "leave it out", and its Error may panic. Only the
		// error itself can be one with a text: AddError has already read that.
		if nilError(form) && (!nilError(err) || reflect.TypeOf(form) != reflect.TypeOf(err)) {
			return e
		}
		return e.Str(key, form.Error())
	case zerolog.LogObjectMarshaler:
		return e.Object(key, form)
	case string:
		return e.Str(key, form)
	default:
		return e.Interface(key, form)
	}
}
