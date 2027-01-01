package deref_test

import (
	"testing"
	"time"

	"github.com/omniaura/go-kit/convert/deref"
)

func TestDereference(t *testing.T) {
	type name string
	type flag bool
	type count int64
	when := time.Date(2026, time.February, 3, 4, 5, 6, 7, time.UTC)

	for _, tt := range []struct {
		name      string
		got, want any
	}{
		{"nil string", deref.Str[name](nil), name("")},
		{"string", deref.Str(new(name("kit"))), name("kit")},
		{"nil bool", deref.Bool[flag](nil), flag(false)},
		{"bool", deref.Bool(new(flag(true))), flag(true)},
		{"nil integer", deref.Int64[count](nil), count(0)},
		{"int", deref.Int64(new(-7)), -7},
		{"int64", deref.Int64(new(count(1 << 40))), count(1 << 40)},
		{"nil time", deref.Time(nil), time.Time{}},
		{"time", deref.Time(&when), when},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %#v (%T), want %#v (%T)", tt.got, tt.got, tt.want, tt.want)
			}
		})
	}
}
