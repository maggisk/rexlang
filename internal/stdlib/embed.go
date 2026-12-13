package stdlib

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

//go:embed all:rexfiles
var stdlibFS embed.FS

// GoCompanion returns the Go companion source for a stdlib module (e.g. "String", "IO").
// Returns "" if no companion file exists. Strips the //go:build ignore line.
func GoCompanion(module string) string {
	path := "rexfiles/" + strings.ToLower(module) + ".go"
	data, err := fs.ReadFile(stdlibFS, path)
	if err != nil {
		return ""
	}
	src := string(data)
	if strings.HasPrefix(src, "//go:build ignore\n") {
		src = src[len("//go:build ignore\n"):]
	}
	return src
}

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

// JsCompanion returns the JS companion source for a stdlib module (e.g. "String", "Math").
// Returns "" if no companion file exists.
func JsCompanion(module string) string {
	path := "rexfiles/" + strings.ReplaceAll(module, ".", "/") + ".mjs"
	data, err := fs.ReadFile(stdlibFS, path)
	if err != nil {
		return ""
	}
	return string(data)
}

// Source returns the source code for a stdlib module by name (e.g. "Prelude", "Json.Decode").
func Source(name string) (string, error) {
	path := strings.ReplaceAll(name, ".", "/")
	data, err := fs.ReadFile(stdlibFS, "rexfiles/"+path+".rex")
	if err != nil {
		return "", fmt.Errorf("unknown stdlib module: %s", name)
	}
	return string(data), nil
}

// SourceForTarget returns the source code for a stdlib module, with target-specific
// overlay merged if available. For target "" or "native", returns the base module.
// For other targets (e.g. "browser"), loads Module.rex then overlays Module.browser.rex.
// If only the overlay exists (no base), returns just the overlay.
func SourceForTarget(name, target string) (string, error) {
	if target == "" || target == "native" {
		return Source(name)
	}
	path := strings.ReplaceAll(name, ".", "/")
	basePath := "rexfiles/" + path + ".rex"
	overlayPath := "rexfiles/" + path + "." + target + ".rex"

	baseData, baseErr := fs.ReadFile(stdlibFS, basePath)
	overlayData, overlayErr := fs.ReadFile(stdlibFS, overlayPath)

	if baseErr != nil && overlayErr != nil {
		return "", fmt.Errorf("unknown stdlib module: %s", name)
	}
	if baseErr != nil {
		// Overlay-only module (e.g. Js.browser.rex with no Js.rex)
		return string(overlayData), nil
	}
	if overlayErr != nil {
		// No overlay for this target — return base only
		return string(baseData), nil
	}
	// Both exist — concatenate base + overlay
	return string(baseData) + "\n" + string(overlayData), nil
}
