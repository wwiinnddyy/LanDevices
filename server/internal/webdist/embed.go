package webdist

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawFS embed.FS

// FS returns the embedded compiled React SPA bundle.
func FS() (fs.FS, error) {
	return fs.Sub(rawFS, "dist")
}
