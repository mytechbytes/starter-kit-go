// Package catalogue holds the wording that ships with the program: one file for each platform and language, named such
// as web.hi.json, mapping a key to its text.
//
// For the web screens and the server's messages the key is the English text itself, so there is no English file. A
// mobile application uses keys of its own, whose English is in mobile.en.json.
package catalogue

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"strings"
)

//go:embed *.json
var files embed.FS

// Built is the shipped wording, by platform, then language, then key.
type Built map[string]map[string]map[string]string

// Load reads every file: the core's, and then each module's, whose words are added to them.
func Load(modules ...fs.FS) (Built, error) {
	built := Built{}
	for _, source := range append([]fs.FS{files}, modules...) {
		if err := read(built, source); err != nil {
			return nil, err
		}
	}
	return built, nil
}

func read(built Built, source fs.FS) error {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		platform, language, found := strings.Cut(strings.TrimSuffix(entry.Name(), ".json"), ".")
		if !found {
			return fmt.Errorf("catalogue %s: name it platform.language.json", entry.Name())
		}
		raw, err := fs.ReadFile(source, entry.Name())
		if err != nil {
			return err
		}
		messages := map[string]string{}
		if err := json.Unmarshal(raw, &messages); err != nil {
			return fmt.Errorf("catalogue %s: %w", entry.Name(), err)
		}
		if built[platform] == nil {
			built[platform] = map[string]map[string]string{}
		}
		if built[platform][language] == nil {
			built[platform][language] = map[string]string{}
		}
		maps.Copy(built[platform][language], messages)
	}
	return nil
}
