// Package jsjson writes values the way the Nuxt hub's JavaScript did, so the
// JSON clients receive stays byte for byte the same: times as
// Date.toISOString() (milliseconds, UTC, "Z"), jsonb columns compacted in the
// key order Postgres keeps, and numbers as Number.prototype.toString.
package jsjson

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Time is a moment that encodes as JavaScript's toISOString.
type Time struct{ time.Time }

// ISO formats t as toISOString: 2026-11-21T10:58:27.371Z.
func ISO(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

func (t Time) MarshalJSON() ([]byte, error) {
	return []byte(`"` + ISO(t.Time) + `"`), nil
}

func (t *Time) Scan(src any) error {
	switch v := src.(type) {
	case time.Time:
		t.Time = v
	case nil:
		t.Time = time.Time{}
	default:
		return fmt.Errorf("jsjson: can't scan %T into Time", src)
	}

	return nil
}

func (t Time) Value() (driver.Value, error) { return t.Time, nil }

// NullTime is a nullable Time.
func NullTime(t *time.Time) *Time {
	if t == nil {
		return nil
	}

	return &Time{*t}
}

// Raw is a JSON document from a json or jsonb column, sent compacted (as
// JSON.parse then JSON.stringify did). Scan it from the column's text form.
type Raw []byte

func (r Raw) MarshalJSON() ([]byte, error) {
	if len(r) == 0 {
		return []byte("null"), nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, r); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func (r *Raw) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*r = nil
	case string:
		*r = Raw(v)
	case []byte:
		*r = append(Raw(nil), v...)
	default:
		return fmt.Errorf("jsjson: can't scan %T into Raw", src)
	}

	return nil
}

// Number formats f as JavaScript's Number.prototype.toString.
func Number(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	abs := math.Abs(f)
	if abs >= 1e21 || abs < 1e-6 {
		s := strconv.FormatFloat(f, 'e', -1, 64)
		mantissa, exp, _ := strings.Cut(s, "e")
		sign := exp[0]
		digits := strings.TrimLeft(exp[1:], "0")
		if digits == "" {
			digits = "0"
		}

		return mantissa + "e" + string(sign) + digits
	}

	return strconv.FormatFloat(f, 'f', -1, 64)
}
