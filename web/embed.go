// Package web embeds the built SvelteKit single-page app.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var files embed.FS

// FS returns the built web app (the contents of web/build).
func FS() fs.FS {
	sub, err := fs.Sub(files, "build")
	if err != nil {
		panic(err)
	}
	return sub
}
