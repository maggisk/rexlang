package typechecker

import (
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// ---------------------------------------------------------------------------
// Definitions at top level
// ---------------------------------------------------------------------------

// group is a set of top-level definitions that have to be inferred together,
// because they use each other. The type of a definition with a signature is
// known, so it always forms a group of its own.
type group struct {
	definitions []*definition
	unit
}

// groupDefinitions sorts the definitions of a module into groups, in an order in
// which each group comes after those it uses.
func (tc *checker) groupDefinitions(top *topLevel) []*group {
	defs := top.definitions
	index := indexByName(defs)
	names := make([][]string, len(defs))
	uses := make([][]int, len(defs))
	for i, d := range defs {
		names[i] = namesUsed(d.body)
		for _, j := range index.of(names[i]) {
			if defs[j].sig == nil {
				uses[i] = append(uses[i], j)
			}
		}
	}
	cellMakers := tc.findCellMakers(top, names)

	var groups []*group
	for _, component := range components(inOrder(len(defs)), uses) {
		g := &group{}
		for _, i := range component {
			d := defs[i]
			g.definitions = append(g.definitions, d)
			if d.name == "_" {
				continue
			}
			if d.sig != nil {
				tc.globals[d.name] = &binding{scheme: d.sig.scheme, makesCells: cellMakers[d.name]}
			} else {
				delete(tc.globals, d.name) // hides a name from the Prelude or an import
				tc.groups[d.name] = g
			}
		}
		g.forget = func() {
			for _, d := range g.definitions {
				if d.sig == nil && d.name != "_" {
					delete(tc.globals, d.name)
				}
			}
		}
		groups = append(groups, g)
	}
	return groups
}

// findCellMakers returns which names of the module can create something like an
// actor: those whose definition uses a name that can. names holds the names that
// each definition uses. See binding.makesCells.
//
// A method of a trait counts if any impl of the trait does. In the result the
// trait stands under traitPrefix and its name.
func (tc *checker) findCellMakers(top *topLevel, names [][]string) map[string]bool {
	found := map[string]bool{}
	var queue []string
	mark := func(name string) {
		if !found[name] {
			found[name] = true
			queue = append(queue, name)
		}
	}
	own := map[string]bool{}
	for _, d := range top.definitions {
		own[d.name] = true
	}
	users := map[string][]string{} // from a name to what uses it
	use := func(user, name string) { users[name] = append(users[name], user) }
	usesNames := func(user string, names []string) {
		for _, name := range names {
			if method, ok := strings.CutPrefix(name, memberPrefix); ok {
				for _, trait := range tc.traits {
					if _, ok := trait.method(method); ok {
						use(user, traitPrefix+trait.Name)
					}
				}
			} else if own[name] {
				use(user, name)
			} else if b := tc.imported(name); b != nil && b.makesCells {
				mark(user)
			} else if b != nil && b.trait != "" {
				use(user, traitPrefix+b.trait)
			}
		}
	}
	for i, d := range top.definitions {
		usesNames(d.name, names[i])
	}
	for _, impl := range top.impls {
		usesNames(traitPrefix+impl.TraitName, namesUsedByImpl(impl))
	}
	for _, inst := range tc.instances {
		if inst.makesCells {
			mark(traitPrefix + inst.trait.Name)
		}
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		for _, user := range users[name] {
			mark(user)
		}
	}
	for _, inst := range tc.impls {
		inst.makesCells = found[traitPrefix+inst.trait.Name]
	}
	return found
}

const traitPrefix = "="

// imported finds a name that the module does not define itself, written as name
// or Alias.name.
func (tc *checker) imported(name string) *binding {
	if alias, rest, ok := strings.Cut(name, "."); ok {
		if m := tc.modules[alias]; m != nil {
			return m.exports[rest]
		}
		return nil
	}
	return tc.globals[name]
}

// checkGroup checks the definitions of a group and makes their types known.
func (tc *checker) checkGroup(g *group) error {
	switch g.state {
	case checked:
		return nil
	case checking:
		return errorAt(0, "the type of '%s' cannot be worked out, because an impl it needs uses '%s' itself. Add a signature to '%s'",
			g.definitions[0].name, g.definitions[0].name, g.definitions[0].name)
	}
	g.state = checking
	err := tc.inFrame(func() error {
		tc.building = append(slices.Clone(tc.building), &g.unit)
		if d := g.definitions[0]; d.sig != nil {
			return tc.checkSigned(d)
		}
		bindings, err := tc.inferDefinitions(g.definitions, true)
		if err != nil {
			return err
		}
		for i, d := range g.definitions {
			if d.name != "_" {
				tc.globals[d.name] = bindings[i]
			}
			if len(unknowns(bindings[i].scheme.Ty)) > 0 {
				tc.unfinished = append(tc.unfinished, unfinishedType{d, bindings[i]})
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	g.state = checked
	return nil
}

// checkSigned checks a definition against its signature. The type variables of
// the signature are fixed: inside the body they stand for unknown types, about
// which only is known what the signature says.
func (tc *checker) checkSigned(d *definition) error {
	tc.level++
	scheme := d.sig.scheme
	vars := make(map[string]types.Type, len(scheme.Vars))
	for _, name := range scheme.Vars {
		vars[name] = tc.rigid(name)
	}
	ty := tc.withVariables(scheme, vars)
	why := because{kind: becauseSignature, name: d.name, whole: ty}
	if err := tc.check(d.body, expected{ty, why}); err != nil {
		return atLine(err, d.line)
	}
	tc.level--
	if err := tc.finishBody(); err != nil {
		return atLine(err, d.line)
	}
	if err := tc.finishNumbers(); err != nil {
		return atLine(err, d.line)
	}
	if len(tc.missing) > 0 {
		return tc.signatureLacks(d)
	}
	if tc.cells && !isValue(d.body) {
		for accepted := range tc.accepted(ty) {
			if v, ok := accepted.(*types.Var); ok && v.Rigid != "" {
				return errorAt(d.sig.line, "the signature of '%s' says that %s can be any type, but '%s' is one actor, or something that uses one, and an actor works with one type. Write that type instead of %s. If '%s' is a function that starts actors, write out its parameters",
					d.name, v.Rigid, d.name, v.Rigid, d.name)
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Inferring
// ---------------------------------------------------------------------------

// inferDefinitions infers the types of definitions that can use each other, or
// if recursive is false, of a single one that cannot use itself.
func (tc *checker) inferDefinitions(defs []*definition, recursive bool) ([]*binding, error) {
	outerCells := tc.cells
	tc.cells = false
	mark := tc.scope.mark()
	tc.level++
	tys := make([]types.Type, len(defs))
	for i, d := range defs {
		tys[i] = tc.fresh()
		if recursive {
			tc.scope.bind(d.name, &binding{scheme: types.Scheme{Ty: tys[i]}})
		}
	}
	for i, d := range defs {
		why := because{kind: becauseRecursive, name: d.label()}
		if err := tc.check(d.body, expected{tys[i], why}); err != nil {
			return nil, atLine(err, d.line)
		}
	}
	tc.level--
	tc.scope.reset(mark)

	if tc.level == 0 {
		if err := tc.finishBody(); err != nil {
			return nil, atLine(err, defs[0].line)
		}
	} else if err := tc.settleFields(false); err != nil {
		return nil, err
	}
	if tc.cells && slices.ContainsFunc(defs, func(d *definition) bool { return !isValue(d.body) }) {
		for _, ty := range tys {
			for v := range tc.accepted(ty) {
				tc.lower(v, tc.level)
			}
		}
	}
	bindings := tc.generalize(tys)
	if tc.level == 0 {
		if err := tc.finishNumbers(); err != nil {
			return nil, atLine(err, defs[0].line)
		}
	}
	for _, b := range bindings {
		b.makesCells = tc.cells
	}
	tc.cells = tc.cells || outerCells
	return bindings, nil
}

// generalize turns the types of definitions into types that hold for every
// choice of the variables that belong to the definitions alone. Those are the
// variables of a deeper level than the current one.
//
// One case needs care. Evaluating
//
//	cell = spawn \me -> ...
//
// creates one actor, which must not accept a String for one user and an Int for
// another. If an expression can create an actor, the variables that its value
// accepts something of are therefore kept as they are, see inferDefinitions.
func (tc *checker) generalize(tys []types.Type) []*binding {
	traits := map[string][]string{}
	bindings := make([]*binding, len(tys))
	for i, ty := range tys {
		finished := types.Map(ty, func(leaf types.Type) types.Type {
			v, ok := leaf.(*types.Var)
			if !ok || v.Rigid != "" || v.Level <= tc.level {
				return leaf
			}
			name := types.GeneratedName(v.ID)
			traits[name] = v.Traits
			v.Is = types.TVar{Name: name}
			return v.Is
		})
		scheme := types.Scheme{Vars: namedVariables(finished), Ty: finished}
		for _, name := range scheme.Vars {
			for _, trait := range slices.Sorted(slices.Values(traits[name])) {
				scheme.Constraints = append(scheme.Constraints, types.Constraint{Trait: trait, Var: name})
			}
		}
		bindings[i] = &binding{scheme: scheme}
	}
	return bindings
}

// finishBody settles what had to wait until a whole definition was seen.
func (tc *checker) finishBody() error {
	if err := tc.settleFields(true); err != nil {
		return err
	}
	return tc.checkComparisons()
}

// finishNumbers makes numbers that nothing else decides an Int.
func (tc *checker) finishNumbers() error {
	for _, v := range tc.numbers {
		if ty, ok := types.Prune(v).(*types.Var); ok && ty.Rigid == "" && ty.Level > tc.level {
			if c := tc.unify(ty, types.TInt); c != nil {
				return tc.explain(c, expected{ty: ty}, types.TInt, nil)
			}
		}
	}
	return nil
}

// isValue reports whether evaluating an expression does nothing.
func isValue(expr ast.Expr) bool {
	switch e := expr.(type) {
	case ast.Fun, ast.Var, ast.DotAccess, ast.IntLit, ast.FloatLit, ast.StringLit, ast.BoolLit, ast.UnitLit:
		return true
	case ast.ListLit:
		return !slices.ContainsFunc(e.Items, func(e ast.Expr) bool { return !isValue(e) })
	case ast.TupleLit:
		return !slices.ContainsFunc(e.Items, func(e ast.Expr) bool { return !isValue(e) })
	case ast.RecordCreate:
		return !slices.ContainsFunc(e.Fields, func(f ast.RecordFieldExpr) bool { return !isValue(f.Value) })
	}
	return false
}

// ---------------------------------------------------------------------------
// Local definitions and tests
// ---------------------------------------------------------------------------

// define checks one or more local definitions and adds them to the scope.
func (tc *checker) define(defs []*definition, recursive bool) error {
	order := [][]int{{0}}
	if recursive && len(defs) > 1 {
		index := indexByName(defs)
		uses := make([][]int, len(defs))
		for i, d := range defs {
			uses[i] = index.of(namesUsed(d.body))
		}
		order = components(inOrder(len(defs)), uses)
	}
	for _, component := range order {
		members := make([]*definition, len(component))
		for i, j := range component {
			members[i] = defs[j]
		}
		bindings, err := tc.inferDefinitions(members, recursive)
		if err != nil {
			return err
		}
		for i, d := range members {
			tc.scope.bind(d.name, bindings[i])
		}
	}
	return nil
}

func (tc *checker) defineLet(e ast.Let) error {
	return tc.define([]*definition{{name: e.Name, body: e.Body, line: e.Line}}, e.Recursive)
}

func (tc *checker) defineLetRec(e ast.LetRec) error {
	defs := make([]*definition, len(e.Bindings))
	for i, b := range e.Bindings {
		defs[i] = &definition{name: b.Name, body: b.Body, line: b.Line}
	}
	return tc.define(defs, true)
}

// definePattern checks let (a, b) = e and adds a and b to the scope. They have
// one type each, like function parameters.
func (tc *checker) definePattern(e ast.LetPat) error {
	ty, err := tc.infer(e.Body)
	if err != nil {
		return err
	}
	var vars []patternVariable
	pat, err := tc.pattern(e.Pat, ty, &vars)
	if err != nil {
		return atLine(err, e.Line)
	}
	if missing := missingPatterns([]shape{pat}); len(missing) > 0 {
		return errorAt(e.Line, "the pattern in this let does not match every value, for example not %s. Use 'match' to say what happens then", missing[0])
	}
	for _, v := range vars {
		tc.scope.bind(v.name, &binding{scheme: types.Scheme{Ty: v.ty}})
	}
	return nil
}

// checkTest checks a test block. Its definitions and imports are its own.
func (tc *checker) checkTest(test ast.TestDecl) error {
	if slices.ContainsFunc(test.Body, func(e ast.Expr) bool { _, ok := e.(ast.Import); return ok }) {
		outer := tc.declarations
		tc.declarations = outer.clone()
		defer func() { tc.declarations = outer }()
	}
	return tc.inFrame(func() error {
		tc.level++
		for _, expr := range test.Body {
			if err := tc.checkTestStep(expr); err != nil {
				return atLine(err, exprLine(expr))
			}
		}
		tc.level--
		if err := tc.finishBody(); err != nil {
			return err
		}
		return tc.finishNumbers()
	})
}

func (tc *checker) checkTestStep(expr ast.Expr) error {
	switch e := expr.(type) {
	case ast.Import:
		return tc.importModule(e, tc.scope.bind)
	case ast.Let:
		if e.InExpr == nil {
			return tc.defineLet(e)
		}
	case ast.LetRec:
		if e.InExpr == nil {
			return tc.defineLetRec(e)
		}
	case ast.LetPat:
		if e.InExpr == nil {
			return tc.definePattern(e)
		}
	}
	_, err := tc.infer(expr)
	return err
}

// ---------------------------------------------------------------------------
// The end of a module
// ---------------------------------------------------------------------------

// unfinishedType is the type of a top-level definition with a variable that was
// not generalized. Its uses in the module can still work it out.
type unfinishedType struct {
	def     *definition
	binding *binding
}

// unknowns returns the variables in a type that are not worked out.
func unknowns(ty types.Type) []*types.Var {
	var found []*types.Var
	types.Map(ty, func(leaf types.Type) types.Type {
		if v, ok := leaf.(*types.Var); ok && !slices.Contains(found, v) {
			found = append(found, v)
		}
		return leaf
	})
	return found
}

// finishTypes names the last variables in the types of top-level names. If other
// modules can see one that is not worked out, they could disagree about it.
func (tc *checker) finishTypes(top *topLevel) error {
	exported := map[string]bool{}
	for _, e := range top.exports {
		for _, name := range e.Names {
			exported[name] = true
		}
	}
	for _, u := range tc.unfinished {
		if tc.globals[u.def.name] != u.binding {
			continue // "_", or a definition that was checked again
		}
		scheme := &u.binding.scheme
		for _, v := range unknowns(scheme.Ty) {
			if slices.Contains(v.Traits, numTrait) {
				if c := tc.unify(v, types.TInt); c != nil {
					return atLine(tc.explain(c, expected{ty: v}, types.TInt, nil), u.def.line)
				}
			}
		}
		left := unknowns(scheme.Ty)
		if len(left) > 0 && (u.def.exported || exported[u.def.name]) {
			s := types.Strings(scheme.Ty, left[0])
			return errorAt(u.def.line, "the type of '%s' is not fully known: in %s, nothing says what %s is. Other modules could disagree about it, so add a signature that says it",
				u.def.name, s[0], s[1])
		}
		for _, v := range left {
			v.Is = types.TVar{Name: types.GeneratedName(v.ID)}
		}
		scheme.Ty = types.Resolve(scheme.Ty)
	}
	return nil
}
