package resolve

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file is for editors: what stands where in a file, and what could stand there.

// Mention is a place in the source that names something. What is declared at top level is not one there, except for
// definitions.
type Mention struct {
	At     diag.Span
	Sym    *symbol.Symbol // or nil for a module
	Module *Module        // the module that is imported there, or nil
}

// mention notes a place. Only those in entry modules are interesting.
func (r *resolver) mention(at diag.Span, s *symbol.Symbol) {
	if s != nil && at.Line > 0 && r.Source.Entry {
		r.Mentions = append(r.Mentions, Mention{At: at, Sym: s})
	}
}

func (r *resolver) mentionModule(at diag.Span, m *Module) {
	if m != nil && at.Line > 0 && r.Source.Entry {
		r.Mentions = append(r.Mentions, Mention{At: at, Module: m})
	}
}

// mentionsInSplit corrects the mentions in a definition that the parser made of a pattern at top level, as in
// a = let (_value, _) = 0pattern1 in _value for (a, b) = e. In the source, a stands where _value is.
func mentionsInSplit(mentions []Mention, taken ast.LetPat, name *symbol.Symbol) []Mention {
	value, ok := taken.InExpr.(ast.Var)
	if whole, isVar := taken.Body.(ast.Var); !ok || !isVar || value.Name != ast.PatternValue || !strings.HasPrefix(whole.Name, ast.PatternPrefix) {
		return mentions
	}
	var corrected []Mention
	for _, m := range mentions {
		switch {
		case m.At == taken.At: // what the parser has added
			continue
		case m.Sym == value.Sym:
			m.Sym = name
		}
		corrected = append(corrected, m)
	}
	return corrected
}

// startOf returns where a name stands that something begins with.
func startOf(at diag.Span, name string) diag.Span {
	return diag.Span{Line: at.Line, Col: at.Col, EndLine: at.Line, EndCol: at.Col + int32(utf8.RuneCountInString(name))}
}

// Named is a name, and what it stands for.
type Named struct {
	Name string
	Sym  *symbol.Symbol
}

// Visible returns what has a name at the top level of the module, sorted by name.
func (m *Module) Visible() []Named {
	tables := []table{builtins}
	if m.scope.prelude != nil {
		tables = append(tables, m.scope.prelude.exports)
	}
	return named(append(tables, m.scope.names)...)
}

// Exported returns what others can import, sorted by name.
func (m *Module) Exported() []Named { return named(m.exports) }

// named returns what is in some tables. The later ones hide what is in the others.
func named(tables ...table) []Named {
	var all []Named
	for _, kind := range []symbol.Kind{symbol.Type, symbol.Trait, symbol.Value} {
		names := map[string]*symbol.Symbol{}
		for _, t := range tables {
			maps.Copy(names, t.of(kind))
		}
		for _, name := range slices.Sorted(maps.Keys(names)) {
			all = append(all, Named{name, names[name]})
		}
	}
	return all
}

// Aliases returns the modules that have a name in this one.
func (m *Module) Aliases() map[string]*Module { return m.scope.aliases }

// Known reports whether all names at the top level of the module are known. They are not after some errors.
func (m *Module) Known() bool { return m.scope.module != nil }
