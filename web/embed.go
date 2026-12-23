// Package web embeds the built frontend (web/dist) into the Go binary, so the
// whole app ships as one file. Build it with `make web` before `go build`.
package web

import (
	"embed"
	"io/fs"
)

// dist/.gitkeep keeps the directory present on a fresh checkout so the
// embed directive always compiles; without a built frontend the server
// answers with a "frontend not built" message instead.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the built frontend rooted at dist/.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // only possible if the embed directive above is wrong
	}
	return sub
}
