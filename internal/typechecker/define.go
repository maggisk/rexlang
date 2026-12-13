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
	pattern  string // for the value of a pattern at top level: the pattern
	body     ast.Expr
	line     int
	exported bool
	sig      *signature
	tree     *core.Binding // at top level
}

// label returns what to call a definition in an error message.
func (d *definition) label() string {
	if d.pattern != "" {
		return d.pattern
	}
	return d.sym.Name
}

// isConstant reports whether a definition has no parameters.
func (d *definition) isConstant() bool {
	_, isFunction := d.body.(ast.Fun)
	return !isFunction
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
				tc.bindings[d.sym] = &binding{scheme: d.sig.scheme, constant: d.isConstant()}
			}
		}
		groups = append(groups, group)
	}
	tc.findCellMakers(nil)
	return groups, nil
}

// checkCycles rejects constants that are defined through themselves. For
// x = f 1 with f n = x + n there is no value to start with. For a constant that
// only mentions itself inside of a function there would be, but the Go backend
// cannot create it. uses holds the numbers of the definitions that each uses.
func checkCycles(defs []*definition, uses [][]int) error {
	for _, component := range resolve.Components(resolve.InOrder(len(defs)), uses) {
		for _, start := range component {
			if _, isFunction := defs[start].body.(ast.Fun); isFunction {
				continue
			}
			if cycle := shortestCycle(start, uses); cycle != nil {
				names := make([]string, len(cycle))
				for i, j := range cycle {
					names[i] = defs[j].label()
				}
				advice := ""
				if defs[start].pattern == "" {
					advice = fmt.Sprintf(". Give it a parameter: %s _ = ..., and write %s () where you use it", names[0], names[0])
				}
				return errorAt(defs[start].line, "the constant %s is defined through itself: %s. A constant cannot mention itself, not even inside a function%s",
					names[0], strings.Join(names, " -> "), advice)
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

// checkSigned checks a definition against its signature. The type variables of
// the signature are fixed: inside the body they stand for unknown types, about
// which only is known what the signature says.
func (tc *checker) checkSigned(d *definition) error {
	tc.level++
	scheme := d.sig.scheme
	vars, args := make([]*types.Var, len(scheme.Params)), make([]types.Type, len(scheme.Params))
	for i, p := range scheme.Params {
		vars[i] = tc.rigid(p.Name)
		args[i] = vars[i]
	}
	ty := tc.applied(scheme, args)
	why := because{kind: becauseSignature, name: d.label(), whole: ty}
	body, err := tc.check(d.body, expected{ty, why})
	if err != nil {
		return diag.AtLine(err, d.line)
	}
	d.tree = &core.Binding{Sym: d.sym, Body: body}
	if err := tc.finishFrame(); err != nil {
		return diag.AtLine(err, d.line)
	}
	through := ""
	if tc.cells != nil && tc.cells.impl != "" {
		through = " (through the impl " + tc.cells.impl + ")"
	}
	if v := tc.sharedVariable(d.body, ty, nil); v != nil {
		return errorAt(d.sig.line, "the signature of '%s' says that %s can be any type, but '%s' is one actor, or something that uses one%s, and an actor works with one type. Write that type instead of %s. If '%s' is a function that starts actors, write out its parameters",
			d.label(), v.Rigid, d.label(), through, v.Rigid, d.label())
	}
	if len(scheme.Constraints) > 0 && tc.cells != nil && !tc.isValue(d.body) {
		c := scheme.Constraints[0]
		return errorAt(d.sig.line, "the signature of '%s' says that %s can be any type with %s. Then '%s' is worked out again for each use, and each starts an actor of its own, because '%s' is one, or something that uses one%s. Write a type instead of %s. If each use should have its own, say so with a parameter: %s _ = ..., and write %s () where you use it",
			d.label(), c.Param.Name, tc.print.Symbols(c.Trait)[0], d.label(), d.label(), through, c.Param.Name, d.label(), d.label())
	}
	tc.signed = append(tc.signed, signedDefinition{d, vars})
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
		if !tc.isValue(d.body) {
			tc.keepOneType(tys[i])
		}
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
		b.makesCells, b.constant = tc.cells, defs[i].isConstant()
		if len(b.scheme.Params) > 0 {
			tc.inferred = append(tc.inferred, inferredDefinition{defs[i], b})
		}
	}
	inner := tc.cells
	tc.cells = outerCells
	tc.noteCells(inner)
	return bindings, trees, nil
}

// keepOneType finds the variables in the type of a constant that must not become
// general, although they belong to it alone: all its uses share one value. It is
// for constants that are worked out, and not just written down.
func (tc *checker) keepOneType(ty types.Type) {
	if tc.cells != nil { // see cells.go
		for v := range tc.accepted(ty) {
			tc.lower(v, tc.level)
		}
	}
	if !tc.mayKeepConstraints(ty, tc.cells) {
		for _, v := range unknowns(ty) {
			if len(v.Traits) > 0 {
				tc.lower(v, tc.level)
			}
		}
	}
}

// mayKeepConstraints reports whether a constant without a signature can have a
// type with constraints, such as Show a => a -> String for describe = pretty 1.
//
// Such a constant has no value before it is known which impls a use has. So it is
// worked out for each use, and everything that it does happens again. For something
// that looks like a function, that is what one expects. But in
//
//	let line = parse (readLine ())
//	in line + line
//
// a line has to be read once, so line has one type. A signature can still ask for
// the other meaning, as in empty : Ord a => Set a. Nothing that creates actors
// can have it: each use would get an actor of its own.
func (tc *checker) mayKeepConstraints(ty types.Type, cells *cellSource) bool {
	return cells == nil && isCon(ty, symbol.Fun)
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
				tc.required = append(tc.required, requirement{trait: trait, ty: p, line: tc.line})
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
	return tc.finishNumbers()
}

func (tc *checker) finishBody() error {
	if err := tc.settleFields(true); err != nil {
		return err
	}
	return tc.checkComparisons()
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
		bindings, trees, err := tc.inferDefinitions(members, recursive)
		if err != nil {
			return nil, err
		}
		for i, d := range members {
			tc.locals[d.sym] = local{binding: bindings[i]}
			if len(bindings[i].scheme.Params) > 0 || bindings[i].group != nil {
				tc.general[d.sym] = bindings[i]
			}
		}
		groups[g] = &core.Group{Bindings: trees, Recursive: len(component) > 1 || slices.Contains(uses[component[0]], component[0])}
	}
	return func(body core.Expr, at diag.Span) core.Expr {
		for _, g := range slices.Backward(groups) {
			body = &core.Let{Node: node(body.Type(), at), Group: g, Body: body}
		}
		return body
	}, nil
}

func (tc *checker) defineLet(e ast.Let) (inside, error) {
	return tc.define([]*definition{{sym: e.Sym, body: e.Body, line: e.Line}}, e.Recursive)
}

func (tc *checker) defineLetRec(e ast.LetRec) (inside, error) {
	defs := make([]*definition, len(e.Bindings))
	for i, b := range e.Bindings {
		defs[i] = &definition{sym: b.Sym, body: b.Body, line: b.Line}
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
		return nil, errorAt(e.Line, "the pattern in this let does not match every value, for example not %s. Use 'match' to say what happens then", missing[0])
	}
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
	for _, expr := range test.Body {
		if _, ok := expr.(ast.Import); ok {
			continue // the names are resolved
		}
		step, err := tc.checkTestStep(expr)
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
		ignored := &core.Binding{Sym: symbol.NewLocal("_", diag.Span{}), Body: step.value}
		tree = &core.Let{Node: node(tree.Type(), at), Group: &core.Group{Bindings: []*core.Binding{ignored}}, Body: tree}
	}
	if tree == nil { // only imports
		at := diag.Span{Line: int32(test.Line), Col: 1, EndLine: int32(test.Line), EndCol: 2}
		tree = &core.Unit{Node: node(types.TUnit, at)}
	}
	tc.loose = append(tc.loose, looseTree{tree, tc.traits, tc.print})
	return tree, nil
}

// testStep is a step of a test: a definition for those that follow, or a value.
type testStep struct {
	at     diag.Span
	define inside
	value  core.Expr
}

func (tc *checker) checkTestStep(expr ast.Expr) (step testStep, err error) {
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
	if step.value, _, err = tc.infer(expr); err == nil {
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

// finishTypes decides the last variables in the types of top-level names. If other
// modules can see one that is not worked out, they could disagree about it.
// Otherwise no value of that type can ever come up.
func (tc *checker) finishTypes() error {
	tc.startFrame()
	for _, u := range tc.unfinished {
		tc.line = u.def.line
		for _, v := range unknowns(u.binding.scheme.Ty) {
			if slices.Contains(v.Traits, symbol.Num) {
				if c := tc.unify(v, types.TInt); c != nil {
					return diag.AtLine(tc.explain(c, expected{ty: v}, types.TInt, nil), u.def.line)
				}
			}
		}
	}
	// All errors come before the first decision, because definitions share variables
	for _, u := range tc.unfinished {
		ty := u.binding.scheme.Ty
		if left := unknowns(ty); len(left) > 0 && u.def.exported {
			s := tc.print.Types(ty, left[0])
			return errorAt(u.def.line, "the type of '%s' is not fully known: in %s, nothing says what %s is. Other modules could disagree about it, so add a signature that says it",
				u.def.label(), s[0], s[1])
		}
	}
	for _, u := range tc.unfinished {
		if ty := u.binding.scheme.Ty; len(unknowns(ty)) > 0 || mentionsNever(ty) {
			u.binding.undecided = u.def
		}
		for _, v := range unknowns(u.binding.scheme.Ty) {
			v.Is = types.TNever
		}
		u.binding.scheme.Ty = types.Resolve(u.binding.scheme.Ty)
	}
	tc.unfinished = nil
	return nil
}
