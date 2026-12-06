package sessions

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/support/apierr"
	"app/support/check"
)

// authError is a failure in better-auth's words: { message, code }.
type authError struct {
	Status  int
	Message string
	Header  http.Header
	// Code is set when it isn't the one codes gives the message.
	Code string
	// NoCode leaves the code out, as better-auth did for its hooks' errors.
	NoCode bool
}

func (e *authError) Error() string { return e.Message }

var (
	errUnauthorized = &authError{Status: http.StatusUnauthorized, Message: "Unauthorized"}
	errNoProvider   = &authError{Status: http.StatusNotFound, Message: "Provider not found"}
)

// codes are better-auth's error codes for the messages the hub shares with it.
var codes = map[string]string{
	"Invalid email or password":               "INVALID_EMAIL_OR_PASSWORD",
	"Invalid email":                           "INVALID_EMAIL",
	"Password too short":                      "PASSWORD_TOO_SHORT",
	"Password too long":                       "PASSWORD_TOO_LONG",
	"User already exists. Use another email.": "USER_ALREADY_EXISTS_USE_ANOTHER_EMAIL",
	"Invalid password":                        "INVALID_PASSWORD",
	"Credential account not found":            "CREDENTIAL_ACCOUNT_NOT_FOUND",
	"Invalid token":                           "INVALID_TOKEN",
	"Unauthorized":                            "UNAUTHORIZED",
	"Provider not found":                      "PROVIDER_NOT_FOUND",
}

// fail answers an /api/auth failure with better-auth's body; anything that
// isn't a client error goes to the usual error handling (a 500).
func fail(err error) *web.Response {
	var status int
	var message string
	var header http.Header
	withCode := true
	code := ""
	if e, ok := errors.AsType[*authError](err); ok {
		status, message, header, withCode, code = e.Status, e.Message, e.Header, !e.NoCode, e.Code
	} else if e, ok := errors.AsType[*apierr.Error](err); ok && e.Status < 500 {
		status, message = e.Status, e.Message
	} else {
		return web.Fail(err)
	}
	body := struct {
		Message string `json:"message"`
		Code    string `json:"code,omitempty"`
	}{Message: message}
	if withCode {
		body.Code = code
		if code == "" {
			body.Code = codes[message]
		}
	}
	res := web.JSON(body).WithStatus(status)
	for key, values := range header {
		for _, v := range values {
			res = res.WithHeader(key, v)
		}
	}

	return res
}

// A field is one body field and the zod check better-auth's schema ran on it.
type field struct {
	name  string
	check func(v any, set bool) string
}

// validate runs the checks in schema order and joins every problem, as
// better-auth's VALIDATION_ERROR did: "[body.email] Invalid input: …; …".
func validate(body map[string]any, fields ...field) error {
	var problems []string
	for _, f := range fields {
		v, set := body[f.name]
		if problem := f.check(v, set); problem != "" {
			problems = append(problems, "[body."+f.name+"] "+problem)
		}
	}
	if len(problems) == 0 {
		return nil
	}
	message := strings.Join(problems, "; ")

	return &authError{Status: http.StatusBadRequest, Message: message, Code: "VALIDATION_ERROR"}
}

func received(v any, set bool) string {
	if !set {
		return "undefined"
	}
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	default:
		return "object"
	}
}

func expected(kind string, v any, set bool) string {
	return fmt.Sprintf("Invalid input: expected %s, received %s", kind, received(v, set))
}

func isString(v any, set bool) string {
	if _, ok := v.(string); !ok || !set {
		return expected("string", v, set)
	}

	return ""
}

func optionalString(v any, set bool) string {
	if !set {
		return ""
	}

	return isString(v, set)
}

func optionalBool(v any, set bool) string {
	if _, ok := v.(bool); !set || ok {
		return ""
	}

	return expected("boolean", v, set)
}

func isEmail(v any, set bool) string {
	if problem := isString(v, set); problem != "" {
		return problem
	}
	if _, err := check.Root(v).String("", check.Email()); err != nil {
		return "Invalid email address"
	}

	return ""
}

func isProvider(v any, set bool) string {
	if _, ok := v.(string); !ok || !set {
		return "Invalid input"
	}

	return ""
}
