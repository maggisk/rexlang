package typechecker

import (
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// This file makes sure that one actor works with one type of message. With
//
//	cell = spawn \me -> ...
//
// cell may not become a Pid a for every a: one user would send it a String and
// another read an Int. Host code can create other things like that, so here
// anything that accepts values and hands them out again later is called a cell.
//
// # The rule
//
// The type of a definition x = e is made general (see generalize) except for the
// type variables that the value of e accepts something of, if
//
//   - e is not just a value, such as a lambda, and
//   - e mentions a name that can create cells.
//
// A name can create cells if its definition mentions one that can, directly or
// through others. What its type says does not matter. Looking for a Pid in the
// result is not enough: in f (spawn ...) the caller of f decides what comes out.
//
// # Why that is enough
//
// Take a type variable a that the rule makes general. It belongs to e alone:
// nothing outside of e has a type with a in it.
//
// Suppose the value of e only hands out something of type a. Then e also has its
// type with the empty type in place of a. A value that claims to hand out
// something of the empty type never does, so it can be used as one that hands
// out something of any type. This holds no matter what e created, and every use
// can choose its own a.
//
// Otherwise no cell that e created involves a. To see that, look at the code that
// runs while e is evaluated:
//
//   - Code that e mentions, that those names mention, and so on. None of it
//     creates cells. An operator such as == counts as a mention of its trait, and
//     a string with ${...} as a mention of Show.
//   - Code that e got through something without a general type: the parameter of
//     an enclosing function, or a cell. That code can create cells. But its type
//     was fixed outside of e, so it has no a in it, and neither have its cells.
//
// So the types of all cells are the same for every choice of a. Evaluating an
// expression keeps its type, and here it does so for every choice at once. The
// value has all of these types, and every use can choose its own a.
//
// Both parts rely on impls being found from values while the program runs: there
// is no value of the empty type, so no impl for it ever runs. If impls are passed
// along instead (plan step 3), a constant that needs an impl for its own type
// variable has to be evaluated for each use.
//
// What remains is to say which names can create cells where there is no
// definition to look at.
//
// # Externals
//
// The code of an external is not visible, but it has to work for every choice of
// its type variables. If nothing that it hands out accepts something of type a,
// then whatever it created, no a can be put in after the call. All that comes out
// are the ones that were given to this call, so it is like the first part above.
// An external hands something out as its result, and also by passing it to a
// function that it got. givesAccess looks at all of these places. Something that
// can stand for a cell without showing it, such as a number in a type with a
// parameter, counts as accepting values. See analyzeTypes.
//
// # Trait methods
//
// Which impl runs depends on a type. If that type is known, so is the impl, since
// it stands in the module of the trait or of the type. So a trait counts if some
// impl that the module knows can create cells. Names that need this trait of a
// type variable can end up with that impl, so they count too.
//
// If the type is a variable, the impl can be one that is written later. Such a
// method counts if it has type variables besides the one of the trait, because
// the impl can create a cell for those. The trait's own variable is different.
// As long as nobody has chosen it, it belongs to an enclosing function and not to
// e, or there is no value of that type to find an impl with.

// givesAccess reports whether an external with a type can hand out something
// that accepts values of a type variable.
func (tc *checker) givesAccess(ty types.Type) bool {
	visited := map[string]bool{}
	for {
		param, result, ok := types.SplitFun(ty)
		if !ok {
			return tc.hasAccess(ty, false, visited)
		}
		if tc.hasAccess(param, true, visited) {
			return true
		}
		ty = result
	}
}

// hasAccess looks for such a thing in a value that the host receives, or else
// hands out.
func (tc *checker) hasAccess(ty types.Type, received bool, visited map[string]bool) bool {
	if !received && len(tc.accepted(ty)) > 0 {
		return true
	}
	con, ok := types.Prune(ty).(types.TCon)
	if !ok {
		return false
	}
	if con.Name == "Fun" {
		// Whoever calls a function hands out the argument and receives the result
		return tc.hasAccess(con.Args[0], !received, visited) || tc.hasAccess(con.Args[1], received, visited)
	}
	info := tc.types[con.Name]
	if info == nil || info.Kind == externalType {
		for _, arg := range con.Args {
			// The host can put something into an external type and take something
			// out of it. A tuple only contains it
			if tc.hasAccess(arg, received, visited) || con.Name != "Tuple" && tc.hasAccess(arg, !received, visited) {
				return true
			}
		}
		return false
	}
	// A type can contain itself
	key := types.TypeToString(con)
	if received {
		key += " received"
	}
	if visited[key] {
		return false
	}
	if len(visited) > 1000 {
		return true // it contains itself with ever larger arguments: assume the worst
	}
	visited[key] = true
	for _, arg := range con.Args {
		if tc.hasAccess(arg, received, visited) {
			return true
		}
	}
	values := info.substitution(con.Args)
	for _, ctor := range info.Ctors {
		for _, arg := range ctor.Args {
			if tc.hasAccess(substituteNames(arg, values), received, visited) {
				return true
			}
		}
	}
	return false
}

// canMakeCells reports whether mentioning a name can create cells.
func (tc *checker) canMakeCells(b *binding) bool {
	if b.makesCells {
		return true
	}
	for _, c := range b.scheme.Constraints { // a method needs its own trait
		if tc.cellTraits[c.Trait] {
			return true
		}
	}
	return false
}

// runsImpl notes that the expression which is being checked can run any impl of a
// trait.
func (tc *checker) runsImpl(trait string) {
	if tc.cellTraits[trait] {
		tc.cells = true
	}
}

// findCellMakers works out which names and traits of the module can create cells
// by following what each definition and impl mentions. The impls that are known
// decide, so a test that imports more of them has to do it again.
func (tc *checker) findCellMakers() {
	own := map[string]bool{}
	for _, d := range tc.top.definitions {
		own[d.name] = true
	}
	found := map[string]bool{}
	var queue []string
	mark := func(node string) {
		if !found[node] {
			found[node] = true
			queue = append(queue, node)
		}
	}
	users := map[string][]string{}
	use := func(user, node string) { users[node] = append(users[node], user) }
	mentions := func(user string, names []string) {
		for _, name := range names {
			if method, ok := strings.CutPrefix(name, memberPrefix); ok {
				for _, trait := range tc.traits {
					if _, ok := trait.method(method); ok {
						use(user, traitPrefix+trait.Name)
					}
				}
			} else if own[name] || strings.HasPrefix(name, traitPrefix) {
				use(user, name)
			} else if b := tc.imported(name); b != nil {
				if b.makesCells {
					mark(user)
				}
				for _, c := range b.scheme.Constraints {
					use(user, traitPrefix+c.Trait)
				}
			}
		}
	}
	for _, d := range tc.top.definitions {
		mentions(d.name, d.mentions)
	}
	for _, impl := range tc.top.impls {
		mentions(traitPrefix+impl.TraitName, namesUsedByImpl(impl))
	}
	for _, inst := range tc.instances {
		if inst.makesCells {
			mark(traitPrefix + inst.trait.Name)
		}
		for _, n := range inst.needs {
			use(traitPrefix+inst.trait.Name, traitPrefix+n.trait)
		}
	}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, user := range users[node] {
			mark(user)
		}
	}

	tc.cellTraits = map[string]bool{}
	for node := range found {
		if trait, ok := strings.CutPrefix(node, traitPrefix); ok {
			tc.cellTraits[trait] = true
		} else if b := tc.globals[node]; b != nil {
			// One without a signature has no binding yet, but gets to know this
			// from its body. See inferDefinitions
			b.makesCells = true
		}
	}
	for _, inst := range tc.impls {
		inst.makesCells = tc.cellTraits[inst.trait.Name]
	}
}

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

// hasOtherVariables reports whether a trait method has type variables besides
// the one of the trait.
func hasOtherVariables(scheme types.Scheme, param string) bool {
	for _, name := range scheme.Vars {
		if name != param {
			return true
		}
	}
	return false
}

// sharedVariable looks for a type variable of a signature that cannot stand for
// every type, because the definition can have created a cell for it. It returns
// nil if there is none. The definition has just been checked, and ty is its type.
func (tc *checker) sharedVariable(body ast.Expr, ty types.Type) *types.Var {
	if !tc.cells || isValue(body) {
		return nil
	}
	var found *types.Var
	for accepted := range tc.accepted(ty) {
		if v, ok := accepted.(*types.Var); ok && v.Rigid != "" && (found == nil || v.ID < found.ID) {
			found = v
		}
	}
	return found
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
