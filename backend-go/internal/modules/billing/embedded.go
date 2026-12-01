package billing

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

// Translations are the module's wording in other languages.
func Translations() fs.FS {
	files, err := fs.Sub(wordFiles, "words")
	if err != nil {
		panic(err) // the folder is built into the program
	}
	return files
}
