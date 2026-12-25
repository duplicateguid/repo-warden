package server

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embeddedFrontend embed.FS

func init() {
	sub, err := fs.Sub(embeddedFrontend, "dist")
	if err != nil {
		return
	}
	SetFrontendFS(sub)
}
