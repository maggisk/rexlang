package compile

import (
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"sync"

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

// companionFor returns the file that implements the externals of a module on a target, or nil. That can also be the target which the program is not for.
func (r *Result) companionFor(target string, m *modules.Module) *modules.File {
	if target == r.Target {
		return m.Companion
	}
	if m.CompanionName == "" { // it has no externals, or it is in the standard library
		return nil
	}
	file, isKnown := r.others[m]
	if !isKnown {
		ending := map[string]string{"native": ".go", "browser": ".mjs"}[target]
		if text, err := os.ReadFile(nextTo(m, ending)); err == nil {
			file = &modules.File{Text: string(text)}
		}
		if r.others == nil {
			r.others = map[*modules.Module]*modules.File{}
		}
		r.others[m] = file
	}
	return file
}

// implementsInGo returns the module whose Go file has the function of an external, or nil. All Go files are one package, so that
// can be another module than the one of the external.
func (r *Result) implementsInGo(ext *symbol.Symbol) *modules.Module {
	name := codegen.CompanionName(ext)
	defines := func(m *modules.Module) bool {
		file := r.companionFor("native", m)
		if file == nil {
			return false
		}
		names, isKnown := r.inGo[file]
		if !isKnown {
			names = goNamesOf(file.Text)
			if r.inGo == nil {
				r.inGo = map[*modules.File]goNames{}
			}
			r.inGo[file] = names
		}
		return names.usual[name] || names.all()[name]
	}
	if own := r.sourceOf(ext.Module); defines(own) {
		return own
	}
	if i := slices.IndexFunc(r.Source.Modules, defines); i >= 0 {
		return r.Source.Modules[i]
	}
	return nil
}

// exportsInJS reports whether the JavaScript file of a module has the function of an external.
func (r *Result) exportsInJS(ext *symbol.Symbol) bool {
	file := r.companionFor("browser", r.sourceOf(ext.Module))
	if file == nil {
		return false
	}
	if r.inJS[file] == nil {
		if r.inJS == nil {
			r.inJS = map[*modules.File]func(string) bool{}
		}
		r.inJS[file] = codegen.JSExportNames(file.Text)
	}
	return r.inJS[file](ext.Name)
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

// goNames is what a Go file defines: functions, variables, constants and types.
type goNames struct {
	usual map[string]bool        // what a line starts with, such as func name. Finding these is much faster than parsing the file
	all   func() map[string]bool // what a parser finds
}

var goDefinition = regexp.MustCompile(`(?m)^(?:func|var|const) ([\pL\pN_]+)`)

func goNamesOf(text string) goNames {
	names := goNames{map[string]bool{}, sync.OnceValue(func() map[string]bool { return goDefinitions(text) })}
	for _, found := range goDefinition.FindAllStringSubmatch(text, -1) {
		names.usual[found[1]] = true
	}
	return names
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
