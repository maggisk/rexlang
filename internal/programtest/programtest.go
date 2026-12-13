// Package programtest has what the tests of several packages need: programs that
// are not on disk.
package programtest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/resolve"
)

// The compiler checks its own work in all tests that use this package.
func init() { os.Setenv("REX_VERIFY", "1") }

// Dir is where the files of these programs seem to be.
const Dir = "/rex-test"

// Contents returns the files of modules that are given by name, such as
// Pages.Home, for modules.Config and compile.Options.
func Contents(sources map[string]string) map[string]string {
	contents := map[string]string{}
	for name, text := range sources {
		contents[Path(name)] = text
	}
	return contents
}

// Path returns where the file of a module seems to be.
func Path(module string) string {
	return filepath.Join(Dir, "src", filepath.FromSlash(module)+".rex")
}

// Load loads a program that starts with the module Main.
func Load(t testing.TB, target string, sources map[string]string) *modules.Program {
	t.Helper()
	p, err := load(target, sources)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Resolve resolves the names of such a program. Errors of the parser are
// returned like the others.
func Resolve(target string, sources map[string]string) (*resolve.Program, error) {
	p, err := load(target, sources)
	if err != nil {
		return nil, err
	}
	return resolve.Resolve(p)
}

func load(target string, sources map[string]string) (*modules.Program, error) {
	return modules.Load(modules.Config{
		Target:   target,
		Dir:      Dir,
		Entries:  []string{"src/Main.rex"},
		Contents: Contents(sources),
	})
}
