package resolve

import (
	"fmt"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
)

// declarations holds the declarations of a module, sorted by kind.
type declarations struct {
	imports    []ast.Import
	exports    []ast.Export
	types      []ast.TypeDecl
	traits     []ast.TraitDecl
	externals  []ast.ExternalDecl
	platforms  []*ast.PlatformDecl
	signatures []ast.TypeAnnotation
	impls      []ast.ImplDecl
	lets       []ast.Let
	tests      []ast.TestDecl
}

// collect sorts the declarations of the module by kind.
func (r *resolver) collect() (*declarations, error) {
	d := &declarations{}
	for _, decl := range r.Source.Decls {
		switch e := decl.(type) {
		case ast.Import:
			d.imports = append(d.imports, e)
		case ast.Export:
			d.exports = append(d.exports, e)
		case ast.TypeDecl:
			d.types = append(d.types, e)
		case ast.TraitDecl:
			d.traits = append(d.traits, e)
		case ast.ExternalDecl:
			d.externals = append(d.externals, e)
		case ast.PlatformDecl:
			d.platforms = append(d.platforms, &e)
		case ast.TypeAnnotation:
			d.signatures = append(d.signatures, e)
		case ast.ImplDecl:
			d.impls = append(d.impls, e)
		case ast.TestDecl:
			d.tests = append(d.tests, e)
		case ast.Let:
			if e.InExpr != nil {
				return nil, errorAt(e.Line, "a top-level definition has no 'in': '%s' can be used everywhere in the module", e.Name)
			}
			if e.Signature != nil {
				d.signatures = append(d.signatures, *e.Signature)
			}
			d.lets = append(d.lets, e)
		case ast.LetRec:
			if e.InExpr != nil {
				return nil, errorAt(e.Line, "a top-level definition has no 'in': '%s' can be used everywhere in the module", e.Bindings[0].Name)
			}
			for _, b := range e.Bindings {
				if b.Signature != nil {
					d.signatures = append(d.signatures, *b.Signature)
				}
				d.lets = append(d.lets, ast.Let{Name: b.Name, NameAt: b.NameAt, Recursive: true, Exported: b.Exported, Body: b.Body, Line: b.Line})
			}
		default:
			return nil, errorAt(ast.LineOf(decl), "only declarations can stand at the top level of a module")
		}
	}
	return d, nil
}

// ---------------------------------------------------------------------------
// Imports
// ---------------------------------------------------------------------------

// imports brings in what the module imports at its top.
func (r *resolver) imports(imports []ast.Import) {
	if r.prelude != nil {
		r.Imports = append(r.Imports, r.prelude)
	}
	for _, imp := range imports {
		m := r.importModule(imp, func(s *symbol.Symbol, name string, line int) error {
			return r.add(s, name, origin{r.modules[r.Source.Imports[imp.Module]], line})
		})
		r.Imports = appendNew(r.Imports, m)
	}
}

func appendNew(list []*Module, m *Module) []*Module {
	for _, other := range list {
		if other == m {
			return list
		}
	}
	return append(list, m)
}

// importModule finds what an import statement brings in. bind adds one name.
func (r *resolver) importModule(imp ast.Import, bind func(s *symbol.Symbol, name string, line int) error) *Module {
	m := r.modules[r.Source.Imports[imp.Module]]
	r.top.imports = append(r.top.imports, importedNames{module: imp.Module, of: m, names: imp.Names, alias: imp.Alias})
	r.mentionModule(imp.ModuleAt, m)
	if imp.Alias != "" {
		r.mentionModule(imp.AliasAt, m)
		if other := r.top.aliases[imp.Alias]; other != nil && other != m {
			r.report(errorAt(imp.Line, "two modules are imported as %s: %s and %s", imp.Alias, other.ID, m.ID), imp.Line, imp.AliasAt)
		}
		r.top.aliases[imp.Alias] = m
		return m
	}
	for i, name := range imp.Names {
		at := imp.NamesAt[i]
		line := int(at.Line)
		symbols := m.exports.named(name)
		if len(symbols) == 0 {
			r.report(r.notExported(m, symbol.Value, name, line), line, at)
		}
		for _, s := range symbols {
			r.mention(at, s)
		}
		for _, s := range symbols {
			if err := bind(s, name, line); err != nil {
				r.report(err, line, at)
				break
			}
		}
	}
	return m
}

// ---------------------------------------------------------------------------
// The names of a module
// ---------------------------------------------------------------------------

// add makes a name visible in the whole module. It is an error if that name
// already stands for something else.
func (r *resolver) add(s *symbol.Symbol, name string, from origin) error {
	names := r.top.names.of(s.Kind)
	if other := names[name]; other != nil && other != s {
		return r.clash(name, other, r.top.origins[other], s, from)
	}
	names[name] = s
	if _, seen := r.top.origins[s]; !seen {
		r.top.origins[s] = from
	}
	return nil
}

// define adds something that the module itself declares. Something called _ can
// be defined any number of times, since nothing can refer to it.
func (r *resolver) define(kind symbol.Kind, name string, owner *symbol.Symbol, line int, at diag.Span) *symbol.Symbol {
	s := &symbol.Symbol{Name: name, Kind: kind, Module: r.ID, Owner: owner, Line: line, At: at}
	if name == "_" {
		return s
	}
	r.all.of(kind)[name] = s
	if err := r.add(s, name, origin{nil, line}); err != nil {
		r.report(err, line, diag.Span{})
	}
	return s
}

// clash explains that two things of a module have the same name.
func (r *resolver) clash(name string, first *symbol.Symbol, a origin, second *symbol.Symbol, b origin) error {
	at := r.Source.LineFrom(b.line, a.line)
	if a.from != nil && b.from != nil {
		module := r.spelling(b.from)
		alias := r.top.freeAlias(module, nil)
		return errorAt(b.line, "'%s' is imported from %s (%s) and from %s, and they are not the same. Give one of the modules a name, as in: import %s as %s. Then write %s.%s",
			name, a.from.ID, at, b.from.ID, module, alias, alias, name)
	}
	if a.from != nil {
		module := r.spelling(a.from)
		alias := r.top.freeAlias(module, nil)
		return errorAt(b.line, "%s, so %s needs another name. Or give the module a name, as in: import %s as %s. Then %s.%s is the imported one",
			r.importedFrom(name, a, b.line), whatIs(second), module, alias, alias, name)
	}
	switch {
	case first.Kind == symbol.Type && second.Kind == symbol.Type:
		return errorAt(b.line, "duplicate type '%s' (first defined at %s)", name, at)
	case first.Kind == symbol.Trait && second.Kind == symbol.Trait:
		return errorAt(b.line, "duplicate trait '%s' (first defined at %s)", name, at)
	case first.Kind == symbol.Constructor && second.Kind == symbol.Constructor && first.Owner == second.Owner:
		return errorAt(b.line, "the type %s has two constructors called '%s'", first.Owner.Name, name)
	case first.Kind == symbol.Constructor && second.Kind == symbol.Constructor:
		return errorAt(b.line, "the types %s and %s both have a constructor called '%s'", first.Owner.Name, second.Owner.Name, name)
	case first.Kind == symbol.Method && second.Kind == symbol.Method && first.Owner == second.Owner:
		return errorAt(b.line, "the trait %s has two methods called '%s'", first.Owner.Name, name)
	case first.Kind == symbol.Method && second.Kind == symbol.Method:
		return errorAt(b.line, "the traits %s and %s both have a method called '%s', so one of them needs another name (the first is at %s)", first.Owner.Name, second.Owner.Name, name, at)
	case first.Kind == symbol.Method:
		return errorAt(b.line, "'%s' is already a method of the trait %s (%s), so this definition needs another name", name, first.Owner.Name, at)
	}
	return errorAt(b.line, "duplicate top-level definition '%s' (first defined at %s)", name, at)
}

// importedFrom says which import brought in a name, for a message about another line.
func (r *resolver) importedFrom(name string, from origin, here int) string {
	return fmt.Sprintf("'%s' is imported from %s (%s)", name, from.from.ID, r.Source.LineFrom(here, from.line))
}

func whatIs(s *symbol.Symbol) string {
	switch s.Kind {
	case symbol.Type:
		return "this type"
	case symbol.Trait:
		return "this trait"
	case symbol.Constructor:
		return "this constructor of the type " + s.Owner.Name
	case symbol.Method:
		return "this method of the trait " + s.Owner.Name
	}
	return "this definition"
}

// spelling returns what this module writes to import another one.
func (r *resolver) spelling(m *Module) string {
	for _, imp := range r.top.imports {
		if imp.of == m {
			return imp.module
		}
	}
	return m.ID.String()
}

// declare gives everything that the module declares a symbol. The names inside of
// the declarations are resolved later, because they can refer to each other.
func (r *resolver) declare(d *declarations) {
	for _, t := range d.types {
		t.Sym = r.define(symbol.Type, t.Name, nil, t.Line, t.NameAt)
		ctors := make([]ast.CtorDef, len(t.Ctors))
		for i, c := range t.Ctors {
			c.Sym = r.define(symbol.Constructor, c.Name, t.Sym, t.Line, c.NameAt)
			ctors[i] = c
		}
		t.Ctors = ctors
		if t.RecordFields != nil {
			t.RecordCtor = r.define(symbol.Constructor, t.Name, t.Sym, t.Line, t.NameAt)
		}
		r.Types = append(r.Types, t)
	}
	for _, t := range d.traits {
		t.Sym = r.define(symbol.Trait, t.Name, nil, t.Line, t.NameAt)
		methods := make([]ast.TraitMethod, len(t.Methods))
		r.methods[t.Sym] = map[string]*symbol.Symbol{}
		for i, m := range t.Methods {
			m.Sym = r.define(symbol.Method, m.Name, t.Sym, m.Line, m.NameAt)
			r.methods[t.Sym][m.Name] = m.Sym
			methods[i] = m
		}
		t.Methods = methods
		r.Traits = append(r.Traits, t)
	}
	for _, e := range d.externals {
		e.Sym = r.define(symbol.External, e.Name, nil, e.Line, e.NameAt)
		r.Externals = append(r.Externals, e)
	}
	byName := map[string]*Definition{}
	for _, l := range d.lets {
		s := r.define(symbol.Value, l.Name, nil, l.Line, l.NameAt)
		def := &Definition{Sym: s, Pattern: l.Pattern, Body: l.Body, Exported: l.Exported, Line: l.Line}
		r.Definitions = append(r.Definitions, def)
		byName[l.Name] = def
	}
	delete(byName, "_")
	for _, s := range d.signatures {
		def := byName[s.Name]
		if def == nil {
			r.report(errorAt(s.Line, "there is a signature for '%s', but no definition%s", s.Name, didYouMean(s.Name, keys(byName))), s.Line, diag.Span{})
			continue
		}
		if def.Signature != nil {
			r.report(errorAt(s.Line, "'%s' has two signatures (the first one is at %s)", s.Name, r.Source.LineFrom(s.Line, def.Signature.Line)), s.Line, diag.Span{})
			continue
		}
		def.Signature = &s
	}
	r.Impls = d.impls
	tests := map[string]int{}
	for _, t := range d.tests {
		if line, ok := tests[t.Name]; ok {
			r.report(errorAt(t.Line, "duplicate test name '%s' (first defined at %s)", t.Name, r.Source.LineFrom(t.Line, line)), t.Line, diag.Span{})
			continue
		}
		tests[t.Name] = t.Line
		if r.Source.Entry {
			r.Tests = append(r.Tests, &Test{Name: t.Name, Line: t.Line, Body: t.Body, Lines: t.Lines})
		}
	}
}

// export works out what others can import.
func (r *resolver) export(lists []ast.Export) {
	add := func(s *symbol.Symbol) { r.exports.of(s.Kind)[s.Name] = s }
	opaque := map[*symbol.Symbol]bool{}
	for _, t := range r.Types {
		if !t.Exported {
			continue
		}
		add(t.Sym)
		if t.Opaque {
			opaque[t.Sym] = true
			continue
		}
		for _, c := range t.Ctors {
			add(c.Sym)
		}
		if t.RecordCtor != nil {
			add(t.RecordCtor)
		}
	}
	for _, t := range r.Traits {
		if t.Exported {
			add(t.Sym)
			for _, m := range t.Methods {
				add(m.Sym)
			}
		}
	}
	for _, e := range r.Externals {
		if e.Exported {
			add(e.Sym)
		}
	}
	for _, d := range r.Definitions {
		if d.Exported && d.Sym.Name != "_" {
			add(d.Sym)
		}
	}
	for _, list := range lists {
		for i, name := range list.Names {
			found := false
			for _, kind := range []symbol.Kind{symbol.Type, symbol.Trait, symbol.Value} {
				s := r.find(kind, name)
				if s == nil {
					continue
				}
				if s.Kind == symbol.Constructor && opaque[s.Owner] {
					if found {
						continue // the name is meant for the type
					}
					found = true
					r.report(errorAt(list.Line, "this exports '%s', but that is a constructor of %s, which is opaque", name, s.Owner.Name), list.Line, diag.Span{})
					continue
				}
				found = true
				r.exports.of(kind)[name] = s
				r.mention(list.NamesAt[i], s)
				for _, d := range r.Definitions {
					if d.Sym == s {
						d.Exported = true
					}
				}
			}
			if !found {
				r.report(errorAt(list.Line, "this exports '%s', but the module has nothing of that name%s", name, didYouMean(name, r.all.names())), list.Line, diag.Span{})
			}
		}
	}
}

// notExported is the error for a name that a module does not export.
func (r *resolver) notExported(m *Module, kind symbol.Kind, name string, line int) error {
	err := diag.Errorf(nameError, line, "%s", r.whyNotExported(m, kind, name))
	_, only := r.fileOf(line)
	err.NotHere = only == "" // if the other target accepts this line, it has the name
	return err
}

func (r *resolver) whyNotExported(m *Module, kind symbol.Kind, name string) string {
	message := fmt.Sprintf("'%s' is not exported by module '%s'", name, m.ID)
	if len(m.exports.named(name)) > 0 {
		return message + fmt.Sprintf(" as a %s", kindName(kind))
	}
	if own := m.all.named(name); len(own) > 0 {
		if s := own[0]; s.Kind == symbol.Constructor && m.exports.types[s.Owner.Name] == s.Owner {
			return message + fmt.Sprintf(": it is a constructor of %s, which is opaque", s.Owner.Name)
		}
		return message + ". It exists there, but has no 'export'"
	}
	return message + didYouMean(name, m.exports.names())
}
