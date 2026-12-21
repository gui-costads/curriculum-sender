package web

import (
	"embed"
	"io/fs"
)

// dist holds the front's build (npm run build:api copies it here). "all:"
// takes .gitkeep too, the one file in git: without it a fresh clone, or the
// CI, would not compile ("pattern matches no files"). The build itself is
// ignored by git.
//
//go:embed all:dist
var dist embed.FS

// Built is the embedded front, index.html at its root.
func Built() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a constant: only a broken build gets here
	}
	return sub
}
