package typechecker

import (
	"maps"

	"github.com/maggisk/rexlang/internal/types"
)

// TypeEnv gives the types of the names a module can use at its top level.
type TypeEnv map[string]types.Scheme

// binding is what a name stands for.
type binding struct {
	scheme types.Scheme
	ctor   *Ctor  // when it is a constructor
	trait  string // when it is a trait method: the trait
	todo   bool   // when it is the builtin todo

	// An expression that mentions the name can create something like an actor: a
	// place that accepts and hands out values of one type. See define.go.
	makesCells bool

	// The traits that its variables need are not all known yet, because the
	// module is not finished. See requirements.go.
	open bool
}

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
	Name   string
	Params []string
	Kind   typeKind
	Ctors  []*Ctor
	Alias  types.Type // what an alias stands for, in terms of Params
	Line   int

	Opaque  bool // other modules may name the type but not look inside
	Private bool // this is the view of such a module

	// What its values are made of, in terms of Params. See analyzeTypes.
	holdsFunction bool
	uses          []usage
}

// Ctor is a constructor. Args is in terms of the Params of its type.
type Ctor struct {
	Name   string
	Type   *TypeInfo // nil for a literal, which has too many siblings to list
	Args   []types.Type
	Fields []string // the names of Args, for a record
}

// applied returns the type with the given arguments.
func (t *TypeInfo) applied(args []types.Type) types.Type {
	return types.TCon{Name: t.Name, Args: args}
}

// substitution gives each type parameter a value.
func (t *TypeInfo) substitution(args []types.Type) map[string]types.Type {
	s := make(map[string]types.Type, len(t.Params))
	for i, p := range t.Params {
		if i < len(args) {
			s[p] = args[i]
		}
	}
	return s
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
	Name    string
	Param   string
	Methods []traitMethod
}

type traitMethod struct {
	name   string
	scheme types.Scheme

	// What it returns can accept something of a type variable, or contains the
	// parameter of the trait. Either way, an impl can hand out a cell.
	makesCells   bool
	returnsParam bool
}

func (t *Trait) method(name string) (traitMethod, bool) {
	for _, m := range t.Methods {
		if m.name == name {
			return m, true
		}
	}
	return traitMethod{}, false
}

// declarations holds what a module knows besides the types of names.
type declarations struct {
	types     map[string]*TypeInfo
	traits    map[string]*Trait
	instances map[string]*instance // by instanceKey
	modules   map[string]*Module   // imported modules by alias

	withField map[string][]*TypeInfo // records by field name, or nil when out of date
}

func newDeclarations() declarations {
	return declarations{
		types:     map[string]*TypeInfo{},
		traits:    map[string]*Trait{},
		instances: map[string]*instance{},
		modules:   map[string]*Module{},
	}
}

func (d *declarations) clone() declarations {
	return declarations{
		types:     maps.Clone(d.types),
		traits:    maps.Clone(d.traits),
		instances: maps.Clone(d.instances),
		modules:   maps.Clone(d.modules),
	}
}

// merge adds what a module declares or has imported itself.
func (d *declarations) merge(m *Module) {
	maps.Copy(d.types, m.types)
	maps.Copy(d.traits, m.traits)
	maps.Copy(d.instances, m.instances)
	d.withField = nil
}

// ---------------------------------------------------------------------------
// Local names
// ---------------------------------------------------------------------------

// scope holds the local names that are visible. Binding a name hides an outer
// one until the scope is reset to a mark taken before.
type scope struct {
	names  map[string]*binding
	hidden []hiddenName
}

type hiddenName struct {
	name string
	old  *binding
}

func (s *scope) mark() int { return len(s.hidden) }

func (s *scope) bind(name string, b *binding) {
	if name == "_" {
		return
	}
	if s.names == nil {
		s.names = map[string]*binding{}
	}
	s.hidden = append(s.hidden, hiddenName{name, s.names[name]})
	s.names[name] = b
}

func (s *scope) reset(mark int) {
	for i := len(s.hidden) - 1; i >= mark; i-- {
		if h := s.hidden[i]; h.old == nil {
			delete(s.names, h.name)
		} else {
			s.names[h.name] = h.old
		}
	}
	s.hidden = s.hidden[:mark]
}
