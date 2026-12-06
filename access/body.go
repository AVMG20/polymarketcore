package access

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// RawJSON keeps a body that isn't valid JSON away from the framework's input
// parser, which would answer 400 "The request body is not valid JSON." before
// the handler runs. The hub's handlers read bodies themselves the way h3 did
// (see check.Body), and named the first missing field instead: a type sent as
// exactly application/json reads as an empty body, any other JSON type as text.
type RawJSON struct{}

func (RawJSON) Handle(r *web.Request, next web.Next) *web.Response {
	if r.Body == nil || r.Body == http.NoBody || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return next(r)
	}
	contentType := r.Header.Get("Content-Type")
	media, _, _ := mime.ParseMediaType(contentType)
	if media != "application/json" && !strings.HasSuffix(media, "+json") {
		return next(r)
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20+1))
	r.Body.Close()
	if err != nil {
		return web.Fail(err)
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && !json.Valid(trimmed) {
		if contentType == "application/json" {
			raw = nil
		} else {
			r.Header.Set("Content-Type", "text/plain")
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))

	return next(r)
}
