// Package __name__ says here what the module is.
package __name__

import (
	"embed"
	"io/fs"
)

// OpenAPI is the module's part of the description of the HTTP interface.
//
//go:embed openapi.yaml
var OpenAPI []byte

//go:embed words/*.json
var wordFiles embed.FS

// Words are the module's translations.
func Words() fs.FS {
	files, err := fs.Sub(wordFiles, "words")
	if err != nil {
		panic(err) // the folder is built into the program
	}
	return files
}
