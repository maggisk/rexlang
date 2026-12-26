package typechecker

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// definition is one name = body, at top level or local.
type definition struct {
	sym      *symbol.Symbol
	number   int    // of those at top level
	pattern  string // for the value of a pattern at top level: the pattern
	body     ast.Expr
	line     int
	exported bool
	sig      *signature
	tree     *core.Binding

	// It is a constant that is worked out once, so its type has no constraints. See
	// keepOneType
	hasOneType bool
}

// label returns what to call a definition in an error message.
func (d *definition) label() string {
	if d.pattern != "" {
		return d.pattern
	}
	return d.sym.Name
}

// usesOf returns which of the definitions each of them uses, by number.
func usesOf(defs []*definition) [][]int {
	index := make(map[*symbol.Symbol]int, len(defs))
	for i, d := range defs {
		index[d.sym] = i
	}
	uses := make([][]int, len(defs))
	for i, d := range defs {
		uses[i] = resolve.Uses(d.body, index)
	}
	return uses
}

// ---------------------------------------------------------------------------
// Definitions at top level
// ---------------------------------------------------------------------------

// groupDefinitions sorts the definitions of a module into groups that have to be
// inferred together, because they use each other. Each group comes after those
// it uses. The type of a definition with a signature is known, so it always
// forms a group of its own.
func (tc *checker) groupDefinitions() ([][]*definition, error) {
	defs := tc.definitions
	uses := tc.uses[:len(defs)]
	if err := checkCycles(defs, uses); err != nil {
		return nil, err
	}
	unsigned := make([][]int, len(defs)) // the uses that decide a type
	for i := range defs {
		for _, j := range uses[i] {
			if defs[j].sig == nil {
				unsigned[i] = append(unsigned[i], j)
			}
		}
	}
	var groups [][]*definition
	for _, component := range resolve.Components(resolve.InOrder(len(defs)), unsigned) {
		group := make([]*definition, len(component))
		for i, j := range component {
			d := defs[j]
			group[i] = d
			if d.sig != nil {
				tc.bindings[d.sym] = &binding{scheme: d.sig.scheme, parameters: d.parameters()}
			}
		}
		groups = append(groups, group)
	}
	tc.findCellMakers(nil)
	tc.findEarly()
	return groups, nil
}

// checkCycles rejects constants that are defined through themselves. For
// x = f 1 with f n = x + n there is no value to start with. For a constant that
// only mentions itself inside of a function there would be, but whether it does so is
// not easy to see, for people either. uses holds the numbers of the definitions that each
// uses. See also order.go.
func checkCycles(defs []*definition, uses [][]int) error {
	for _, component := range resolve.Components(resolve.InOrder(len(defs)), uses) {
		if first := component[0]; len(component) == 1 && !slices.Contains(uses[first], first) {
			continue // no cycle, and looking for one would go through everything that it uses
		}
		for _, start := range component {
			if _, isFunction := defs[start].body.(ast.Fun); isFunction {
				continue
			}
			if cycle := shortestCycle(start, uses); cycle != nil {
				names := make([]string, len(cycle))
				for i, j := range cycle {
					names[i] = defs[j].label()
				}
				d := defs[start]
				return diag.At(errorAt(d.line, "the constant %s is defined through itself: %s. A constant cannot mention itself, not even inside a function%s",
					names[0], strings.Join(names, " -> "), parameterInstead(d)), d.line, d.sym.At)
			}
		}
	}
	return nil
}

// shortestCycle returns a path from a node back to itself, or nil.
func shortestCycle(start int, uses [][]int) []int {
	cameFrom := map[int]int{}
	queue := []int{start}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, m := range uses[n] {
			if m == start {
				path := []int{start}
				for ; n != start; n = cameFrom[n] {
					path = append(path, n)
				}
				path = append(path, start)
				slices.Reverse(path)
				return path
			}
			if _, seen := cameFrom[m]; !seen {
				cameFrom[m] = n
				queue = append(queue, m)
			}
		}
	}
	return nil
}

// checkGroup checks the definitions of a group and makes their types known.
func (tc *checker) checkGroup(group []*definition) error {
	tc.startFrame()
	tc.current = group[0].number
	if group[0].sig != nil {
		return tc.checkSigned(group[0])
	}
	bindings, trees, err := tc.inferDefinitions(group, true)
	if err != nil {
		return err
	}
	for i, d := range group {
		b := bindings[i]
		d.tree = trees[i]
		tc.bindings[d.sym] = b
		if len(unknowns(b.scheme.Ty)) > 0 {
			tc.unfinished = append(tc.unfinished, unfinishedType{d, b})
		}
	}
	return nil
}

// checkSigned checks a definition at top level against its signature.
func (tc *checker) checkSigned(d *definition) error {
	ty, vars, err := tc.checkAgainst(d)
	if err != nil {
		return err
	}
	tc.onlyDeclared = d.sig.onlyDeclared
	if err := tc.finishFrame(); err != nil {
		return diag.AtLine(err, d.line)
	}
	return tc.checkSharing(d, ty, vars)
}

// checkAgainst checks the body of a definition against its signature. The type variables of the signature are
// fixed: inside the body they stand for unknown types, about which only is known what the signature says. It returns
// them, and the type.
func (tc *checker) checkAgainst(d *definition) (types.Type, []*types.Var, error) {
	tc.level++
	outerDeclared := tc.onlyDeclared
	tc.onlyDeclared = d.sig.onlyDeclared
	scheme := d.sig.scheme
	vars, args := make([]*types.Var, len(scheme.Params)), make([]types.Type, len(scheme.Params))
	outside := len(tc.around)
	for i, p := range d.sig.written {
		vars[i] = tc.rigid(p.Name)
		args[i] = vars[i]
		tc.around = append(tc.around, aroundVariable{is: vars[i], of: d, param: scheme.Params[i]})
	}
	ty := tc.applied(scheme, args)
	why := because{kind: becauseSignature, name: d.label(), whole: ty}
	if d.sig.onlyDeclared {
		why.of = tc.fileOf(d.sig.platform)
	}
	body, err := tc.check(d.body, expected{ty, why})
	if err != nil {
		return nil, nil, diag.AtLine(err, d.line)
	}
	tc.around, tc.onlyDeclared = tc.around[:outside], outerDeclared
	tc.level--
	d.tree = &core.Binding{Sym: d.sym, Body: body}
	tc.signed = append(tc.signed, signedDefinition{d, vars})
	return ty, vars, nil
}

// checkSharing makes sure that the uses of a definition can have the types that its signature promises, although they
// share actors that evaluating it starts. It has just been checked, with vars for the parameters of the signature.
func (tc *checker) checkSharing(d *definition, ty types.Type, vars []*types.Var) error {
	scheme := d.sig.scheme
	// What stands in a signature around this one is one type for all uses
	fixed := slices.DeleteFunc(unknowns(ty), func(v *types.Var) bool { return slices.Contains(vars, v) })
	if v := tc.sharedVariable(d.body, ty, fixed); v != nil {
		return errorAt(d.sig.line, "%s says that %s can be any type, but '%s' is one actor, or something that uses one%s, and an actor works with one type. Write that type instead of %s. If '%s' is a function that starts actors, write out its parameters",
			tc.whatSays(d), v.Rigid, d.label(), tc.cells.through(), v.Rigid, d.label())
	}
	if len(scheme.Constraints) > 0 && tc.cells != nil && !tc.isValue(d.body) {
		c, withParameter := scheme.Constraints[0], scheme
		withParameter.Ty = types.TFun(types.TUnit, scheme.Ty)
		return errorAt(d.sig.line, "%s says that %s can be any type with %s. Then '%s' is worked out again for each use, and each starts an actor of its own, because '%s' is one, or something that uses one%s. Write a type instead of %s. If each use should have its own, say so with a parameter, and write %s () where you use it:\n\n    %s : %s\n    %s _ = ...",
			tc.whatSays(d), c.Param.Name, tc.print.Symbols(c.Trait)[0], d.label(), d.label(), tc.cells.through(), c.Param.Name, d.label(),
			d.writtenAs(), tc.print.Code().Scheme(withParameter), d.label())
	}
	return nil
}

// ---------------------------------------------------------------------------
// Inferring
// ---------------------------------------------------------------------------

// inferDefinitions infers the types of definitions that can use each other, or
// if recursive is false, of a single one that cannot use itself.
func (tc *checker) inferDefinitions(defs []*definition, recursive bool) ([]*binding, []*core.Binding, error) {
	outerCells := tc.cells
	tc.cells = nil
	tc.level++
	tys := make([]types.Type, len(defs))
	mentions := make([][]*core.Var, len(defs))
	for i, d := range defs {
		tys[i] = tc.fresh()
		if recursive {
			tc.locals[d.sym] = local{binding: &binding{scheme: types.Scheme{Ty: tys[i]}, mentions: &mentions[i]}}
		}
	}
	if tc.level == 1 {
		tc.group, tc.groupTypes = defs, tys
	}
	trees := make([]*core.Binding, len(defs))
	for i, d := range defs {
		why := because{kind: becauseRecursive, name: d.label()}
		body, err := tc.check(d.body, expected{tys[i], why})
		if err != nil {
			return nil, nil, diag.AtLine(err, d.line)
		}
		trees[i] = &core.Binding{Sym: d.sym, Body: body}
	}
	tc.level--
	if recursive {
		for _, d := range defs { // the general type comes later
			delete(tc.locals, d.sym)
		}
	}

	if tc.level == 0 {
		if err := tc.finishBody(); err != nil {
			return nil, nil, diag.AtLine(err, defs[0].line)
		}
	} else if err := tc.settleFields(false); err != nil {
		return nil, nil, err
	}
	for i, d := range defs {
		tc.keepOneType(d, tys[i])
	}
	if err := tc.decideLines(tc.level); err != nil {
		return nil, nil, err
	}
	bindings := tc.generalize(tys)
	if tc.level == 0 {
		if err := tc.finishNumbers(); err != nil {
			return nil, nil, diag.AtLine(err, defs[0].line)
		}
	}
	for i, b := range bindings {
		// In the group, the parameters stand for what they are there
		for _, v := range mentions[i] {
			v.Types = slices.Clone(b.inside)
		}
		b.makesCells, b.parameters = tc.cells, defs[i].parameters()
		b.repeats = tc.open[defs[i].sym] && !tc.doesNothing(defs[i].body)
		if len(b.scheme.Params) > 0 {
			tc.inferred = append(tc.inferred, inferredDefinition{defs[i], b})
		}
	}
	inner := tc.cells
	tc.cells = outerCells
	tc.noteCells(inner)
	return bindings, trees, nil
}

// generalize turns the types of definitions into types that hold for every
// choice of the variables that belong to the definitions alone. Those are the
// variables of a deeper level than the current one.
//
// Such a variable becomes a type parameter. Definitions that are inferred together
// can share variables, but not parameters: each gets its own in its type, and
// binding.inside has those that stand for the variables in the bodies.
func (tc *checker) generalize(tys []types.Type) []*binding {
	bindings := make([]*binding, len(tys))
	traits := map[*types.Param][]*symbol.Symbol{}
	for i, ty := range tys {
		var params []*types.Param
		ty = types.Map(ty, func(leaf types.Type) types.Type {
			if v, ok := leaf.(*types.Var); ok && v.Rigid == "" && v.Level > tc.level {
				p := &types.Param{}
				traits[p] = slices.SortedFunc(slices.Values(v.Traits), compareSymbols)
				v.Is = p
				leaf = p
			}
			// An earlier definition of the group can have found it
			if p, ok := leaf.(*types.Param); ok && !slices.Contains(params, p) {
				params = append(params, p)
			}
			return leaf
		})
		b := &binding{scheme: types.Scheme{Params: params, Ty: ty}}
		bindings[i] = b
		if len(params) == 0 {
			continue
		}
		b.inside = make([]types.Type, len(params))
		for j, p := range params {
			b.inside[j] = p
		}
		if len(tys) > 1 {
			b.scheme.Params = make([]*types.Param, len(params))
			own := make([]types.Type, len(params))
			for j := range params {
				b.scheme.Params[j] = &types.Param{}
				own[j] = b.scheme.Params[j]
			}
			b.scheme.Ty = types.Substitute(ty, params, own)
		}
		for j, p := range params {
			for _, trait := range traits[p] {
				b.scheme.Constraints = append(b.scheme.Constraints, types.Constraint{Trait: trait, Param: b.scheme.Params[j]})
				tc.required = append(tc.required, requirement{trait: trait, ty: p, line: tc.line, at: tc.place})
			}
		}
	}
	if len(tys) > 1 && len(traits) > 0 {
		var group []*types.Param
		for _, b := range bindings {
			for _, p := range b.inside {
				if p := p.(*types.Param); !slices.Contains(group, p) {
					group = append(group, p)
				}
			}
		}
		for _, b := range bindings {
			b.group = group
		}
	}
	return bindings
}

// finishFrame settles what had to wait until everything in the frame was seen.
func (tc *checker) finishFrame() error {
	tc.level = 0
	if err := tc.finishBody(); err != nil {
		return err
	}
	if err := tc.decideLines(tc.level); err != nil {
		return err
	}
	return tc.finishNumbers()
}

func (tc *checker) finishBody() error {
	return tc.settleFields(true)
}

// finishNumbers makes numbers that nothing else decides an Int.
func (tc *checker) finishNumbers() error {
	for _, v := range tc.numbers {
		if ty, ok := tc.prune(v).(*types.Var); ok && ty.Rigid == "" && ty.Level > tc.level {
			if c := tc.unify(ty, types.TInt); c != nil {
				return tc.explain(c, expected{ty: ty}, types.TInt, nil)
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Local definitions and tests
// ---------------------------------------------------------------------------

// define checks one or more local definitions and adds them to the scope.
func (tc *checker) define(defs []*definition, recursive bool) (inside, error) {
	order, uses := [][]int{{0}}, [][]int{nil}
	if recursive {
		uses = usesOf(defs)
		if err := checkCycles(defs, uses); err != nil {
			return nil, err
		}
		order = resolve.Components(resolve.InOrder(len(defs)), uses)
	}
	groups := make([]*core.Group, len(order))
	for g, component := range order {
		members := make([]*definition, len(component))
		for i, j := range component {
			members[i] = defs[j]
		}
		usesItself := len(component) > 1 || slices.Contains(uses[component[0]], component[0])
		if err := tc.defineGroup(members, recursive, usesItself); err != nil {
			return nil, err
		}
		groups[g] = &core.Group{Bindings: make([]*core.Binding, len(members)), Recursive: usesItself}
		for i, d := range members {
			groups[g].Bindings[i] = d.tree
		}
	}
	return func(body core.Expr, at diag.Span) core.Expr {
		for _, g := range slices.Backward(groups) {
			body = &core.Let{Node: node(body.Type(), at), Group: g, Body: body}
		}
		return body
	}, nil
}

// defineGroup checks local definitions that use each other, or a single one, and adds them to the scope. As at top level,
// the type of one with a signature is known, so only the others are inferred together.
func (tc *checker) defineGroup(members []*definition, recursive, usesItself bool) error {
	known := func(d *definition, b *binding) {
		tc.locals[d.sym] = local{binding: b}
		if len(b.scheme.Params) > 0 || b.group != nil {
			tc.general[d.sym] = b
		}
	}
	signed := map[*definition]*binding{}
	unsigned := map[*symbol.Symbol]int{}
	for i, d := range members {
		if d.sig == nil {
			unsigned[d.sym] = i
			continue
		}
		signed[d] = &binding{scheme: d.sig.scheme, parameters: d.parameters()}
		if usesItself {
			known(d, signed[d])
		}
	}
	if usesItself && len(signed) > 0 { // the bodies have to know this about each other
		cells := tc.cellsIn(members)
		for _, b := range signed {
			b.makesCells = cells
		}
	}
	order := [][]int{resolve.InOrder(len(members))}
	if len(signed) > 0 {
		uses := make([][]int, len(members))
		for i, d := range members {
			uses[i] = resolve.Uses(d.body, unsigned)
		}
		order = resolve.Components(resolve.InOrder(len(members)), uses)
	}
	for _, component := range order {
		if d := members[component[0]]; d.sig != nil {
			b := signed[d]
			cells, err := tc.checkLocal(d)
			if err != nil {
				return err
			}
			if !usesItself {
				b.makesCells = cells
				b.repeats = d.parameters() == 0 && len(b.scheme.Constraints) > 0 && !tc.doesNothing(d.body)
				known(d, b)
			}
			continue
		}
		together := make([]*definition, len(component))
		for i, j := range component {
			together[i] = members[j]
		}
		bindings, trees, err := tc.inferDefinitions(together, recursive)
		if err != nil {
			return err
		}
		for i, d := range together {
			d.tree = trees[i]
			known(d, bindings[i])
		}
	}
	return nil
}

// checkLocal checks a local definition against its signature. It returns what in it can create cells.
func (tc *checker) checkLocal(d *definition) (*cellSource, error) {
	outerCells := tc.cells
	tc.cells = nil
	ty, vars, err := tc.checkAgainst(d)
	if err != nil {
		return nil, err
	}
	if err := tc.settleFields(false); err != nil {
		return nil, err
	}
	if err := tc.decideLines(tc.level); err != nil {
		return nil, err
	}
	if err := tc.checkSharing(d, ty, vars); err != nil {
		return nil, err
	}
	inner := tc.cells
	tc.cells = outerCells
	tc.noteCells(inner)
	return inner, nil
}

func (tc *checker) defineLet(e ast.Let) (inside, error) {
	d := &definition{sym: e.Sym, body: e.Body, line: e.Line}
	if e.Signature != nil {
		if err := tc.localSignature(d, e.Signature); err != nil {
			return nil, err
		}
	}
	return tc.define([]*definition{d}, e.Recursive)
}

func (tc *checker) defineLetRec(e ast.LetRec) (inside, error) {
	defs := make([]*definition, len(e.Bindings))
	for i, b := range e.Bindings {
		defs[i] = &definition{sym: b.Sym, body: b.Body, line: b.Line}
		if b.Signature != nil {
			if err := tc.localSignature(defs[i], b.Signature); err != nil {
				return nil, err
			}
		}
	}
	return tc.define(defs, true)
}

// definePattern checks let (a, b) = e and adds a and b to the scope. They have
// one type each, like function parameters.
func (tc *checker) definePattern(e ast.LetPat) (inside, error) {
	value, ty, err := tc.infer(e.Body)
	if err != nil {
		return nil, err
	}
	pat, matched, err := tc.pattern(e.Pat, ty)
	if err != nil {
		return nil, diag.AtLine(err, e.Line)
	}
	if missing := missingPatterns([]shape{matched}, tc.print.Code()); len(missing) > 0 {
		err := errorAt(e.Line, "the pattern in this let does not match every value, for example not %s. Use 'match' to say what happens then", missing[0])
		return nil, diag.At(err, e.Line, ast.PatternPlace(e.Pat))
	}
	tc.warnOfAlternatives([]shape{matched}, 0)
	return func(body core.Expr, at diag.Span) core.Expr {
		return &core.Match{Node: node(body.Type(), at), Scrutinee: value, Arms: []core.Arm{{Pat: pat, Body: body}}}
	}, nil
}

// checkTest checks a test block. Its definitions and imports are its own. The
// result is one expression, in which each step is inside of those before it.
func (tc *checker) checkTest(test *resolve.Test) (core.Expr, error) {
	if len(test.Imports) > 0 {
		imported := newKnowledge()
		for _, m := range test.Imports {
			imported.add(tc.known[m])
		}
		// Their impls also decide about what comes before the import
		tc.findCellMakers(imported.instances)
		traits, inScope, print := maps.Clone(tc.traits), tc.typesInScope, tc.print
		defer func() { tc.traits, tc.typesInScope, tc.withField, tc.print = traits, inScope, nil, print }()
		tc.typesInScope, tc.withField, tc.print = test.TypesInScope(), nil, types.Printer{In: test.Names()}
		// New impls stay known, because what the test requires is settled later
		tc.knowledge.add(imported)
	}
	tc.startFrame()
	tc.level = 1
	var steps []testStep
	for i, expr := range test.Body {
		if _, ok := expr.(ast.Import); ok {
			continue // the names are resolved
		}
		step, err := tc.checkTestStep(expr, test.Lines[i])
		if err != nil {
			return nil, diag.AtLine(err, ast.LineOf(expr))
		}
		steps = append(steps, step)
	}
	if err := tc.finishFrame(); err != nil {
		return nil, err
	}
	var tree core.Expr
	for _, step := range slices.Backward(steps) {
		if step.define == nil && tree == nil {
			tree = step.value
			continue
		}
		if tree == nil {
			tree = &core.Unit{Node: node(types.TUnit, step.at)}
		}
		at := step.at.To(tree.Place())
		if step.define != nil {
			tree = step.define(tree, at)
			continue
		}
		tree = effect(step.value, tree, at)
	}
	if tree == nil { // only imports
		at := diag.Span{Line: int32(test.Line), Col: 1, EndLine: int32(test.Line), EndCol: 2}
		tree = &core.Unit{Node: node(types.TUnit, at)}
	}
	tc.loose = append(tc.loose, looseTree{tree, tc.traits, tc.print})
	return tree, nil
}

// testStep is a step of a test: a definition for those that follow, or something to do.
type testStep struct {
	at     diag.Span
	define inside
	value  core.Expr
}

func (tc *checker) checkTestStep(expr ast.Expr, line int) (step testStep, err error) {
	switch e := expr.(type) {
	case ast.Let:
		if step.at = e.At; e.InExpr == nil {
			step.define, err = tc.defineLet(e)
			return step, err
		}
	case ast.LetRec:
		if step.at = e.At; e.InExpr == nil {
			step.define, err = tc.defineLetRec(e)
			return step, err
		}
	case ast.LetPat:
		if step.at = e.At; e.InExpr == nil {
			step.define, err = tc.definePattern(e)
			return step, err
		}
	}
	if step.value, err = tc.checkEffect(expr, line, true); err == nil {
		step.at = step.value.Place()
	}
	return step, err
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

// finishTypes makes sure that no variable is left in the type of a top-level name
// that other modules can see: they could disagree about it. What is left in others is
// decided by finishTrees, because it can still turn out that it has to be a number.
func (tc *checker) finishTypes() error {
	tc.startFrame()
	if err := tc.decideLines(-1); err != nil {
		return err
	}
	for _, u := range tc.unfinished {
		tc.line, tc.place = u.def.line, u.def.sym.At
		for _, v := range unknowns(u.binding.scheme.Ty) {
			if slices.Contains(v.Traits, symbol.Num) {
				if c := tc.unify(v, types.TInt); c != nil {
					return diag.AtLine(tc.explain(c, expected{ty: v}, types.TInt, nil), u.def.line)
				}
			}
		}
	}
	for _, u := range tc.unfinished {
		tc.current = u.def.number
		ty := u.binding.scheme.Ty
		if left := unknowns(ty); len(left) > 0 && u.def.exported {
			s := tc.print.Types(ty, left[0])
			return tc.withHint(u.def.line, fmt.Sprintf("the type of '%s' is not fully known: in %s, nothing says what %s is. Other modules could disagree about it",
				u.def.label(), s[0], s[1]), ", so add a signature that says it")
		}
	}
	return nil
}
