package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// ---------------------------------------------------------------------------
// Definitions at top level
// ---------------------------------------------------------------------------

// groupDefinitions sorts the definitions of a module into groups that have to be
// inferred together, because they use each other. Each group comes after those
// it uses. The type of a definition with a signature is known, so it always
// forms a group of its own.
func (tc *checker) groupDefinitions(top *topLevel) ([][]*definition, error) {
	defs := top.definitions
	index := indexByName(defs)
	names := make([][]string, len(defs))
	uses := make([][]int, len(defs))
	unsigned := make([][]int, len(defs)) // the uses that decide a type
	for i, d := range defs {
		names[i] = namesUsed(d.body)
		uses[i] = index.of(names[i])
		for _, j := range uses[i] {
			if defs[j].sig == nil {
				unsigned[i] = append(unsigned[i], j)
			}
		}
	}
	if err := checkCycles(defs, uses); err != nil {
		return nil, err
	}
	cellMakers := tc.findCellMakers(top, names)

	var groups [][]*definition
	for _, component := range components(inOrder(len(defs)), unsigned) {
		group := make([]*definition, len(component))
		for i, j := range component {
			d := defs[j]
			group[i] = d
			switch {
			case d.name == "_":
			case d.sig != nil:
				tc.globals[d.name] = &binding{scheme: d.sig.scheme, makesCells: cellMakers[d.name]}
			default:
				delete(tc.globals, d.name) // hides a name from the Prelude or an import
			}
		}
		groups = append(groups, group)
	}
	return groups, nil
}

// checkCycles rejects constants that are defined through themselves. For
// x = f 1 with f n = x + n there is no value to start with. For a constant that
// only mentions itself inside of a function there would be, but the Go backend
// cannot create it. uses holds the numbers of the definitions that each uses.
func checkCycles(defs []*definition, uses [][]int) error {
	for _, component := range components(inOrder(len(defs)), uses) {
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
	tc.frame = frame{}
	if group[0].sig != nil {
		return tc.checkSigned(group[0])
	}
	bindings, err := tc.inferDefinitions(group, true)
	if err != nil {
		return err
	}
	for i, d := range group {
		b := bindings[i]
		tc.inferred = append(tc.inferred, b)
		if d.name != "_" {
			tc.globals[d.name] = b
			if len(unknowns(b.scheme.Ty)) > 0 {
				tc.unfinished = append(tc.unfinished, unfinishedType{d, b})
			}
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
	vars := make(map[string]types.Type, len(scheme.Vars))
	for _, name := range scheme.Vars {
		vars[name] = tc.rigid(name)
	}
	ty := tc.withVariables(scheme, vars)
	why := because{kind: becauseSignature, name: d.label(), whole: ty}
	if err := tc.check(d.body, expected{ty, why}); err != nil {
		return atLine(err, d.line)
	}
	if err := tc.finishFrame(); err != nil {
		return atLine(err, d.line)
	}
	if v := tc.sharedByUses(d.body, ty, 0); v != nil {
		return errorAt(d.sig.line, "the signature of '%s' says that %s can be any type, but '%s' is one actor, or something that uses one, and an actor works with one type. Write that type instead of %s. If '%s' is a function that starts actors, write out its parameters",
			d.name, v.Rigid, d.name, v.Rigid, d.name)
	}
	tc.signed = append(tc.signed, signedDefinition{d, vars})
	return nil
}

// ---------------------------------------------------------------------------
// Actors
// ---------------------------------------------------------------------------
//
// Evaluating
//
//	cell = spawn \me -> ...
//
// creates one actor, which must not accept a String for one user and an Int for
// another. So if evaluating an expression can create an actor, the variables
// that its value accepts something of are not generalized: every use has to
// agree on them. Variables that it only hands out something of are no problem.
//
// What counts is what a name can do, not what it does: spawn creates actors, and
// so can everything that uses it, unless its type shows that they do not get
// out. The same goes for other things that host code can create and that hold
// values, so the code calls them cells. See binding.makesCells.

// after returns the type of what a definition returns, given its type and how
// many parameters it has.
func after(ty types.Type, parameters int) types.Type {
	for range parameters {
		_, result, ok := types.SplitFun(ty)
		if !ok {
			break
		}
		ty = result
	}
	return ty
}

// handsOutCells reports whether what a definition returns can accept something
// of a type variable.
func (tc *checker) handsOutCells(ty types.Type, parameters int) bool {
	return len(tc.accepted(after(ty, parameters))) > 0
}

// parameters counts the parameters that a definition has in the source.
func parameters(body ast.Expr) int {
	n := 0
	for {
		fun, ok := body.(ast.Fun)
		if !ok {
			return n
		}
		n++
		body = fun.Body
	}
}

// arrows counts the arguments that a function type has.
func arrows(ty types.Type) int {
	n := 0
	for {
		_, result, ok := types.SplitFun(ty)
		if !ok {
			return n
		}
		n++
		ty = result
	}
}

// sharedByUses looks for a variable of a signature that a cell is bound to,
// although the cell is created once for many uses. It returns nil if there is
// none. body is the definition that was just checked, and ty its type. The
// first so many parameters do not help, because they are given once as well.
func (tc *checker) sharedByUses(body ast.Expr, ty types.Type, given int) *types.Var {
	for range given {
		body = body.(ast.Fun).Body
	}
	if !tc.cells || isValue(body) {
		return nil
	}
	var found *types.Var
	for accepted := range tc.accepted(after(ty, given)) {
		if v, ok := accepted.(*types.Var); ok && v.Rigid != "" && (found == nil || v.ID < found.ID) {
			found = v
		}
	}
	return found
}

// findCellMakers returns which names of the module can create cells: those
// whose definition uses a name that can. names holds the names that each
// definition uses.
//
// An impl can do more than the type of the trait's method shows: the a in
// copy : a -> a can stand for a type with a cell. So a name also counts if it
// uses a method of which some impl creates cells. In the result, the trait
// stands under traitPrefix and its name.
func (tc *checker) findCellMakers(top *topLevel, names [][]string) map[string]bool {
	own := map[string]*definition{}
	for _, d := range top.definitions {
		own[d.name] = d
	}
	found := map[string]bool{}
	var queue []string
	mark := func(name string) {
		if d := own[name]; d != nil && d.sig != nil && !tc.handsOutCells(d.sig.scheme.Ty, parameters(d.body)) {
			return // its type shows that no cell gets out
		}
		if !found[name] {
			found[name] = true
			queue = append(queue, name)
		}
	}
	users := map[string][]string{} // from a name to what uses it
	use := func(user, name string) { users[name] = append(users[name], user) }
	useMethod := func(user string, trait *Trait, method string) {
		switch m, ok := trait.method(method); {
		case !ok:
		case m.makesCells:
			mark(user)
		case m.returnsParam:
			use(user, traitPrefix+trait.Name)
		}
	}
	usesNames := func(user string, names []string) {
		for _, name := range names {
			if method, ok := strings.CutPrefix(name, memberPrefix); ok {
				for _, trait := range tc.traits {
					useMethod(user, trait, method)
				}
			} else if own[name] != nil {
				use(user, name)
			} else if b := tc.imported(name); b != nil && b.trait != "" {
				useMethod(user, tc.traits[b.trait], name[strings.LastIndex(name, ".")+1:])
			} else if b != nil && b.makesCells {
				mark(user)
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
	for i, b := range bindings {
		// What its variables need is not complete yet. An impl could create a
		// cell for any of them, so unlike with a signature, one is enough.
		b.makesCells = tc.cells && len(namedVariables(after(b.scheme.Ty, parameters(defs[i].body)))) > 0
	}
	tc.cells = tc.cells || outerCells
	return bindings, nil
}

// generalize turns the types of definitions into types that hold for every
// choice of the variables that belong to the definitions alone. Those are the
// variables of a deeper level than the current one.
func (tc *checker) generalize(tys []types.Type) []*binding {
	bindings := make([]*binding, len(tys))
	own := map[string]*types.Var{}
	for i, ty := range tys {
		scheme := types.Scheme{}
		scheme.Ty = types.Map(ty, func(leaf types.Type) types.Type {
			if v, ok := leaf.(*types.Var); ok && v.Rigid == "" && v.Level > tc.level {
				name := types.GeneratedName(v.ID)
				own[name] = v
				v.Is = types.TVar{Name: name}
				leaf = v.Is
			}
			// An earlier definition of the group can have named it
			if v, ok := leaf.(types.TVar); ok && own[v.Name] != nil && !slices.Contains(scheme.Vars, v.Name) {
				scheme.Vars = append(scheme.Vars, v.Name)
			}
			return leaf
		})
		for _, name := range scheme.Vars {
			for _, trait := range slices.Sorted(slices.Values(own[name].Traits)) {
				scheme.Constraints = append(scheme.Constraints, types.Constraint{Trait: trait, Var: name})
				tc.required = append(tc.required, requirement{trait: trait, ty: types.TVar{Name: name}, line: tc.line})
			}
		}
		bindings[i] = &binding{scheme: scheme, open: true}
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
	if recursive {
		index := indexByName(defs)
		uses := make([][]int, len(defs))
		for i, d := range defs {
			uses[i] = index.of(namesUsed(d.body))
		}
		if err := checkCycles(defs, uses); err != nil {
			return err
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
		defer func() {
			// New impls stay known, because what the test requires is settled
			// later
			for key, inst := range tc.instances {
				if outer.instances[key] == nil {
					outer.instances[key] = inst
				}
			}
			tc.declarations = outer
		}()
	}
	tc.frame = frame{level: 1}
	for _, expr := range test.Body {
		if err := tc.checkTestStep(expr); err != nil {
			return atLine(err, exprLine(expr))
		}
	}
	return tc.finishFrame()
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
	tc.frame = frame{}
	for _, u := range tc.unfinished {
		tc.line = u.def.line
		for _, v := range unknowns(u.binding.scheme.Ty) {
			if slices.Contains(v.Traits, numTrait) {
				if c := tc.unify(v, types.TInt); c != nil {
					return atLine(tc.explain(c, expected{ty: v}, types.TInt, nil), u.def.line)
				}
			}
		}
	}
	// All errors come before the first name, because definitions share variables
	for _, u := range tc.unfinished {
		ty := u.binding.scheme.Ty
		if left := unknowns(ty); len(left) > 0 && (u.def.exported || exported[u.def.name]) {
			s := types.Strings(ty, left[0])
			return errorAt(u.def.line, "the type of '%s' is not fully known: in %s, nothing says what %s is. Other modules could disagree about it, so add a signature that says it",
				u.def.label(), s[0], s[1])
		}
	}
	for _, u := range tc.unfinished {
		for _, v := range unknowns(u.binding.scheme.Ty) {
			v.Is = types.TVar{Name: types.GeneratedName(v.ID)}
		}
		u.binding.scheme.Ty = types.Resolve(u.binding.scheme.Ty)
	}
	return nil
}
