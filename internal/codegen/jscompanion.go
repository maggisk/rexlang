package codegen

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
)

// JSCompanion is a JavaScript file that implements the externals of a module.
type JSCompanion struct {
	Module *symbol.Module
	// Filename is where it goes, relative to the compiled program.
	Filename string
	Source   string
	// Generated holds the files next to it that it can import, by name. rex check
	// writes the same ones next to the source.
	Generated map[string]string
}

// JSCompanions returns the companion files that a program needs. sourceOf returns
// the text of the one that a module has, or "".
func JSCompanions(prog *ir.Program, sourceOf func(*symbol.Module) string) []JSCompanion {
	taken := map[string]bool{"main.mjs": true, "rex_prelude.mjs": true, "rex_tests.mjs": true}
	isTaken := func(name string) bool { return taken[strings.ToLower(name)] } // as some file systems see it
	var companions []JSCompanion
	for _, d := range prog.Decls {
		ext, ok := d.(ir.DExternal)
		if !ok || IsInJSRuntime(ext.Sym) || slices.ContainsFunc(companions, func(c JSCompanion) bool { return c.Module == ext.Sym.Module }) {
			continue
		}
		m := ext.Sym.Module
		source := sourceOf(m)
		if source == "" {
			continue
		}
		base := m.Path[strings.LastIndex(m.Path, ".")+1:]
		types, prelude := base+".types.mjs", "rex_prelude.mjs"
		filename := base + ".mjs"
		if isTaken(filename) || isTaken(types) {
			// Files of two modules have the same name, and so do the files that they
			// import. A folder of its own keeps them apart
			folder := modulePath(m, ".", true)
			for i := 2; isTaken(folder); i++ {
				folder = fmt.Sprintf("%s_%d", modulePath(m, ".", true), i)
			}
			taken[strings.ToLower(folder)] = true
			filename = path.Join(folder, filename)
		} else {
			taken[strings.ToLower(filename)], taken[strings.ToLower(types)] = true, true
		}
		c := JSCompanion{Module: m, Filename: filename, Source: source, Generated: map[string]string{prelude: GenerateJSPrelude()}}
		if strings.Contains(source, "./"+types) {
			c.Generated[types] = GenerateJSTypes(m.Path, slices.DeleteFunc(Types(prog), func(t ir.DType) bool { return t.Sym.Module != m }))
		}
		companions = append(companions, c)
	}
	return companions
}

// ---------------------------------------------------------------------------
// Companion files as part of the program
// ---------------------------------------------------------------------------

// inlineCompanions returns the companion files as part of the program. Each has
// a scope of its own, so that their names cannot clash.
func (g *jsGen) inlineCompanions() (string, error) {
	var b strings.Builder
	for i, imp := range g.imports {
		c := g.companions[i]
		source, err := c.withoutImports()
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "const { %s } = %s;\n\n", imp.list(": "), asObject(source, imp.functions))
	}
	return b.String(), nil
}

var (
	jsExported    = regexp.MustCompile(`(?m)^export\s+((?:function|const)\s+(\w+))`)
	jsNamedImport = regexp.MustCompile(`(?m)^import\s*\{([^}]*)\}\s*from\s*["']\./([^"']+)["'];?`)
	jsWholeImport = regexp.MustCompile(`(?m)^import\s*\*\s*as\s+(\w+)\s+from\s*["']\./([^"']+)["'];?`)
)

// JSExports returns the functions and constants that a JavaScript file exports
// where it defines them.
func JSExports(source string) []string {
	var names []string
	replaceJSCode(source, jsExported, func(groups []string) string {
		names = append(names, groups[2])
		return ""
	})
	return names
}

// JSSignature returns a JavaScript function to start with for an external, or a constant if it is no function.
func JSSignature(d ir.DExternal) string {
	n := arityOf(d.Scheme.Ty)
	if n == 0 {
		return fmt.Sprintf("export const %s = undefined; // not written yet", d.Sym.Name)
	}
	params := make([]string, n)
	for i := range params {
		params[i] = fmt.Sprintf("a%d", i+1)
	}
	return fmt.Sprintf("export function %s(%s) {\n    throw new Error(\"%s is not written yet\");\n}", d.Sym.Name, strings.Join(params, ", "), d.Sym.Name)
}

// asObject returns an expression that runs a JavaScript file and returns some of
// what it defines.
func asObject(source string, names []string) string {
	source = replaceJSCode(source, jsExported, func(groups []string) string { return groups[1] })
	return fmt.Sprintf("(() => {\n%s\nreturn { %s };\n})()", source, strings.Join(names, ", "))
}

// withoutImports replaces the imports of generated files by what is in them. It
// is an error if there is other code that only works in a module.
func (c JSCompanion) withoutImports() (string, error) {
	inline := func(pattern *regexp.Regexp, source string, name func(written string) string) string {
		return replaceJSCode(source, pattern, func(groups []string) string {
			text, ok := c.Generated[groups[2]]
			if !ok {
				return groups[0]
			}
			return fmt.Sprintf("const %s = %s;", name(groups[1]), asObject(text, JSExports(text)))
		})
	}
	source := inline(jsNamedImport, strings.TrimPrefix(c.Source, "\ufeff"), func(names string) string {
		return "{" + regexp.MustCompile(`\s+as\s+`).ReplaceAllString(names, ": ") + "}"
	})
	source = inline(jsWholeImport, source, func(name string) string { return name })
	// The exports that asObject takes away are fine
	exports := jsExported.FindAllStringIndex(source, -1)
	for _, at := range jsModuleCode(source) {
		if slices.ContainsFunc(exports, func(export []int) bool { return export[0] == at }) {
			continue
		}
		start, end := strings.LastIndex(source[:at], "\n")+1, at+strings.IndexByte(source[at:]+"\n", '\n')
		return "", fmt.Errorf("the JavaScript file of %s has:\n\n    %s\n\nWithout --module=esm, which is the default, that file becomes part of the program. Then it can only import the files that Rex generates, and has to export each function where it defines it, at the start of a line: export function name(...)", c.Module, strings.TrimSpace(source[start:end]))
	}
	return source, nil
}
