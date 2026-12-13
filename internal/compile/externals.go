package compile

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
)

// checkGoFunctions makes sure that the externals which the program uses have a
// function in Go, and not the same one. Otherwise go build would complain about
// code that nobody has written.
func (r *Result) checkGoFunctions(prog *ir.Program) error {
	const kind = "Missing Go function"
	used := codegen.CompanionModules(prog)
	first := map[string]*symbol.Symbol{}
	for _, m := range r.Program.Modules {
		if !slices.Contains(used, m.ID) {
			continue
		}
		for _, e := range m.Externals {
			name := codegen.CompanionName(e.Sym)
			if other := first[name]; other != nil {
				return m.Source.Report(diag.Errorf("Name error", e.Line,
					"the externals %s and %s are both the function %s in Go, where a name cannot have dots. Rename one of them, or its module",
					other.Qualified(), e.Sym.Qualified(), name))
			}
			first[name] = e.Sym
		}
	}

	defined := map[*modules.File]map[string]bool{}
	for _, d := range prog.Decls {
		ext, ok := d.(ir.DExternal)
		if !ok {
			continue
		}
		m, name := r.sourceOf(ext.Sym.Module), codegen.CompanionName(ext.Sym)
		signature := codegen.GoSignature(ext)
		switch file := m.Companion; {
		case file == nil && m.CompanionName == "":
			return m.Report(diag.Errorf(kind, ext.Sym.Line,
				"an external is a function in a Go file next to the module. Only modules in the src directory of a project can have one, and %s is not in one", ext.Sym.Module))
		case file == nil:
			return m.Report(diag.Errorf(kind, ext.Sym.Line,
				"the external '%s' is a function in Go, but there is no file %s. Write it there:\n\n%s\n\n%s", ext.Sym.Name, m.CompanionName, codegen.GoPackageClause(ext.Sym.Module), signature))
		case definesInGo(file.Text, name):
		default:
			if defined[file] == nil {
				defined[file] = goDefinitions(file.Text)
			}
			if !defined[file][name] {
				return m.Report(diag.Errorf(kind, ext.Sym.Line,
					"the external '%s' is a function in Go, but %s does not have it:\n\n%s", ext.Sym.Name, file.Name, signature))
			}
		}
	}
	return nil
}

// sourceOf returns the module with an identity.
func (r *Result) sourceOf(id *symbol.Module) *modules.Module {
	i := slices.IndexFunc(r.Source.Modules, func(m *modules.Module) bool { return m.ID == id })
	return r.Source.Modules[i]
}

// definesInGo reports whether a Go file defines something in the usual way. This
// is much faster than parsing the file. If it says no, only goDefinitions knows.
func definesInGo(text, name string) bool {
	return regexp.MustCompile(`(?m)^(func|var|const) ` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
}

// goDefinitions returns the functions, variables and constants that a Go file
// defines. If it is not correct, everything before the error counts, and go build
// says what is wrong.
func goDefinitions(text string) map[string]bool {
	names := map[string]bool{}
	file, _ := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution)
	if file == nil {
		return names
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				names[d.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if values, ok := spec.(*ast.ValueSpec); ok {
					for _, n := range values.Names {
						names[n.Name] = true
					}
				}
			}
		}
	}
	return names
}
