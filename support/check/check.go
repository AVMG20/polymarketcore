// Package check validates JSON input with the messages the Nuxt hub's zod
// schemas produced, so apps and coding agents keep reading the same
// statusMessage: the first problem, prefixed with its path
// ("games[0].stars[2].key: key must match [a-z0-9-]{1,40}").
//
// Input is decoded the JavaScript way (numbers are float64), and schemas are
// written as plain Go that checks fields in the order zod declared them,
// returning the first error.
package check

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"app/support/apierr"
	"app/support/jsjson"
)

// MaxSafeInteger is JavaScript's Number.MAX_SAFE_INTEGER.
const MaxSafeInteger = 9007199254740991

// Body decodes a request body the way h3's readBody did, by content type:
// exactly application/json must be valid JSON (anything else reads as
// missing, which the hub's validation took as {}); form bodies become
// objects of strings; text/* stays text; any other type is JSON when it
// parses and text when it doesn't. An empty body (or null) is {}.
func Body(raw []byte, contentType string) any {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return map[string]any{}
	}
	switch {
	case contentType == "application/json":
		var v any
		if err := json.Unmarshal([]byte(text), &v); err != nil || v == nil {
			return map[string]any{}
		}

		return v
	case strings.HasPrefix(contentType, "application/x-www-form-urlencoded"):
		values, _ := url.ParseQuery(string(raw))
		out := map[string]any{}
		for key, list := range values {
			if len(list) == 1 {
				out[key] = list[0]

				continue
			}
			items := make([]any, len(list))
			for i, item := range list {
				items[i] = item
			}
			out[key] = items
		}

		return out
	case strings.HasPrefix(contentType, "text/"):
		return string(raw)
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return string(raw)
	}
	if v == nil {
		return map[string]any{}
	}

	return v
}

// Fail is the 400 for a problem at path.
func Fail(path, message string) error {
	if path != "" {
		message = path + ": " + message
	}

	return apierr.BadRequest(message)
}

// Value is one value in the input and where it sits.
type Value struct {
	Path string
	V    any
	Set  bool
}

// Root wraps a whole decoded input.
func Root(v any) Value {
	return Value{V: v, Set: true}
}

func (v Value) child(key string) string {
	if v.Path == "" {
		return key
	}

	return v.Path + "." + key
}

// Kind is how zod names the type of a value in "received …".
func (v Value) Kind() string {
	if !v.Set {
		return "undefined"
	}
	switch x := v.V.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case float64:
		if math.IsNaN(x) {
			return "NaN"
		}

		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	default:
		return "object"
	}
}

func (v Value) Missing() bool { return !v.Set }
func (v Value) IsNull() bool  { return v.Set && v.V == nil }

// Undefined reports whether the value is absent (zod's optional() lets it through).
func (v Value) Undefined() bool { return !v.Set }

func (v Value) typeError(want, custom string) error {
	if custom != "" {
		return Fail(v.Path, custom)
	}

	return Fail(v.Path, fmt.Sprintf("Invalid input: expected %s, received %s", want, v.Kind()))
}

// Object returns the fields of an object value.
type Object struct {
	Value
	fields map[string]any
}

// Object checks that v is an object.
func (v Value) Object(custom string) (Object, error) {
	fields, ok := v.V.(map[string]any)
	if !v.Set || !ok {
		return Object{}, v.typeError("object", custom)
	}

	return Object{Value: v, fields: fields}, nil
}

// Field returns the value under key.
func (o Object) Field(key string) Value {
	val, ok := o.fields[key]

	return Value{Path: o.child(key), V: val, Set: ok}
}

// Fields returns the object's raw fields.
func (o Object) Fields() map[string]any { return o.fields }

// Has reports whether key is present (even as null).
func (o Object) Has(key string) bool {
	_, ok := o.fields[key]

	return ok
}

// Rule is one check on a string, number or array, with zod's default message
// and an optional message of its own.
type Rule[T any] struct {
	test      func(T) bool
	message   string
	fallback  string
	transform func(T) T
}

// Msg sets the rule's own message.
func (r Rule[T]) Msg(message string) Rule[T] {
	r.message = message

	return r
}

func resolve[T any](r Rule[T], custom string) string {
	switch {
	case r.message != "":
		return r.message
	case custom != "":
		return custom
	}

	return r.fallback
}

// Len counts a string's length as JavaScript does (UTF-16 code units).
func Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// Trim trims whitespace, as zod's .trim() did, before the rules after it.
func Trim() Rule[string] {
	return Rule[string]{transform: func(s string) string { return strings.TrimFunc(s, isJSSpace) }}
}

func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}

	return r >= 0x2000 && r <= 0x200a
}

func MinLen(n int) Rule[string] {
	return Rule[string]{test: func(s string) bool { return Len(s) >= n }, fallback: fmt.Sprintf("Too small: expected string to have >=%d characters", n)}
}

func MaxLen(n int) Rule[string] {
	return Rule[string]{test: func(s string) bool { return Len(s) <= n }, fallback: fmt.Sprintf("Too big: expected string to have <=%d characters", n)}
}

func Matches(re *regexp.Regexp) Rule[string] {
	return Rule[string]{test: re.MatchString, fallback: "Invalid string: must match pattern " + re.String()}
}

func StartsWith(prefix string) Rule[string] {
	return Rule[string]{test: func(s string) bool { return strings.HasPrefix(s, prefix) }, fallback: fmt.Sprintf("Invalid string: must start with %q", prefix)}
}

// Test is a custom check that fails with message.
func Test(message string, test func(string) bool) Rule[string] {
	return Rule[string]{test: test, message: message}
}

var emailPattern = regexp.MustCompile(`^(?:[A-Za-z0-9_'+\-]+\.)*[A-Za-z0-9_'+\-]*[A-Za-z0-9_+-]@(?:[A-Za-z0-9][A-Za-z0-9\-]*\.)+[A-Za-z]{2,}$`)

func Email() Rule[string] {
	return Rule[string]{test: emailPattern.MatchString, fallback: "Invalid email address"}
}

var isoDateTime = regexp.MustCompile(`^(?:(?:\d\d[2468][048]|\d\d[13579][26]|\d\d0[48]|[02468][048]00|[13579][26]00)-02-29|\d{4}-(?:(?:0[13578]|1[02])-(?:0[1-9]|[12]\d|3[01])|(?:0[469]|11)-(?:0[1-9]|[12]\d|30)|(?:02)-(?:0[1-9]|1\d|2[0-8])))T(?:(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|([+-](?:[01]\d|2[0-3]):[0-5]\d)))$`)

// ISODateTime is zod's z.iso.datetime({ offset: true }).
func ISODateTime() Rule[string] {
	return Rule[string]{test: isoDateTime.MatchString, fallback: "Invalid ISO datetime"}
}

// String checks a required string; custom replaces every message that has none of its own.
func (v Value) String(custom string, rules ...Rule[string]) (string, error) {
	s, ok := v.V.(string)
	if !v.Set || !ok {
		return "", v.typeError("string", custom)
	}
	for _, r := range rules {
		if r.transform != nil {
			s = r.transform(s)

			continue
		}
		if !r.test(s) {
			return "", Fail(v.Path, resolve(r, custom))
		}
	}

	return s, nil
}

// OptionalString lets an absent value through as nil (zod's optional()).
func (v Value) OptionalString(custom string, rules ...Rule[string]) (*string, error) {
	if !v.Set {
		return nil, nil
	}
	s, err := v.String(custom, rules...)

	return &s, err
}

// NullishString lets an absent or null value through as nil (zod's nullish()).
func (v Value) NullishString(custom string, rules ...Rule[string]) (*string, error) {
	if !v.Set || v.V == nil {
		return nil, nil
	}
	s, err := v.String(custom, rules...)

	return &s, err
}

// Int requires an integer within JavaScript's safe range.
func Int() Rule[float64] {
	return Rule[float64]{test: func(n float64) bool { return n == math.Trunc(n) && !math.IsInf(n, 0) }, fallback: "Invalid input: expected int, received number"}
}

func Min(n float64) Rule[float64] {
	return Rule[float64]{test: func(x float64) bool { return x >= n }, fallback: "Too small: expected number to be >=" + jsjson.Number(n)}
}

func Max(n float64) Rule[float64] {
	return Rule[float64]{test: func(x float64) bool { return x <= n }, fallback: "Too big: expected number to be <=" + jsjson.Number(n)}
}

func Positive() Rule[float64] {
	return Rule[float64]{test: func(x float64) bool { return x > 0 }, fallback: "Too small: expected number to be >0"}
}

// Number checks a required number.
func (v Value) Number(custom string, rules ...Rule[float64]) (float64, error) {
	n, ok := v.V.(float64)
	if !v.Set || !ok || math.IsNaN(n) {
		return 0, v.typeError("number", custom)
	}

	return checkNumber(v, n, custom, rules)
}

func checkNumber(v Value, n float64, custom string, rules []Rule[float64]) (float64, error) {
	for _, r := range rules {
		if !r.test(n) {
			return 0, Fail(v.Path, resolve(r, custom))
		}
		// zod's int() also bounds the value to the safe range.
		if r.fallback == "Invalid input: expected int, received number" && math.Abs(n) > MaxSafeInteger {
			bound := Rule[float64]{message: r.message, fallback: "Too big: expected int to be <=" + strconv.Itoa(MaxSafeInteger)}
			if n < 0 {
				bound.fallback = "Too small: expected int to be >=-" + strconv.Itoa(MaxSafeInteger)
			}

			return 0, Fail(v.Path, resolve(bound, custom))
		}
	}

	return n, nil
}

// CoercedNumber is z.coerce.number() over a query string value: Number(value),
// with def used when the value is absent.
func (v Value) CoercedNumber(def float64, rules ...Rule[float64]) (float64, error) {
	if !v.Set {
		return def, nil
	}
	n := jsNumber(v.V)
	if math.IsNaN(n) {
		return 0, Fail(v.Path, "Invalid input: expected number, received NaN")
	}

	return checkNumber(v, n, "", rules)
}

// jsNumber is JavaScript's Number(value) for query values (strings, or lists of them).
func jsNumber(value any) float64 {
	switch x := value.(type) {
	case float64:
		return x
	case string:
		s := strings.TrimFunc(x, isJSSpace)
		if s == "" {
			return 0
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil && !strings.ContainsAny(s, "_pPxX") {
			return n
		}
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			if n, err := strconv.ParseInt(s[2:], 16, 64); err == nil {
				return float64(n)
			}
		}
		switch s {
		case "Infinity", "+Infinity":
			return math.Inf(1)
		case "-Infinity":
			return math.Inf(-1)
		}

		return math.NaN()
	case []any:
		switch len(x) {
		case 0:
			return 0
		case 1:
			return jsNumber(x[0])
		}
	}

	return math.NaN()
}

// Bool checks a required boolean.
func (v Value) Bool(custom string) (bool, error) {
	b, ok := v.V.(bool)
	if !v.Set || !ok {
		return false, v.typeError("boolean", custom)
	}

	return b, nil
}

// Enum checks that the value is one of options; custom replaces zod's message.
func (v Value) Enum(custom string, options ...string) (string, error) {
	s, ok := v.V.(string)
	if v.Set && ok && slices.Contains(options, s) {
		return s, nil
	}
	if custom != "" {
		return "", Fail(v.Path, custom)
	}
	quoted := make([]string, len(options))
	for i, o := range options {
		quoted[i] = strconv.Quote(o)
	}

	return "", Fail(v.Path, "Invalid option: expected one of "+strings.Join(quoted, "|"))
}

// OptionalEnum lets an absent value through as "".
func (v Value) OptionalEnum(custom string, options ...string) (string, error) {
	if !v.Set {
		return "", nil
	}

	return v.Enum(custom, options...)
}

// Array checks an array and its length.
type Array struct {
	Value
	Items []any
}

func MaxItems(n int) Rule[[]any] {
	return Rule[[]any]{test: func(a []any) bool { return len(a) <= n }, fallback: fmt.Sprintf("Too big: expected array to have <=%d items", n)}
}

func MinItems(n int) Rule[[]any] {
	return Rule[[]any]{test: func(a []any) bool { return len(a) >= n }, fallback: fmt.Sprintf("Too small: expected array to have >=%d items", n)}
}

func (v Value) Array(custom string, rules ...Rule[[]any]) (Array, error) {
	items, ok := v.V.([]any)
	if !v.Set || !ok {
		return Array{}, v.typeError("array", custom)
	}
	for _, r := range rules {
		if !r.test(items) {
			return Array{}, Fail(v.Path, resolve(r, custom))
		}
	}

	return Array{Value: v, Items: items}, nil
}

// Check runs array rules after the items were checked (zod reports item problems first).
func (a Array) Check(custom string, rules ...Rule[[]any]) error {
	for _, r := range rules {
		if !r.test(a.Items) {
			return Fail(a.Path, resolve(r, custom))
		}
	}

	return nil
}

// Item returns the value at index i.
func (a Array) Item(i int) Value {
	return Value{Path: fmt.Sprintf("%s[%d]", a.Path, i), V: a.Items[i], Set: true}
}

// Strings checks every item as a string with the rules, after the array's own rules.
func (a Array) Strings(custom string, rules ...Rule[string]) ([]string, error) {
	out := make([]string, 0, len(a.Items))
	for i := range a.Items {
		s, err := a.Item(i).String(custom, rules...)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}

	return out, nil
}
