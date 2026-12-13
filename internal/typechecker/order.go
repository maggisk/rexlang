package typechecker

import (
	"cmp"
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
)

// topLevel holds the declarations of a module, sorted by kind.
type topLevel struct {
	imports     []ast.Import
	exports     []ast.Export
	types       []ast.TypeDecl
	traits      []ast.TraitDecl
	externals   []ast.ExternalDecl
	signatures  []ast.TypeAnnotation
	impls       []ast.ImplDecl
	definitions []*definition
	tests       []ast.TestDecl
}

// definition is one name = body, at top level or local.
type definition struct {
	name     string
	pattern  string // for the value of a pattern at top level: the pattern
	body     ast.Expr
	line     int
	exported bool
	sig      *signature
	mentions []string // the names that the body uses, for one at top level
}

// label returns what to call a definition in an error message.
func (d *definition) label() string {
	if d.pattern != "" {
		return d.pattern
	}
	return d.name
}

// collect sorts the declarations of a module by kind. It is an error to define
// a name twice.
func collect(exprs []ast.Expr) (*topLevel, error) {
	top := &topLevel{}
	defined := map[string]int{}
	tests := map[string]int{}
	once := func(seen map[string]int, what, name string, line int) error {
		if name == "_" {
			return nil
		}
		if first, ok := seen[name]; ok {
			return errorAt(line, "duplicate %s '%s' (first defined at line %d)", what, name, first)
		}
		seen[name] = line
		return nil
	}
	define := func(d *definition) error {
		top.definitions = append(top.definitions, d)
		return once(defined, "top-level definition", d.name, d.line)
	}
	for _, expr := range exprs {
		var err error
		switch e := expr.(type) {
		case ast.Import:
			top.imports = append(top.imports, e)
		case ast.Export:
			top.exports = append(top.exports, e)
		case ast.TypeDecl:
			top.types = append(top.types, e)
		case ast.TraitDecl:
			top.traits = append(top.traits, e)
		case ast.ExternalDecl:
			top.externals = append(top.externals, e)
			err = once(defined, "top-level definition", e.Name, e.Line)
		case ast.TypeAnnotation:
			top.signatures = append(top.signatures, e)
		case ast.ImplDecl:
			top.impls = append(top.impls, e)
		case ast.TestDecl:
			top.tests = append(top.tests, e)
			err = once(tests, "test name", e.Name, e.Line)
		case ast.Let:
			if e.InExpr != nil {
				return nil, errorAt(e.Line, "a top-level definition has no 'in': '%s' can be used everywhere in the module", e.Name)
			}
			err = define(&definition{name: e.Name, pattern: e.Pattern, body: e.Body, line: e.Line, exported: e.Exported})
		case ast.LetRec:
			if e.InExpr != nil {
				return nil, errorAt(e.Line, "a top-level definition has no 'in': '%s' can be used everywhere in the module", e.Bindings[0].Name)
			}
			for _, b := range e.Bindings {
				if err = define(&definition{name: b.Name, body: b.Body, line: b.Line, exported: b.Exported}); err != nil {
					break
				}
			}
		default:
			err = errorAt(ast.LineOf(expr), "only declarations can stand at the top level of a module")
		}
		if err != nil {
			return nil, err
		}
	}
	for _, trait := range top.traits {
		for _, m := range trait.Methods {
			if line, ok := defined[m.Name]; ok {
				return nil, errorAt(line, "'%s' is already a method of the trait %s (line %d), so this definition needs another name", m.Name, trait.Name, m.Line)
			}
		}
	}
	return top, nil
}

// ReorderToplevel puts the declarations of a module in an order in which every
// definition comes after what it uses, as far as possible: imports, types,
// traits and externals, then definitions and impls, then tests. Definitions that
// use each other end up in one LetRec. Signatures stay with their definition.
//
// The type checker does not need this order. The backends do.
func ReorderToplevel(exprs []ast.Expr) ([]ast.Expr, error) {
	top, err := collect(exprs)
	if err != nil {
		return nil, err
	}
	result := make([]ast.Expr, 0, len(exprs))
	for _, e := range top.imports {
		result = append(result, e)
	}
	for _, e := range top.exports {
		result = append(result, e)
	}
	for _, e := range top.types {
		result = append(result, e)
	}
	for _, e := range top.traits {
		result = append(result, e)
	}
	for _, e := range top.externals {
		result = append(result, e)
	}

	defs := top.definitions
	signatures := map[string][]ast.Expr{}
	for _, s := range top.signatures {
		signatures[s.Name] = append(signatures[s.Name], s)
	}
	takeSignature := func(name string) {
		result = append(result, signatures[name]...)
		delete(signatures, name)
	}

	// Impls count as nodes after the definitions, but go first: they come right
	// after what they use, so that what uses them comes later.
	index := indexByName(defs)
	uses := make([][]int, len(defs)+len(top.impls))
	for i, d := range defs {
		uses[i] = index.of(namesUsed(d.body))
	}
	order := make([]int, 0, len(uses))
	for i, impl := range top.impls {
		node := len(defs) + i
		uses[node] = index.of(namesUsedByImpl(impl))
		order = append(order, node)
	}
	for i := range defs {
		order = append(order, i)
	}
	for _, component := range components(order, uses) {
		first := component[0]
		if first >= len(defs) {
			result = append(result, top.impls[first-len(defs)])
			continue
		}
		for _, i := range component {
			takeSignature(defs[i].name)
		}
		if len(component) == 1 {
			d := defs[first]
			result = append(result, ast.Let{Name: d.name, Pattern: d.pattern, Recursive: true, Exported: d.exported, Body: d.body, Line: d.line})
			continue
		}
		group := ast.LetRec{Line: defs[first].line}
		for _, i := range component {
			d := defs[i]
			group.Bindings = append(group.Bindings, ast.LetRecBinding{Name: d.name, Exported: d.exported, Body: d.body, Line: d.line})
		}
		result = append(result, group)
	}
	// Signatures without a definition. The type checker rejects them.
	for _, s := range top.signatures {
		takeSignature(s.Name)
	}
	for _, e := range top.tests {
		result = append(result, e)
	}
	return result, nil
}

type nameIndex map[string]int

func indexByName(defs []*definition) nameIndex {
	index := nameIndex{}
	for i, d := range defs {
		if d.name != "_" {
			index[d.name] = i
		}
	}
	return index
}

// of returns the numbers of the definitions among the names.
func (index nameIndex) of(names []string) []int {
	var out []int
	for _, name := range names {
		if i, ok := index[name]; ok {
			out = append(out, i)
		}
	}
	return out
}

// components groups nodes that can reach each other (Tarjan's algorithm). A
// group comes after the groups it uses, and otherwise as early as its first
// member comes in order. The members of a group are sorted.
func components(order []int, uses [][]int) [][]int {
	var (
		result  [][]int
		stack   []int
		next    = 1
		number  = make([]int, len(uses)) // 0: not visited yet
		lowest  = make([]int, len(uses))
		onStack = make([]bool, len(uses))
		visit   func(n int)
	)
	visit = func(n int) {
		number[n], lowest[n] = next, next
		next++
		stack = append(stack, n)
		onStack[n] = true
		for _, m := range uses[n] {
			if number[m] == 0 {
				visit(m)
				lowest[n] = min(lowest[n], lowest[m])
			} else if onStack[m] {
				lowest[n] = min(lowest[n], number[m])
			}
		}
		if lowest[n] != number[n] {
			return
		}
		var component []int
		for onStack[n] {
			m := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[m] = false
			component = append(component, m)
		}
		slices.Sort(component)
		result = append(result, component)
	}
	for _, n := range order {
		if number[n] == 0 {
			visit(n)
		}
	}
	return result
}

// inOrder returns 0, 1, ... n-1.
func inOrder(n int) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	return order
}

// ---------------------------------------------------------------------------
// The names an expression uses
// ---------------------------------------------------------------------------

// memberPrefix marks the method in Type:method among the names used. It is not
// necessarily what the name on its own stands for.
const memberPrefix = ":"

// traitPrefix marks a trait among the names used, for an operator that stands
// for a method.
const traitPrefix = "="

// traitOfOperator returns the trait that gives an operator its meaning, or "".
func traitOfOperator(op string) string {
	switch op {
	case "Eq", "Neq":
		return "Eq"
	case "Lt", "Gt", "Leq", "Geq":
		return "Ord"
	}
	return ""
}

// namesUsed returns the names an expression uses from outside, in the order in
// which it first uses them. A name from a module is written Alias.name.
func namesUsed(e ast.Expr) []string {
	u := newUseCollector()
	u.expr(e)
	return u.sorted()
}

func namesUsedByImpl(impl ast.ImplDecl) []string {
	u := newUseCollector()
	for _, m := range impl.Methods {
		u.expr(m.Body)
	}
	return u.sorted()
}

type useCollector struct {
	bound map[string]int // how many enclosing definitions bind a name
	first map[string]int
}

func newUseCollector() *useCollector {
	return &useCollector{bound: map[string]int{}, first: map[string]int{}}
}

func (u *useCollector) sorted() []string {
	names := make([]string, 0, len(u.first))
	for name := range u.first {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Compare(u.first[a], u.first[b]) })
	return names
}

func (u *useCollector) use(name string) {
	if u.bound[name] > 0 {
		return
	}
	if _, seen := u.first[name]; !seen {
		u.first[name] = len(u.first)
	}
}

// within collects from something that can see the names.
func (u *useCollector) within(names []string, collect func()) {
	for _, name := range names {
		u.bound[name]++
	}
	collect()
	for _, name := range names {
		u.bound[name]--
	}
}

func (u *useCollector) exprs(es []ast.Expr) {
	for _, e := range es {
		u.expr(e)
	}
}

func (u *useCollector) expr(expr ast.Expr) {
	switch e := expr.(type) {
	case nil:
	case ast.Var:
		u.use(e.Name)
	case ast.DotAccess:
		u.use(e.ModuleName + "." + e.FieldName)
	case ast.TypeMember:
		u.use(memberPrefix + e.Member)
	case ast.UnaryMinus:
		u.expr(e.Expr)
	case ast.Binop:
		u.expr(e.Left)
		u.expr(e.Right)
		if trait := traitOfOperator(e.Op); trait != "" {
			u.use(traitPrefix + trait)
		}
	case ast.If:
		u.expr(e.Cond)
		u.expr(e.ThenExpr)
		u.expr(e.ElseExpr)
	case ast.Let:
		names := []string{e.Name}
		if e.Recursive {
			u.within(names, func() { u.expr(e.Body) })
		} else {
			u.expr(e.Body)
		}
		u.within(names, func() { u.expr(e.InExpr) })
	case ast.LetRec:
		names := make([]string, len(e.Bindings))
		for i, b := range e.Bindings {
			names[i] = b.Name
		}
		u.within(names, func() {
			for _, b := range e.Bindings {
				u.expr(b.Body)
			}
			u.expr(e.InExpr)
		})
	case ast.LetPat:
		u.expr(e.Body)
		u.within(ast.PatternNames(e.Pat), func() { u.expr(e.InExpr) })
	case ast.Fun:
		u.within([]string{e.Param}, func() { u.expr(e.Body) })
	case ast.App:
		u.expr(e.Func)
		u.expr(e.Arg)
	case ast.Match:
		u.expr(e.Scrutinee)
		for _, arm := range e.Arms {
			u.within(ast.PatternNames(arm.Pat), func() { u.expr(arm.Body) })
		}
	case ast.ListLit:
		u.exprs(e.Items)
	case ast.TupleLit:
		u.exprs(e.Items)
	case ast.StringInterp:
		u.use(traitPrefix + "Show")
		u.exprs(e.Parts)
	case ast.TaggedTemplate:
		u.use(e.Tag)
		u.exprs(e.Values)
	case ast.RecordCreate:
		for _, f := range e.Fields {
			u.expr(f.Value)
		}
	case ast.FieldAccess:
		u.expr(e.Record)
	case ast.RecordUpdate:
		u.expr(e.Record)
		for _, upd := range e.Updates {
			u.expr(upd.Value)
		}
	case ast.Assert:
		u.expr(e.Expr)
	}
}
