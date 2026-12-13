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

// goCompanions returns the modules whose Go files the program needs. It makes sure
// that the externals which the program uses have a function there, and not the
// same one. Otherwise go build would complain about code that nobody has written.
func (r *Result) goCompanions(prog *ir.Program) ([]*modules.Module, error) {
	const kind = "Missing Go function"
	used := codegen.CompanionModules(prog)
	first := map[string]*symbol.Symbol{}
	var needed []*modules.Module
	for _, m := range r.Program.Modules {
		if !slices.Contains(used, m.ID) {
			continue
		}
		if m.Source.Companion != nil {
			needed = append(needed, m.Source)
		}
		for _, e := range m.Externals {
			name := codegen.CompanionName(e.Sym)
			if other := first[name]; other != nil {
				return nil, m.Source.Report(diag.Errorf("Name error", e.Line,
					"the externals %s and %s are both the function %s in Go, where a name cannot have dots. Rename one of them, or its module",
					other.Qualified(), e.Sym.Qualified(), name))
			}
			first[name] = e.Sym
		}
	}

	parsed := map[*modules.File]map[string]bool{}
	defines := func(file *modules.File, name string) bool {
		if file == nil || definesInGo(file.Text, name) {
			return file != nil
		}
		if parsed[file] == nil {
			parsed[file] = goDefinitions(file.Text)
		}
		return parsed[file][name]
	}
	for _, d := range prog.Decls {
		ext, ok := d.(ir.DExternal)
		if !ok {
			continue
		}
		m, name := r.sourceOf(ext.Sym.Module), codegen.CompanionName(ext.Sym)
		if defines(m.Companion, name) {
			continue
		}
		// All Go files are one package, so it can be in another one
		if i := slices.IndexFunc(r.Source.Modules, func(m *modules.Module) bool { return defines(m.Companion, name) }); i >= 0 {
			if other := r.Source.Modules[i]; !slices.Contains(needed, other) {
				needed = append(needed, other)
			}
			continue
		}
		signature := codegen.GoSignature(ext)
		switch {
		case m.CompanionName == "":
			return nil, m.Report(diag.Errorf(kind, ext.Sym.Line,
				"an external is a function in a Go file next to the module. Only modules in the src directory of a project can have one, and %s is not in one", ext.Sym.Module))
		case m.Companion == nil:
			return nil, m.Report(diag.Errorf(kind, ext.Sym.Line,
				"the external '%s' is a function in Go, but there is no file %s. Write it there:\n\n%s\n\n%s", ext.Sym.Name, m.CompanionName, codegen.GoPackageClause(ext.Sym.Module), signature))
		}
		return nil, m.Report(diag.Errorf(kind, ext.Sym.Line,
			"the external '%s' is a function in Go, but %s does not have it:\n\n%s", ext.Sym.Name, m.Companion.Name, signature))
	}
	return needed, nil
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
