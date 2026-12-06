// Package resources embeds the root view, the developer guide and the OpenAPI
// spec into the binary.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var views embed.FS

// Views holds the root view (app.html).
var Views, _ = fs.Sub(views, "views")

// Guide is guide/developer-guide.md: the one source of /developers.md and
// the copy block on /developers. {{HUB}} and the other placeholders are filled per hub.
//
//go:embed guide/developer-guide.md
var Guide string

// OpenAPI is the OpenAPI 3.1 spec of /api/v1, with __HUB__ for the hub's URL.
//
//go:embed api/openapi.json
var OpenAPI []byte
