package conformance

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/parser"
	"github.com/maggisk/rexlang/internal/stdlib"
)

const stdlibDir = repoRoot + "/internal/stdlib/rexfiles"

// nativeOnly lists the exports that a browser cannot offer. Using one has to be
// a compile error there that names it.
var nativeOnly = map[string]bool{
	// Browsers have no TCP sockets and cannot serve HTTP.
	"Net.tcpListen":         true,
	"Net.tcpAccept":         true,
	"Net.tcpConnect":        true,
	"Net.tcpRead":           true,
	"Net.tcpWrite":          true,
	"Net.tcpClose":          true,
	"Net.tcpCloseListener":  true,
	"Http.Server.httpServe": true,
	"Http.Server.serve":     true,
}

// TestStdlibExports imports every stdlib module on both targets and refers to
// everything it exports. The exports are read from the source.
func TestStdlibExports(t *testing.T) {
	modules := stdlibModules(t)
	for _, module := range modules {
		for _, target := range targets {
			source := sourceFor(module, target)
			if source == "" {
				continue // Js.browser.rex has no native version
			}
			t.Run(module+"/"+target, func(t *testing.T) {
				t.Parallel()
				testExports(t, module, target, exportsOf(t, source))
			})
		}
	}
}

// sourceFor returns the source of a stdlib module on one target, or "".
func sourceFor(module, target string) string {
	path := strings.ReplaceAll(module, ".", "/")
	base, _ := stdlib.ReadFile(path + ".rex")
	overlay, _ := stdlib.ReadFile(path + "." + target + ".rex")
	return base + overlay
}

// testExports first tries all exports that should work in one program, which is
// fast. Only if that fails does it try them one by one. Known failures and
// native-only exports always get their own program.
func testExports(t *testing.T, module, target string, exports []export) {
	id := func(e export) string { return "Std:" + module + "." + e.name }
	var expectedToWork []export
	for _, e := range exports {
		switch {
		case target == "browser" && nativeOnly[module+"."+e.name]:
			t.Run(e.name, func(t *testing.T) {
				t.Parallel()
				check(t, id(e), target, checkUnavailable(t, module, target, e))
			})
		case lookupKnown(t, id(e), target) != nil:
			t.Run(e.name, func(t *testing.T) {
				t.Parallel()
				check(t, id(e), target, checkExports(t, module, target, e))
			})
		default:
			expectedToWork = append(expectedToWork, e)
		}
	}
	if len(expectedToWork) == 0 || checkExports(t, module, target, expectedToWork...) == "" {
		return
	}
	failed := false
	for _, e := range expectedToWork {
		if problem := checkExports(t, module, target, e); problem != "" {
			failed = true
			check(t, id(e), target, problem)
		}
	}
	if !failed {
		t.Errorf("every export of Std:%s works on its own, but not all in one program:\n%s",
			module, checkExports(t, module, target, expectedToWork...))
	}
}

func checkExports(t *testing.T, module, target string, exports ...export) string {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), programUsing(module, exports))
	compiled, command := compile(t, dir, target, "main.rex")
	if compiled.exit != 0 || compiled.timedOut {
		return "does not compile: " + compiled.String()
	}
	if target == "browser" {
		if names := undefinedStdlibNames(t, command[len(command)-1]); names != "" {
			return "the compiled program refers to functions it does not contain: " + names
		}
	}
	if r := run(t, dir, runTimeout, command[0], command[1:]...); r.exit != 0 || r.timedOut || r.stdout != "" || r.stderr != "" {
		return "does not run: " + r.String()
	}
	return ""
}

func checkUnavailable(t *testing.T, module, target string, e export) string {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), programUsing(module, []export{e}))
	compiled, _ := compile(t, dir, target, "main.rex")
	want := expectation{rejects: []string{e.name, target}}
	return want.checkRejection(compiled)
}

var (
	stdlibName    = regexp.MustCompile(`\bStd\$[\w$]+`)
	stdlibDefined = regexp.MustCompile(`(?:function\*?|const|let|class|as) (Std\$[\w$]+)( = \$missing\()?`)
)

// undefinedStdlibNames finds stdlib functions that compiled JavaScript uses but
// does not define, or only as something that fails. Merely referring to an export does not run its body, so node
// would not notice them.
func undefinedStdlibNames(t *testing.T, path string) string {
	t.Helper()
	code, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defined := map[string]bool{}
	for _, m := range stdlibDefined.FindAllStringSubmatch(string(code), -1) {
		defined[m[1]] = m[2] == ""
	}
	var undefined []string
	for _, name := range stdlibName.FindAllString(string(code), -1) {
		if !defined[name] {
			defined[name] = true // report it once
			undefined = append(undefined, name)
		}
	}
	return strings.Join(undefined, ", ")
}

// TestUndefinedStdlibNames makes sure the check above still understands what
// the compiler generates. If names are generated differently, it would find
// nothing and every export would seem to work.
func TestUndefinedStdlibNames(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), programUsing("List", []export{{name: "map", use: "map"}}))
	compiled, command := compile(t, dir, "browser", "main.rex")
	if compiled.exit != 0 {
		t.Fatal(compiled)
	}
	path := command[len(command)-1]
	if names := undefinedStdlibNames(t, path); names != "" {
		t.Errorf("Std:List.map should be complete, but these are missing: %s", names)
	}
	code, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(string(code), "function Std$List$map(", "function gone(", 1)
	writeFile(t, path, broken)
	if names := undefinedStdlibNames(t, path); names != "Std$List$map" {
		t.Errorf("after removing Std$List$map, found %q to be missing", names)
	}
}

// ---------------------------------------------------------------------------
// Reading exports
// ---------------------------------------------------------------------------

// export is one exported name and how to refer to it: an expression, or for a
// type an annotation.
type export struct {
	name  string
	use   string
	annot string
}

// programUsing returns a program that imports and refers to exports.
func programUsing(module string, exports []export) string {
	var names, annotations, uses strings.Builder
	for i, e := range exports {
		if i > 0 {
			names.WriteString(", ")
		}
		names.WriteString(e.name)
		if e.annot != "" {
			fmt.Fprintf(&annotations, "\nsame%d : %s -> %s\nsame%d x = x\n", i, e.annot, e.annot, i)
			fmt.Fprintf(&uses, "        _ = same%d\n", i)
		}
		if e.use != "" {
			// As an argument, since a value with a constraint that nothing uses is left out
			fmt.Fprintf(&uses, "        _ = ignore (%s)\n", e.use)
		}
	}
	return fmt.Sprintf("import Std:%s (%s)\n\nignore _ = ()\n%s\nexport\nmain _ =\n    let\n%s    in 0\n", module, &names, &annotations, &uses)
}

func stdlibModules(t *testing.T) []string {
	t.Helper()
	var modules []string
	seen := map[string]bool{}
	err := filepath.WalkDir(stdlibDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".rex" {
			return err
		}
		rel, err := filepath.Rel(stdlibDir, path)
		name := strings.TrimSuffix(filepath.ToSlash(rel), ".rex")
		for _, target := range targets {
			name = strings.TrimSuffix(name, "."+target)
		}
		name = strings.ReplaceAll(name, "/", ".")
		// The Prelude is always loaded and exports nothing by name.
		if !seen[name] && name != "Prelude" {
			seen[name] = true
			modules = append(modules, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(modules) < 10 {
		t.Fatalf("found only %d stdlib modules in %s", len(modules), stdlibDir)
	}
	return modules
}

func exportsOf(t *testing.T, source string) []export {
	t.Helper()
	exprs, err := parser.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	var exports []export
	value := func(name string) {
		exports = append(exports, export{name: name, use: name})
	}
	for _, expr := range exprs {
		switch e := expr.(type) {
		case ast.Export:
			for _, name := range e.Names {
				value(name)
			}
		case ast.Let:
			if e.Exported {
				value(e.Name)
			}
		case ast.LetRec:
			for _, b := range e.Bindings {
				if b.Exported {
					value(b.Name)
				}
			}
		case ast.ExternalDecl:
			if e.Exported {
				value(e.Name)
			}
		case ast.TraitDecl:
			if !e.Exported {
				continue
			}
			for _, m := range e.Methods {
				value(m.Name)
			}
		case ast.TypeDecl:
			if !e.Exported {
				continue
			}
			ty := export{name: e.Name, annot: e.Name}
			if len(e.Params) > 0 {
				ty.annot = "(" + e.Name + " " + strings.Join(e.Params, " ") + ")"
			}
			if len(e.RecordFields) > 0 && !e.Opaque {
				ty.use = e.Name // also the constructor
			}
			exports = append(exports, ty)
			if !e.Opaque {
				for _, c := range e.Ctors {
					exports = append(exports, export{name: c.Name, use: "ignore " + c.Name})
				}
			}
		case ast.LetPat:
			if e.Exported {
				t.Fatalf("exportsOf does not know how to list an exported pattern")
			}
		}
	}
	return exports
}
