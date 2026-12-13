package typechecker

import (
	"maps"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// binding is the type of something that a name can stand for.
type binding struct {
	scheme types.Scheme
	ctor   *Ctor // when it is a constructor

	// For a definition: how many parameters it has in the source. A constant, which
	// has none, can be worked out again for each use. repeats says that this does
	// something, see values.go
	parameters int
	repeats    bool

	// An expression that mentions the name can create something like an actor: a
	// place that accepts and hands out values of one type. See cells.go.
	makesCells *cellSource

	// The traits that its parameters need are not all known yet, because the
	// module is not finished. Until then, inside has what stands for each of
	// the parameters in the definition itself. See requirements.go. If others
	// were inferred together with it, group has what stands for the parameters of
	// all of them.
	inside []types.Type
	group  []*types.Param

	// For a definition that is being inferred, where it is mentioned in its own body
	// and in those of the others in its group. All of these have the same type,
	// which only becomes general afterwards.
	mentions *[]*core.Var
}

// open reports whether some constraints can still be missing.
func (b *binding) open() bool { return b.inside != nil }

// ---------------------------------------------------------------------------
// Types, traits and impls
// ---------------------------------------------------------------------------

type typeKind int

const (
	dataType     typeKind = iota // has constructors. The built-in types are like that too
	recordType                   // has one constructor, whose arguments are its fields
	aliasType                    // another name for a type
	externalType                 // values come from the host language
)

// TypeInfo describes a declared or built-in type.
type TypeInfo struct {
	Sym    *symbol.Symbol
	Params []*types.Param
	Kind   typeKind
	Ctors  []*Ctor
	Alias  types.Type // what an alias stands for, in terms of Params

	Opaque bool // other modules may name the type but not look inside
	line   int  // where it is declared

	// What its values are made of, in terms of Params. See analyzeTypes.
	holdsFunction bool
	uses          []usage
}

// Ctor is a constructor. Args is in terms of the Params of its type.
type Ctor struct {
	Name   string
	sym    *symbol.Symbol // nil if it is built in, such as a literal
	Type   *TypeInfo      // nil for a literal, which has too many siblings to list
	Args   []types.Type
	Fields []string // the names of Args, for a record
}

// applied returns the type with the given arguments.
func (t *TypeInfo) applied(args []types.Type) types.Type {
	return types.TCon{Sym: t.Sym, Args: args}
}

func (t *TypeInfo) isRecord() bool { return t.Kind == recordType }

// field returns the index of a record's field.
func (t *TypeInfo) field(name string) (int, bool) {
	if t.isRecord() {
		for i, f := range t.Ctors[0].Fields {
			if f == name {
				return i, true
			}
		}
	}
	return 0, false
}

// Trait is a declared trait.
type Trait struct {
	Sym     *symbol.Symbol
	Methods []traitMethod
}

// traitMethod is a method of a trait. The first parameter of its type is the one
// of the trait, and the first constraint says that it has the trait.
type traitMethod struct {
	sym    *symbol.Symbol
	scheme types.Scheme
}

// self returns the type parameter that stands for the type of the impl.
func (m traitMethod) self() *types.Param { return m.scheme.Params[0] }

func (t *Trait) method(name string) (traitMethod, bool) {
	for _, m := range t.Methods {
		if m.sym.Name == name {
			return m, true
		}
	}
	return traitMethod{}, false
}

// instanceKey is what impls are found by.
type instanceKey struct {
	trait  *symbol.Symbol
	target types.Target
}

// knowledge is what a module knows about types apart from names: the traits and
// impls that it declares, and those of the modules that it imports, directly or
// through others. Every type and trait that an expression in the module can have
// to do with is declared in one of them, and an impl stands next to its type or
// trait. So other modules of the program cannot change what a module means.
type knowledge struct {
	traits    map[*symbol.Symbol]*Trait
	instances map[instanceKey]*instance
	// The methods of which some impl does something before it has all arguments, with
	// the number of arguments that it takes for that. See findEarly
	early map[*symbol.Symbol]int
}

func newKnowledge() knowledge {
	return knowledge{map[*symbol.Symbol]*Trait{}, map[instanceKey]*instance{}, map[*symbol.Symbol]int{}}
}

func (k knowledge) clone() knowledge {
	return knowledge{maps.Clone(k.traits), maps.Clone(k.instances), maps.Clone(k.early)}
}

func (k knowledge) add(other knowledge) {
	maps.Copy(k.traits, other.traits)
	maps.Copy(k.instances, other.instances)
	for method, args := range other.early {
		k.noteEarly(method, args)
	}
}

// noteEarly notes that an impl of a method does something once it has that many
// arguments. It reports whether that was not known.
func (k knowledge) noteEarly(method *symbol.Symbol, args int) bool {
	if known, ok := k.early[method]; ok && known <= args {
		return false
	}
	k.early[method] = args
	return true
}

// ---------------------------------------------------------------------------
// What exists without any declaration
// ---------------------------------------------------------------------------

// builtinTypes describes the types that are built into the language.
var builtinTypes = func() map[*symbol.Symbol]*TypeInfo {
	infos := map[*symbol.Symbol]*TypeInfo{}
	for _, s := range []*symbol.Symbol{symbol.Int, symbol.Float, symbol.String, symbol.Bool, symbol.Unit, symbol.Never} {
		infos[s] = &TypeInfo{Sym: s}
	}
	infos[symbol.List] = &TypeInfo{Sym: symbol.List, Params: []*types.Param{{Name: "a"}}, uses: []usage{gives | holds}}
	return infos
}()

// builtinValues gives the types of the functions that are built into the
// language.
var builtinValues = func() map[*symbol.Symbol]*binding {
	bindings := map[*symbol.Symbol]*binding{}
	for s, scheme := range core.Builtins {
		bindings[s] = &binding{scheme: scheme}
	}
	return bindings
}()

// builtinKnowledge has the trait of numbers.
var builtinKnowledge = func() knowledge {
	k := newKnowledge()
	num := &Trait{Sym: symbol.Num}
	k.traits[symbol.Num] = num
	for _, s := range []*symbol.Symbol{symbol.Int, symbol.Float} {
		target := types.Target{Type: s}
		k.instances[instanceKey{symbol.Num, target}] = &instance{trait: num, target: target}
	}
	return k
}()
