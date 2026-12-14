package compile

import (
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

	for _, d := range prog.Decls {
		ext, ok := d.(ir.DExternal)
		if !ok {
			continue
		}
		m := r.sourceOf(ext.Sym.Module)
		if by := r.implementsInGo(ext.Sym); by != nil {
			if by != m && !slices.Contains(needed, by) {
				needed = append(needed, by)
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
	for _, m := range needed {
		if err := checkNamesInGo(m); err != nil {
			return nil, err
		}
	}
	return needed, nil
}

// implementsInGo returns the module whose Go file has the function of an external, or nil. All Go files are one package, so that
// can be another module than the one of the external.
func (r *Result) implementsInGo(ext *symbol.Symbol) *modules.Module {
	name := codegen.CompanionName(ext)
	defines := func(m *modules.Module) bool {
		file := m.Companion
		if file == nil || definesInGo(file.Text, name) {
			return file != nil
		}
		if r.inGo[file] == nil {
			if r.inGo == nil {
				r.inGo = map[*modules.File]map[string]bool{}
			}
			r.inGo[file] = goDefinitions(file.Text)
		}
		return r.inGo[file][name]
	}
	if own := r.sourceOf(ext.Module); defines(own) {
		return own
	}
	if i := slices.IndexFunc(r.Source.Modules, defines); i >= 0 {
		return r.Source.Modules[i]
	}
	return nil
}

// checkNamesInGo makes sure that the Go file of a module can be a part of a program.
func checkNamesInGo(m *modules.Module) error {
	if m.Companion == nil || m.ID.Package == symbol.StdPackage {
		return nil
	}
	if err := codegen.CheckNamesInGo(m.Companion.Name, m.Companion.Text); err != nil {
		return errorf("%v", err)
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

// goDefinitions returns what a Go file defines: functions, variables, constants and types. If it is not correct, everything before the error counts, and go build
// says what is wrong.
func goDefinitions(text string) map[string]bool {
	names := map[string]bool{}
	if file, _ := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution); file != nil {
		for _, n := range codegen.GoDeclarations(file) {
			names[n.Name] = true
		}
	}
	return names
}
