package resolve

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// table holds symbols by name.
type table struct {
	values, types, traits map[string]*symbol.Symbol
}

func newTable() table {
	return table{map[string]*symbol.Symbol{}, map[string]*symbol.Symbol{}, map[string]*symbol.Symbol{}}
}

// of returns the part of a table where symbols of a kind are.
func (t table) of(kind symbol.Kind) map[string]*symbol.Symbol {
	switch kind {
	case symbol.Type:
		return t.types
	case symbol.Trait:
		return t.traits
	}
	return t.values
}

// named returns everything with a name.
func (t table) named(name string) []*symbol.Symbol {
	var found []*symbol.Symbol
	for _, part := range []map[string]*symbol.Symbol{t.types, t.traits, t.values} {
		if s := part[name]; s != nil {
			found = append(found, s)
		}
	}
	return found
}

func (t table) names() []string {
	var names []string
	for _, part := range []map[string]*symbol.Symbol{t.types, t.traits, t.values} {
		for name := range part {
			names = append(names, name)
		}
	}
	return names
}

// builtins holds what exists without any declaration.
var builtins = func() table {
	t := newTable()
	for _, s := range []*symbol.Symbol{
		symbol.Int, symbol.Float, symbol.String, symbol.Bool, symbol.Unit, symbol.List, symbol.Num,
		symbol.Not, symbol.Error, symbol.Todo, symbol.ShowInt, symbol.ShowFloat,
	} {
		t.of(s.Kind)[s.Name] = s
	}
	return t
}()

// resolver holds the state of resolving a program, and the module that it is at.
type resolver struct {
	program *Program
	modules map[*modules.Module]*Module
	prelude *Module                                      // nil while it is being resolved itself
	methods map[*symbol.Symbol]map[string]*symbol.Symbol // of each trait

	*Module
	top     moduleScope
	locals  scope
	testing *Test // or nil outside of tests

	errs  []*diag.Diagnostic // of the module or its tests
	noted map[string]bool    // the messages of those in the current declaration, see report
}

// moduleScope is what a module can use at its top level.
type moduleScope struct {
	names   table
	origins map[*symbol.Symbol]origin
	aliases map[string]*Module
	// What the module imports by name, for hints
	imports []importedNames
	prelude *Module // or nil in the Prelude itself
	module  *Module // that this is the scope of
	program *Program
	inTest  bool // of that module
}

// Meaning returns what a name stands for, or nil. See types.Names.
func (s moduleScope) Meaning(kind symbol.Kind, name string) *symbol.Symbol {
	if found := s.names.of(kind)[name]; found != nil {
		return found
	}
	if s.prelude != nil {
		if found := s.prelude.exports.of(kind)[name]; found != nil {
			return found
		}
	}
	return builtins.of(kind)[name]
}

// Alias returns the name of something with that of a module in front, or "". See
// types.Names.
func (s moduleScope) Alias(sym *symbol.Symbol) string {
	for _, alias := range slices.Sorted(maps.Keys(s.aliases)) {
		if s.aliases[alias].exports.of(sym.Kind)[sym.Name] == sym {
			return alias + "." + sym.Name
		}
	}
	return ""
}

// Import returns how to get a name for something that another module exports. See
// types.Names.
func (s moduleScope) Import(sym *symbol.Symbol, taken map[string]bool) (types.Import, bool) {
	var from *Module
	spelling := ""
	for _, m := range s.program.Modules {
		if m == s.module || from != nil && m.ID != sym.Module || m.exports.of(sym.Kind)[sym.Name] != sym {
			continue
		}
		if !s.inTest && m.uses(s.module) {
			continue // that would be a circle
		}
		if written := s.module.Source.Spelling(m.Source); written != "" {
			from, spelling = m, written
		}
	}
	if from == nil {
		return types.Import{}, false
	}
	return types.Import{Module: spelling, Alias: s.freeAlias(spelling, taken), ByName: s.isFree(sym.Name, from), InTest: s.inTest}, true
}

// uses reports whether a module imports another one, directly or through others.
func (m *Module) uses(other *Module) bool {
	seen := map[*Module]bool{}
	var visit func(m *Module) bool
	visit = func(m *Module) bool {
		if seen[m] {
			return false
		}
		seen[m] = true
		return m == other || slices.ContainsFunc(m.Imports, visit)
	}
	return visit(m)
}

// isFree reports whether a name can be imported from a module. An import brings in
// whatever has the name, and none of that may have another meaning yet.
func (s moduleScope) isFree(name string, from *Module) bool {
	for _, exported := range from.exports.named(name) {
		if meaning := s.Meaning(exported.Kind, name); meaning != nil && meaning != exported {
			return false
		}
	}
	return true
}

// freeAlias returns a name for a module that no import gives to another one, and
// that is not taken: List for Std:List. module is what an import statement says.
func (s moduleScope) freeAlias(module string, taken map[string]bool) string {
	taken = maps.Clone(taken)
	if taken == nil {
		taken = map[string]bool{}
	}
	var collect func(decls []ast.Expr)
	collect = func(decls []ast.Expr) {
		for _, d := range decls {
			switch d := d.(type) {
			case ast.Import:
				if d.Module != module {
					taken[d.Alias] = true
				}
			case ast.TestDecl:
				collect(d.Body)
			}
		}
	}
	collect(s.module.Source.Decls)
	base := module[strings.LastIndexAny(module, ".:")+1:]
	alias := base
	for i := 2; taken[alias]; i++ {
		alias = fmt.Sprintf("%s%d", base, i)
	}
	return alias
}

// types returns the types that have a name in the scope, in a fixed order.
func (s moduleScope) types() []*symbol.Symbol {
	var found []*symbol.Symbol
	add := func(part map[string]*symbol.Symbol) {
		for _, t := range part {
			if !slices.Contains(found, t) {
				found = append(found, t)
			}
		}
	}
	add(s.names.types)
	for _, m := range s.aliases {
		add(m.exports.types)
	}
	slices.SortFunc(found, func(a, b *symbol.Symbol) int { return strings.Compare(a.Qualified(), b.Qualified()) })
	return found
}

// origin says where a module has a name from.
type origin struct {
	from *Module // or nil if it defines it itself
	line int
}

type importedNames struct {
	module string // as written
	of     *Module
	names  []string
	alias  string
}

func (r *resolver) enter(m *Module) {
	r.Module = m
	r.top = moduleScope{names: newTable(), origins: map[*symbol.Symbol]origin{}, aliases: map[string]*Module{}, prelude: r.prelude, module: m, program: r.program}
	r.locals = scope{}
	r.errs, r.noted = nil, nil
}

const nameError = "Name error"

func errorAt(line int, format string, args ...any) error {
	return diag.Errorf(nameError, line, format, args...)
}

// find returns what a name stands for at the top level of the module, or nil.
func (r *resolver) find(kind symbol.Kind, name string) *symbol.Symbol {
	return r.top.Meaning(kind, name)
}

// value returns what a name stands for in an expression: name or Alias.name.
func (r *resolver) value(name string, line int) (*symbol.Symbol, error) {
	if alias, member, ok := strings.Cut(name, "."); ok {
		return r.qualified(symbol.Value, alias, member, line)
	}
	if s := r.locals.names[name]; s != nil {
		return s, nil
	}
	if name == "_" {
		return nil, errorAt(line, "_ stands for a value that is not used, so it cannot be read. Give the value a name")
	}
	if s := r.find(symbol.Value, name); s != nil {
		return s, nil
	}
	return nil, errorAt(line, "unbound variable: %s%s", name, r.hint(symbol.Value, name))
}

// constructor returns the constructor with a name, in a pattern or in front of
// { field = ... }. what says what is missing if there is none.
func (r *resolver) constructor(name string, line int, what string) (*symbol.Symbol, error) {
	if alias, member, ok := strings.Cut(name, "."); ok {
		s, err := r.qualified(symbol.Constructor, alias, member, line)
		return s, err
	}
	if s := r.find(symbol.Constructor, name); s != nil && s.Kind == symbol.Constructor {
		return s, nil
	}
	if s := r.find(symbol.Type, name); s != nil && r.isOpaque(s) {
		return nil, r.opaque(s, line)
	}
	if r.find(symbol.Type, name) != nil && what == unknownRecord {
		return nil, errorAt(line, "%s is not a record type, so it cannot be written with braces", name)
	}
	return nil, errorAt(line, "%s: %s%s", what, name, r.hint(symbol.Constructor, name))
}

const (
	unknownConstructor = "unknown constructor"
	unknownRecord      = "unknown record type"
)

// typeOrTrait returns the type or trait with a name.
func (r *resolver) typeOrTrait(kind symbol.Kind, name string, line int) (*symbol.Symbol, error) {
	if alias, member, ok := strings.Cut(name, "."); ok {
		return r.qualified(kind, alias, member, line)
	}
	if s := r.find(kind, name); s != nil {
		return s, nil
	}
	return nil, errorAt(line, "unknown %s '%s'%s", kindName(kind), name, r.hint(kind, name))
}

func kindName(kind symbol.Kind) string {
	switch kind {
	case symbol.Type:
		return "type"
	case symbol.Trait:
		return "trait"
	}
	return "name"
}

// qualified returns what Alias.member stands for.
func (r *resolver) qualified(kind symbol.Kind, alias, member string, line int) (*symbol.Symbol, error) {
	name := alias + "." + member
	m := r.top.aliases[alias]
	if m == nil {
		hint := ""
		for _, imp := range r.top.imports {
			if strings.HasSuffix("."+strings.ReplaceAll(imp.module, ":", "."), "."+alias) {
				hint = fmt.Sprintf(". For names like this, write: import %s as %s", imp.module, alias)
			}
		}
		if hint == "" {
			hint = diag.DidYouMean(alias, keys(r.top.aliases))
		}
		if kind == symbol.Type || kind == symbol.Trait {
			return nil, errorAt(line, "unknown %s '%s': no module is imported as %s%s", kindName(kind), name, alias, hint)
		}
		return nil, errorAt(line, "unknown name '%s': no module is imported as %s%s", name, alias, hint)
	}
	s := m.exports.of(kind)[member]
	if s != nil && (kind != symbol.Constructor || s.Kind == symbol.Constructor) {
		return s, nil
	}
	if t := m.exports.types[member]; t != nil && r.isOpaque(t) && kind != symbol.Trait {
		return nil, r.opaque(t, line)
	}
	return nil, r.notExported(m, kind, member, line)
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// isOpaque reports whether this module may not look inside a type.
func (r *resolver) isOpaque(t *symbol.Symbol) bool {
	if t.Module == nil || t.Module == r.ID {
		return false
	}
	for _, m := range r.program.Modules {
		if m.ID == t.Module {
			for _, d := range m.Types {
				if d.Sym == t {
					return d.Opaque
				}
			}
		}
	}
	return false
}

func (r *resolver) opaque(t *symbol.Symbol, line int) error {
	return errorAt(line, "the type %s is opaque: only the module that defines it, %s, can look inside or create values", t.Name, t.Module)
}

// ---------------------------------------------------------------------------
// Local names
// ---------------------------------------------------------------------------

// scope holds the local names that are visible. Binding a name hides an outer
// one until the scope is reset to a mark taken before.
type scope struct {
	names  map[string]*symbol.Symbol
	hidden []hiddenName
}

type hiddenName struct {
	name string
	old  *symbol.Symbol
}

func (s *scope) mark() int { return len(s.hidden) }

func (s *scope) bind(name string, sym *symbol.Symbol) {
	if name == "_" {
		return
	}
	if s.names == nil {
		s.names = map[string]*symbol.Symbol{}
	}
	s.hidden = append(s.hidden, hiddenName{name, s.names[name]})
	s.names[name] = sym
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
