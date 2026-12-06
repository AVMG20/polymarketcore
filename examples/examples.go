// Package examples embeds the reference game, served raw at
// /developers/hello-game/<file> so coding agents can fetch and copy it.
package examples

import "embed"

//go:embed hello-game/server.ts hello-game/index.html hello-game/README.md
var HelloGame embed.FS
