// Package templates exposes embedded filesystem templates used to initialize
// runtime artifacts.
package templates

import (
	"embed"
	"io/fs"
)

//go:embed all:agent
var files embed.FS

// Agent returns the embedded agent template tree rooted at support/templates/agent.
func Agent() fs.FS {
	// fs.Sub fails only on an invalid path, and "agent" is a valid constant.
	sub, _ := fs.Sub(files, "agent")
	return sub
}
