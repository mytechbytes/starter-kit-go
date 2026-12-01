// Package modules_test holds the rule that keeps the optional modules removable (docs/MODULES.md): the core
// never names one, and one uses another only if it says so.
package modules_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// needs are the other modules a module uses, by its name. None needs another today.
var needs = map[string][]string{}

// stillNaming are the files that use a module though they are not part of it. The list only gets shorter: a file that
// no longer does must be taken off.
var stillNaming = []string{}

const root = "../.."

// moduleOf says which optional module a file or folder belongs to, if any: a folder under internal/modules is one if it
// says how it is wired into the program.
func moduleOf(path string) string {
	rest, found := strings.CutPrefix(path, "internal/modules/")
	if !found {
		return ""
	}
	folder, _, _ := strings.Cut(rest, "/")
	if wired, err := os.Stat(filepath.Join(root, "internal/modules", folder, "wiring")); err != nil || !wired.IsDir() {
		return ""
	}
	return folder
}

func TestNothingNamesAModuleThatShouldNot(t *testing.T) {
	found := map[string]bool{}
	files := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		parsed, err := parser.ParseFile(files, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		// The list of what is installed has to name them.
		if strings.HasPrefix(relative, "internal/installed/") {
			return nil
		}
		from := moduleOf(relative)
		for _, imported := range parsed.Imports {
			name, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				return err
			}
			inside, ours := strings.CutPrefix(name, "starterkit/")
			to := moduleOf(inside + "/")
			if !ours || to == "" || to == from || from != "" && slices.Contains(needs[from], to) {
				continue
			}
			found[relative] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var naming []string
	for file := range found {
		naming = append(naming, file)
	}
	sort.Strings(naming)
	for _, file := range naming {
		if !slices.Contains(stillNaming, file) {
			t.Errorf("%s uses a module: give the core a place for the module to plug into instead", file)
		}
	}
	for _, file := range stillNaming {
		// A file that went with its module is not missed.
		if _, err := os.Stat(filepath.Join(root, file)); !found[file] && err == nil {
			t.Errorf("%s no longer uses a module: take it off the list", file)
		}
	}
}
