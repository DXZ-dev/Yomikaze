// Package web embeds the compiled-free frontend into the server binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:public
var files embed.FS

// FS returns the frontend rooted at its public directory.
func FS() fs.FS {
	sub, err := fs.Sub(files, "public")
	if err != nil {
		panic(err)
	}
	return sub
}
