package resolve

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/parser"
	"github.com/maggisk/rexlang/internal/stdlib"
	"github.com/maggisk/rexlang/internal/symbol"
)

func didYouMean(name string, known []string) string { return diag.DidYouMean(name, known) }

// hint says what to do about a name that means nothing: the import that is
// missing, or the name that was meant.
func (r *resolver) hint(kind symbol.Kind, name string) string {
	// What the module already imports something of comes first, and an import that
	// can have one more name before one that gives the module a name
	imports := slices.Clone(r.top.imports)
	slices.SortStableFunc(imports, func(a, b importedNames) int { return min(len(a.alias), 1) - min(len(b.alias), 1) })
	for _, imp := range imports {
		if has(imp.of, kind, name) {
			how := imp.withName(name)
			if imp.alias == "" && !r.top.isFree(name, imp.of) {
				how = "write: " + r.asModule(imp.module, name)
			}
			return fmt.Sprintf(". To use the one of %s, %s", imp.of.ID, how)
		}
		if t := imp.of.exports.types[name]; t != nil && kind != symbol.Trait && r.isOpaque(t) {
			return fmt.Sprintf(". The type %s is opaque: only the module that defines it, %s, can look inside or create values", name, t.Module)
		}
	}
	if first, _ := utf8.DecodeRuneInString(name); unicode.IsUpper(first) {
		if found := r.elsewhere(kind, name); len(found) > 0 {
			how := fmt.Sprintf("import %s (%s)", found[0].module, name)
			if !found[0].free {
				how = r.asModule(found[0].module, name)
			}
			where := ""
			if r.top.inTest {
				where = " at the start of the test" // at the top it could be a circle
			}
			if len(found) == 1 {
				return fmt.Sprintf(". There is one in %s. To use it, write%s: %s", found[0].module, where, how)
			}
			modules := make([]string, len(found))
			for i, f := range found {
				modules[i] = f.module
			}
			return fmt.Sprintf(". %s each have one. Import the one you mean%s, as in: %s", joinAnd(modules), where, how)
		}
	}
	similar := didYouMean(name, r.visible(kind))
	if kind == symbol.Value {
		return similar + r.inLibrary(name, similar != "")
	}
	return similar
}

// usual has the modules of the standard library that most programs use. They come first where several have
// something.
var usual = []string{"List", "String", "Maybe", "Result", "Map", "Math", "IO"}

// inLibrary says how to import a function that modules of the standard library have. also is for one that
// comes after another hint.
func (r *resolver) inLibrary(name string, also bool) string {
	var modules, imports []string
	for _, module := range append(slices.Clone(usual), stdlib.Modules()...) {
		full := symbol.StdPackage + ":" + module
		if slices.Contains(modules, full) || !exportsName(r.library(module), symbol.Value, name) {
			continue
		}
		modules = append(modules, full)
		imports = append(imports, fmt.Sprintf("import %s (%s)", full, name))
	}
	there, where := ". There is", ""
	if also {
		there = " There is also"
	}
	if r.top.inTest {
		where = " at the start of the test"
	}
	const most = 3
	switch {
	case len(modules) == 0:
		return ""
	case len(modules) == 1:
		return fmt.Sprintf("%s one in %s. To use it, write%s: %s", there, modules[0], where, imports[0])
	case len(modules) <= most:
		there += " one in " + joinAnd(modules)
	default:
		there += fmt.Sprintf(" one in %d modules of the standard library, such as these", len(modules))
		imports = imports[:most]
	}
	return fmt.Sprintf("%s. Import the one you mean%s:\n\n    %s", there, where, strings.Join(imports, "\n    "))
}

// asModule says how to use something of a module if its name means something else
// here already.
func (r *resolver) asModule(module, name string) string {
	alias := r.top.freeAlias(module, nil)
	return fmt.Sprintf("import %s as %s. Then write %s.%s", module, alias, alias, name)
}

// withName says how to use another name of an imported module.
func (imp importedNames) withName(name string) string {
	if imp.alias != "" {
		return "write " + imp.alias + "." + name
	}
	names := slices.DeleteFunc(slices.Clone(imp.names), func(n string) bool { return n == name })
	return fmt.Sprintf("add it to the import: import %s (%s)", imp.module, strings.Join(append([]string{name}, names...), ", "))
}

// has reports whether a module exports something of a kind.
func has(m *Module, kind symbol.Kind, name string) bool {
	s := m.exports.of(kind)[name]
	return s != nil && (kind != symbol.Constructor || s.Kind == symbol.Constructor)
}

// source is a module that has something, the way that this one writes it. free
// says whether it can be imported by name.
type source struct {
	module string
	free   bool
}

// elsewhere returns the modules that export something and that this module could
// import, the way that it would write them: others of the program, or else of the
// standard library.
func (r *resolver) elsewhere(kind symbol.Kind, name string) []source {
	var found []source
	for _, m := range r.program.Modules {
		if m == r.Module || m == r.prelude || !has(m, kind, name) {
			continue
		}
		if spelling := r.Source.Spelling(m.Source); spelling != "" {
			found = append(found, source{spelling, r.top.isFree(name, m)})
		}
	}
	if len(found) > 0 {
		return found
	}
	for _, module := range stdlib.Modules() {
		decls := r.library(module)
		if !exportsName(decls, kind, name) {
			continue
		}
		free := true
		for _, k := range []symbol.Kind{symbol.Type, symbol.Trait, symbol.Constructor} {
			free = free && (r.top.Meaning(k, name) == nil || !exportsName(decls, k, name))
		}
		found = append(found, source{symbol.StdPackage + ":" + module, free})
	}
	return found
}

// library returns the declarations of a module of the standard library, for the target of the program. The
// module does not have to be a part of that.
func (r *resolver) library(module string) []ast.Expr {
	if module == symbol.PreludePath {
		return nil
	}
	var decls []ast.Expr
	for _, target := range []string{"", "." + r.program.Source.Target} {
		if text, ok := stdlib.ReadFile(strings.ReplaceAll(module, ".", "/") + target + ".rex"); ok {
			more, _ := parser.Parse(text)
			decls = append(decls, more...)
		}
	}
	return decls
}

// exportsName reports whether a module that is not part of the program exports something of a kind.
func exportsName(decls []ast.Expr, kind symbol.Kind, name string) bool {
	for _, decl := range decls {
		switch d := decl.(type) {
		case ast.TypeDecl:
			if !d.Exported {
				continue
			}
			if kind == symbol.Type && d.Name == name {
				return true
			}
			if kind != symbol.Type && kind != symbol.Trait && !d.Opaque {
				if d.RecordFields != nil && d.Name == name || slices.ContainsFunc(d.Ctors, func(c ast.CtorDef) bool { return c.Name == name }) {
					return true
				}
			}
		case ast.TraitDecl:
			if d.Exported && kind == symbol.Trait && d.Name == name {
				return true
			}
			if d.Exported && kind == symbol.Value && slices.ContainsFunc(d.Methods, func(m ast.TraitMethod) bool { return m.Name == name }) {
				return true
			}
		case ast.Let:
			if d.Exported && kind == symbol.Value && d.Name == name {
				return true
			}
		case ast.LetRec:
			if kind == symbol.Value && slices.ContainsFunc(d.Bindings, func(b ast.LetRecBinding) bool { return b.Exported && b.Name == name }) {
				return true
			}
		case ast.ExternalDecl:
			if d.Exported && kind == symbol.Value && d.Name == name {
				return true
			}
		case ast.PlatformDecl:
			if d.Exported && kind == symbol.Value && d.Name == name {
				return true
			}
		case ast.Export:
			if kind == symbol.Value && slices.Contains(d.Names, name) {
				return true
			}
		}
	}
	return false
}

// visible returns the names of a kind that can be used here.
func (r *resolver) visible(kind symbol.Kind) []string {
	var names []string
	add := func(part map[string]*symbol.Symbol) {
		for name, s := range part {
			if kind != symbol.Constructor || s.Kind == symbol.Constructor {
				names = append(names, name)
			}
		}
	}
	add(r.top.names.of(kind))
	if r.prelude != nil {
		add(r.prelude.exports.of(kind))
	}
	add(builtins.of(kind))
	if kind == symbol.Value {
		add(r.locals.names)
	}
	return names
}

func joinAnd(words []string) string {
	last := len(words) - 1
	return strings.Join(words[:last], ", ") + " and " + words[last]
}
