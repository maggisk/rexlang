// Package resolve finds out what the names in a program mean.
//
// It takes the modules that package modules has loaded and returns them with a
// symbol next to every name, sorted by kind of declaration. After that, no part
// of the compiler looks up a name any more. Names that mean nothing, or more than
// one thing, are errors here.
//
// # Scopes
//
// From the outside to the inside:
//
//   - what is built into the language, and the Prelude
//   - the module: what it imports and what it defines at top level. These belong
//     together, so two different things with one name are an error
//   - a test, which can have imports of its own
//   - parameters, patterns and local definitions
//
// An inner name hides an outer one. Values (with constructors and trait methods),
// types and traits are three separate worlds: a record type and its constructor
// have the same name. An import by name brings in whatever has that name.
//
// Impls have no name and are not imported. They apply everywhere.
//
// Files:
//
//	resolve.go     the result, and how a program is resolved from start to end
//	scope.go       what is visible where, and how names are looked up
//	declare.go     imports, top-level names and exports
//	platform.go    what the files for one target have to define
//	expr.go        expressions, patterns and types
//	suggest.go     hints for names that were not found
//	order.go       which definitions depend on which
package resolve

import (
	"maps"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Program is a program in which every name is resolved.
type Program struct {
	Source  *modules.Program
	Modules []*Module // each after those that it imports
	Entries []*Module
	// Prelude holds what operators and string interpolation stand for, and what derived
	// impls are made of.
	Prelude Prelude
	Json    Json
	Endings Endings
}

// Endings holds what x <- e in a let is made of. A type and its constructors are nil in a program without
// their module. Then nothing has that type.
type Endings struct {
	Result, Ok, Err      *symbol.Symbol
	Maybe, Just, Nothing *symbol.Symbol
}

// needed looks for what the compiler itself uses of a module of the standard library. Something can be missing there while
// somebody changes that module.
type needed struct {
	all     table
	missing []string
}

func (n *needed) find(kind symbol.Kind, name string) *symbol.Symbol {
	s := n.all.of(kind)[name]
	if s == nil {
		n.missing = append(n.missing, name)
	}
	return s
}

func (n *needed) value(name string) *symbol.Symbol { return n.find(symbol.Value, name) }
func (n *needed) ty(name string) *symbol.Symbol    { return n.find(symbol.Type, name) }
func (n *needed) trait(name string) *symbol.Symbol { return n.find(symbol.Trait, name) }

// add notes what a module of the standard library has of that.
func (e *Endings) add(id *symbol.Module, n *needed) {
	switch {
	case id.IsStd("Maybe"):
		e.Maybe, e.Just, e.Nothing = n.ty("Maybe"), n.value("Just"), n.value("Nothing")
	case id.IsStd("Result"):
		e.Result, e.Ok, e.Err = n.ty("Result"), n.value("Ok"), n.value("Err")
	}
}

// Json holds what derived impls of Encode and Decode are made of. In a program without Std:Json all
// of it is nil, and without Std:Json.Decode everything from Decode on.
type Json struct {
	Encode, EncodeMethod    *symbol.Symbol // the trait and encode
	Json                    *symbol.Symbol // the type
	JNull, JStr, JArr, JObj *symbol.Symbol
	Maybe                   *symbol.Symbol // the type
	Optional, Apart         *symbol.Symbol // functions of Std:Json that only derived impls use

	Decode, DecoderMethod *symbol.Symbol // the trait and decoder
	Decoder, MakeDecoder  *symbol.Symbol // the type and its constructor
	DecodeError           *symbol.Symbol // the type
	Result, Ok            *symbol.Symbol // the type and a constructor
	DecodeString          *symbol.Symbol
	// Functions of Std:Json.Decode that only derived impls use
	Part, OptionalPart, Element, Exactly, TagOf, NoneOf *symbol.Symbol
}

// add notes what a module of the standard library has of that.
func (j *Json) add(id *symbol.Module, n *needed) {
	switch {
	case id.IsStd("Maybe"):
		j.Maybe = n.ty("Maybe")
	case id.IsStd("Result"):
		j.Result, j.Ok = n.ty("Result"), n.value("Ok")
	case id.IsStd("Json"):
		j.Encode, j.EncodeMethod, j.Json = n.trait("Encode"), n.value("encode"), n.ty("Json")
		j.JNull, j.JStr, j.JArr, j.JObj = n.value("JNull"), n.value("JStr"), n.value("JArr"), n.value("JObj")
		j.Optional, j.Apart = n.value("optional"), n.value("apart")
	case id.IsStd("Json.Decode"):
		j.Decode, j.DecoderMethod, j.DecodeString = n.trait("Decode"), n.value("decoder"), n.value("decodeString")
		j.Decoder, j.MakeDecoder, j.DecodeError = n.ty("Decoder"), n.value("Decoder"), n.ty("DecodeError")
		j.Part, j.OptionalPart, j.Element = n.value("part"), n.value("optionalPart"), n.value("element")
		j.Exactly, j.TagOf, j.NoneOf = n.value("exactly"), n.value("tagOf"), n.value("noneOf")
	}
}

// Prelude holds what the language itself refers to.
type Prelude struct {
	ID            *symbol.Module
	Eq, Ord, Show *symbol.Symbol // traits
	EqMethod      *symbol.Symbol // eq
	Compare       *symbol.Symbol // the method of Ord
	LT, EQ, GT    *symbol.Symbol // what it returns
	ShowMethod    *symbol.Symbol // show
	JoinReversed  *symbol.Symbol // joins texts, the last one first
}

// MethodOf returns the method of one of the traits.
func (p Prelude) MethodOf(trait *symbol.Symbol) *symbol.Symbol {
	switch trait {
	case p.Eq:
		return p.EqMethod
	case p.Ord:
		return p.Compare
	case p.Show:
		return p.ShowMethod
	}
	return nil
}

// prelude finds these in the Prelude.
func prelude(id *symbol.Module, n *needed) Prelude {
	return Prelude{
		ID: id,
		Eq: n.trait("Eq"), Ord: n.trait("Ord"), Show: n.trait("Show"),
		EqMethod: n.value("eq"), Compare: n.value("compare"), ShowMethod: n.value("show"),
		LT: n.value("LT"), EQ: n.value("EQ"), GT: n.value("GT"),
		JoinReversed: n.value("joinReversed"),
	}
}

// Module is a module in which every name is resolved.
type Module struct {
	ID     *symbol.Module
	Source *modules.Module
	// Imports are the modules it names in an import statement outside of tests,
	// and the Prelude. Card:decode counts as an import of Std:Json.Decode.
	Imports []*Module

	Types       []ast.TypeDecl
	Traits      []ast.TraitDecl
	Externals   []ast.ExternalDecl
	Impls       []ast.ImplDecl
	Definitions []*Definition
	Tests       []*Test   // only of an entry module
	Mentions    []Mention // only of an entry module, see mentions.go
	// Platforms has the declarations of definitions and externals that a file for one target has to have
	Platforms map[*symbol.Symbol]*ast.PlatformDecl

	exports table // what others can import
	all     table // what it defines, exported or not
	scope   moduleScope
}

// Definition is one name = body at top level.
type Definition struct {
	Sym       *symbol.Symbol // its name is _ if nothing can refer to it
	Pattern   string         // if it is the value of a pattern: what that looks like
	Body      ast.Expr
	Signature *ast.TypeAnnotation // or nil
	Exported  bool
	Line      int
}

// Label returns what to call a definition in an error message.
func (d *Definition) Label() string {
	if d.Pattern != "" {
		return d.Pattern
	}
	return d.Sym.Name
}

// Test is a test block.
type Test struct {
	Name    string
	Line    int
	Body    []ast.Expr
	Lines   []int // where each of Body starts
	Imports []*Module

	scope moduleScope
}

// Main returns what main stands for in a module, or nil. A program starts there,
// so it has to be from the module itself.
func (m *Module) Main() *symbol.Symbol { return m.scope.names.values["main"] }

// Hides reports whether the module uses the name of a trait for another one. Then
// it does not mean this one when it says nothing about the trait, as in Int:show.
func (m *Module) Hides(trait *symbol.Symbol) bool {
	s := m.scope.names.traits[trait.Name]
	return s != nil && s != trait
}

// TypesInScope returns the types that have a name in a module, such as Msg or
// A.Msg, apart from the built-in ones.
func (m *Module) TypesInScope() []*symbol.Symbol { return m.scope.types() }

// TypesInScope does the same for a test, which can have imports of its own.
func (t *Test) TypesInScope() []*symbol.Symbol { return t.scope.types() }

// Names returns what names mean in a module, for printing types.
func (m *Module) Names() types.Names { return m.scope }

// Names does the same for a test.
func (t *Test) Names() types.Names { return t.scope }

// Exports returns what other modules can import under a name: values, types and
// traits.
func (m *Module) Exports(name string) []*symbol.Symbol { return m.exports.named(name) }

// Resolve resolves the names in a program. An error is a *diag.Diagnostic or diag.Errors: a mistake in one module says
// nothing about those that do not import it.
func Resolve(source *modules.Program) (*Program, error) {
	p := &Program{Source: source}
	r := &resolver{program: p, modules: map[*modules.Module]*Module{}, methods: map[*symbol.Symbol]map[string]*symbol.Symbol{}}
	var errs []*diag.Diagnostic
	broken := map[*modules.Module]bool{} // those that have an error, or import something that has one
	isBroken := func(src *modules.Module) bool {
		for _, imported := range src.Imports {
			broken[src] = broken[src] || broken[imported]
		}
		return broken[src]
	}
	for _, src := range source.Modules {
		if isBroken(src) {
			continue
		}
		m := &Module{ID: src.ID, Source: src, exports: newTable(), all: newTable()}
		r.modules[src] = m
		p.Modules = append(p.Modules, m)
		r.enter(m)
		if err := r.module(); err != nil {
			errs = append(errs, src.ReportAll(err)...)
			broken[src] = true
			if src == source.Prelude {
				break
			}
			continue
		}
		m.scope = r.top
		n := &needed{all: m.all}
		p.Json.add(m.ID, n)
		p.Endings.add(m.ID, n)
		if src == source.Prelude {
			r.prelude = m
			// import Std:Prelude as P gives a name to what is built in, also where
			// the module has something else of that name
			for _, kind := range []symbol.Kind{symbol.Type, symbol.Trait, symbol.Value} {
				maps.Copy(m.exports.of(kind), builtins.of(kind))
			}
			p.Prelude = prelude(m.ID, n)
		}
		if len(n.missing) > 0 {
			err := errorAt(1, "the compiler uses '%s' of this module, so it has to be defined", n.missing[0])
			errs = append(errs, src.ReportAll(err)...)
			broken[src] = true
			if src == source.Prelude {
				break
			}
		}
	}
	// What only tests import comes after the module itself
	for _, src := range source.Entries {
		if isBroken(src) {
			continue
		}
		m := r.modules[src]
		p.Entries = append(p.Entries, m)
		r.enter(m)
		r.top = m.scope
		if r.tests(); len(r.errs) > 0 {
			errs = append(errs, src.ReportAll(r.problems())...)
		}
	}
	return p, diag.Together(errs)
}

// module resolves everything in a module but its tests.
func (r *resolver) module() error {
	decls, err := r.collect()
	if err != nil {
		return err
	}
	if r.imports(decls.imports); len(r.errs) > 0 {
		return r.problems()
	}
	if err := r.platforms(decls); err != nil {
		return err
	}
	if r.declare(decls); len(r.errs) > 0 {
		return r.problems()
	}
	if err := r.definePlatforms(decls); err != nil {
		return err
	}
	r.export(decls.exports)
	if r.bodies(); len(r.errs) > 0 {
		return r.problems()
	}
	return r.platformTypes(decls)
}
