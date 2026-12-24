// Package web embeds the built frontend (web/dist) and the languages
// (web/locales) into the Go binary, so the whole app ships as one file. Build the
// frontend with `make web` before `go build`.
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

//go:embed locales/*.json
var locales embed.FS

// Locales returns the files of the languages, see internal/locale.
func Locales() fs.FS { return must(fs.Sub(locales, "locales")) }

// Dist returns the built frontend rooted at dist/.
func Dist() fs.FS { return must(fs.Sub(dist, "dist")) }

func must(files fs.FS, err error) fs.FS {
	if err != nil {
		panic(err) // only possible if the embed directives above are wrong
	}
	return files
}
