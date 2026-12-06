// Package apierr is the hub's error type. Apps and coding agents read the
// statusMessage of every error the hub sends, so errors keep the JSON shape
// the Nuxt (h3/Nitro) hub answered with:
//
//	{
//	  "error": true,
//	  "url": "https://polymarket.avmg.nl/api/v1/ping",
//	  "statusCode": 401,
//	  "statusMessage": "Missing app API key: …",
//	  "message": "Missing app API key: …"
//	}
//
// bootstrap.renderError turns every failed request that expects JSON into
// that body (see Body), whatever error it failed with.
package apierr

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// Error is an expected failure with the status and message the client sees.
type Error struct {
	Status  int
	Message string
	// Data is sent as the body's data field when set.
	Data any
	// Header is added to the response, such as Retry-After on a 429.
	Header http.Header
}

func (e *Error) Error() string   { return e.Message }
func (e *Error) StatusCode() int { return e.Status }

// New returns an error with status and message.
func New(status int, message string) *Error {
	return &Error{Status: status, Message: message}
}

// Newf formats the message as fmt.Sprintf does.
func Newf(status int, format string, args ...any) *Error {
	return &Error{Status: status, Message: fmt.Sprintf(format, args...)}
}

// BadRequest, Unauthorized, Forbidden, NotFound and Conflict are the statuses the hub uses most.
func BadRequest(message string) *Error   { return New(http.StatusBadRequest, message) }
func Unauthorized(message string) *Error { return New(http.StatusUnauthorized, message) }
func Forbidden(message string) *Error    { return New(http.StatusForbidden, message) }
func NotFound(message string) *Error     { return New(http.StatusNotFound, message) }
func Conflict(message string) *Error     { return New(http.StatusConflict, message) }

// Body is the h3 error document for a request: pretty-printed with two spaces,
// as Nitro's JSON.stringify(body, null, 2) wrote it.
func Body(url string, status int, message string, data any) []byte {
	type body struct {
		Error         bool   `json:"error"`
		URL           string `json:"url"`
		StatusCode    int    `json:"statusCode"`
		StatusMessage string `json:"statusMessage"`
		Message       string `json:"message"`
		Data          any    `json:"data,omitempty"`
	}
	var buf bytes.Buffer
	_ = json.MarshalWrite(&buf, body{Error: true, URL: url, StatusCode: status, StatusMessage: message, Message: message, Data: data},
		jsontext.WithIndent("  "), jsontext.EscapeForHTML(false))

	return buf.Bytes()
}

// Respond builds the h3 error response for err on r.
func Respond(r *web.Request, status int, message string, data any, header http.Header) *web.Response {
	res := web.JSON(nil).WithStatus(status)
	res.Body = Body(RequestURL(r), status, message, data)
	for key, values := range header {
		for _, v := range values {
			res.Header.Add(key, v)
		}
	}
	res.Header.Set("Content-Type", "application/json")
	res.Header.Set("X-Content-Type-Options", "nosniff")
	res.Header.Set("X-Frame-Options", "DENY")
	res.Header.Set("Referrer-Policy", "no-referrer")
	res.Header.Set("Content-Security-Policy", "script-src 'none'; frame-ancestors 'none';")
	if status == http.StatusNotFound || res.Header.Get("Cache-Control") == "" {
		res.Header.Set("Cache-Control", "no-cache")
	}

	return res
}

// RequestURL is the request's absolute URL as the visitor typed it, from the
// proxy's X-Forwarded-Proto and X-Forwarded-Host when present.
func RequestURL(r *web.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := firstValue(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	}
	host := r.Host
	if forwarded := firstValue(r.Header.Get("X-Forwarded-Host")); forwarded != "" {
		host = forwarded
	}

	return scheme + "://" + host + r.URL.RequestURI()
}

func firstValue(header string) string {
	value, _, _ := strings.Cut(header, ",")

	return strings.TrimSpace(value)
}

// WantsJSON reports whether a failed request is answered with the JSON body
// rather than an error page, with Nitro's rules: an explicit Accept of
// text/html wins; otherwise JSON for Accept application/json, curl and httpie,
// CORS fetches, paths under /api/ and paths ending in .json.
func WantsJSON(r *web.Request) bool {
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		return false
	}
	has := func(name, part string) bool {
		return strings.Contains(strings.ToLower(r.Header.Get(name)), part)
	}

	return has("Accept", "application/json") || has("User-Agent", "curl/") || has("User-Agent", "httpie/") ||
		has("Sec-Fetch-Mode", "cors") || strings.HasPrefix(r.URL.Path, "/api/") || strings.HasSuffix(r.URL.Path, ".json")
}
