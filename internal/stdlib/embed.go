// Package stdlib contains the standard library: modules in Rex, and the files
// that implement their externals in Go and JavaScript.
package stdlib

import (
	"embed"
	"io/fs"
	"slices"
	"strings"
)

//go:embed all:rexfiles
var stdlibFS embed.FS

// ReadFile returns a file of the standard library, such as Http/Server.rex.
func ReadFile(path string) (string, bool) {
	data, err := fs.ReadFile(stdlibFS, "rexfiles/"+path)
	return string(data), err == nil
}

// Modules returns the modules of the standard library, such as Http.Server.
func Modules() []string {
	var names []string
	fs.WalkDir(stdlibFS, "rexfiles", func(path string, d fs.DirEntry, err error) error {
		if name, ok := strings.CutSuffix(path, ".rex"); ok && err == nil {
			name = strings.TrimSuffix(strings.TrimSuffix(name, ".browser"), ".native")
			name = strings.ReplaceAll(strings.TrimPrefix(name, "rexfiles/"), "/", ".")
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		return nil
	})
	return names
}
