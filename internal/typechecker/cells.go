package typechecker

import (
	"cmp"
	"maps"
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/symbol"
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
// type variables that the value of e accepts something of or that have to have a
// trait, if
//
//   - e is not just a value, such as a lambda, and
//   - e mentions a name that can create cells.
//
// A name can create cells if its definition mentions one that can, directly or
// through others. What its type says does not matter. Looking for a Pid in the
// result is not enough: in f (spawn ...) the caller of f decides what comes out.
//
// # Constants with constraints
//
// If the type of x keeps a constraint, such as Ord a => Set a, then x has no value
// before it is known which impls a use has. So e is evaluated again for each use
// (core.Binding.PerUse, see values.go). That makes it safe for x to have any type,
// because no two uses share anything. But with an e that creates cells, each use
// would silently get one of its own, so the rule does not allow that: without a
// signature x gets one type, and a signature with a constraint is an error. The same
// goes for a method of an impl that has no parameters, which is evaluated for each
// mention too (checkImplMethod).
//
// In the compiled program, such an x is a function that gets the impls of the use, and
// mentioning x calls it. The impls are passed in dictionaries (package ir), and many uses can
// share one of those. That shares nothing else: a dictionary only has functions in it, and a
// method without parameters is one of them, which is called for each mention.
//
// A method like renderAll = pmap f is not meant by that, although it mentions pmap,
// which starts actors. The call lacks an argument, so evaluating it runs no code at all
// (doesNothing), and the actors only come with the call that has all of them. Nobody
// expects to share those. This is only about who gets an actor of his own. Which types
// its users can have is another question, and for that pmap f still counts as something
// that can create cells: sharedByMethod does not ask whether an argument is missing.
//
// That only leaves cells of impls that the module of x does not know. If x is once,
// with once : New t => () -> t, a use can bring an impl of New that creates one. Then
// each use of x has cells of its own, as above.
//
// From here on, x has no constraints, and e is evaluated once for all uses.
//
// # Why that is enough
//
// Take a type variable a that the rule makes general. It belongs to e alone:
// nothing outside of e has a type with a in it. And since x does not need a trait of
// it, nothing that e does depends on a: if e uses an impl for a type with a in it,
// such as Show (Box a), that impl needs nothing of a.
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
// What e mentions can itself be a constant with constraints. Then e evaluates it,
// with impls that nobody knew where it was defined. If one of those can create
// cells, e counts as something that does, and is not just a value (see isValue).
//
// A local definition with a signature has a general type also where it is used before it is checked: in a let rec, by the
// others. So what the bodies mention is collected first (cellsIn).
//
// Here, what a name mentions is the symbol that it stands for. Two things with one
// name are told apart, and a local variable is never taken for something else.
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
// function that it got. cellsByType looks at all of these places. Something that
// can stand for a cell without showing it, such as a number in a type with a
// parameter, counts as accepting values. See analyzeTypes.
//
// # Trait methods
//
// Which impl runs depends on a type. If that type is known, so is the impl, since
// it stands in the module of the trait or of the type, and the module knows the
// impls of all modules that it imports, also through others. So a trait counts if
// some impl that the module knows can create cells. Names that need this trait of a
// type variable can end up with that impl, so they count too.
//
// If the type is a variable, the impl can be one that is written later. It has to
// work for every choice of the method's other variables, so the type of the method
// decides, as for an external. But an external does nothing before it has all its
// arguments, and an impl is Rex code. With
//
//	trait Swap t where
//	    swap : t -> b -> b
//
// an impl could create a cell once it has the t, and return a function that keeps
// it. The type does not tell, so checkImplMethod rejects such an impl.
//
// Derived impls (derive.go) need no attention. They do nothing before they have all arguments. That
// goes for decoder too, which has none: it is Decoder (\json -> ...), so evaluating it only makes a
// function. When they run, they only use the same trait for what is in a value. So if they can create a
// cell, it is through another impl, and because of that one the trait counts already.
//
// Card:decode is decodeString Card:decoder, so it counts as a mention of Decode.
//
// The trait's own variable is left out of this. As long as nobody has chosen it,
// it belongs to an enclosing function, or x has a constraint on it. And it says
// nothing about the other variables: if it is chosen to contain one of them, it is
// known, and so is the impl.
//
// A method can also be a constant, as in cell : Pid t, or have an impl without
// parameters. Evaluating such an impl must not create cells. It can mention a constant
// that does, or lack arguments for a call that would, as above. So it is safe whether
// its value is kept or not. Only an impl that its module does not know can still create
// a cell there, before its own method has all arguments, and for that sharedByMethod
// requires that it accepts no type that a use can choose.

// cellSource says what makes it possible that cells are created: an impl, such as
// Show Dice, or if that is "" the code itself. It is nil if nothing does.
type cellSource struct{ impl string }

// through names the impl for an error message, if it is one.
func (c *cellSource) through() string {
	if c.impl == "" {
		return ""
	}
	return " (through the impl " + c.impl + ")"
}

// cellsByType says whether a function without visible code can create cells: if
// it can hand out something that accepts values of a type variable. It has all the
// arguments that its type shows.
func (tc *checker) cellsByType(ty types.Type) *cellSource {
	for {
		param, result, ok := types.SplitFun(ty)
		if !ok {
			if len(tc.accepted(ty)) > 0 {
				return &cellSource{}
			}
			return nil
		}
		found := false
		tc.visitUsage(param, gives, func(_ types.Type, u usage) {
			found = found || u&takesTaker != 0
		})
		if found {
			return &cellSource{}
		}
		ty = result
	}
}

// noteCells remembers that the expression which is being checked can create cells,
// if it can.
func (tc *checker) noteCells(source *cellSource) {
	if source != nil && (tc.cells == nil || source.impl == "") {
		tc.cells = source
	}
}

// mentionsName notes what mentioning a name can do.
func (tc *checker) mentionsName(b *binding) {
	tc.noteCells(b.makesCells)
	for _, c := range b.scheme.Constraints { // a method needs its own trait
		tc.mentionsTrait(c.Trait)
	}
}

// mentionsTrait notes what running any impl of a trait can do.
func (tc *checker) mentionsTrait(trait *symbol.Symbol) { tc.noteCells(tc.cellTraits[trait]) }

// findCellMakers works out which names and traits of the module can create cells
// by following what each definition and impl mentions. more holds impls that a
// test is going to import.
func (tc *checker) findCellMakers(more map[instanceKey]*instance) {
	// The nodes of the graph are definitions, traits (both *symbol.Symbol) and
	// impls (*instance)
	found := map[any]*cellSource{}
	var queue []any
	mark := func(node any, source *cellSource) {
		if source == nil || found[node] != nil {
			return
		}
		if inst, ok := node.(*instance); ok && source.impl == "" {
			source = &cellSource{inst.name()}
		}
		found[node] = source
		queue = append(queue, node)
	}
	users := map[any][]any{}
	use := func(user any, node any) { users[node] = append(users[node], user) }

	own := map[*symbol.Symbol]bool{}
	for _, d := range tc.definitions {
		own[d.sym] = true
	}
	mentions := func(user any, expr ast.Expr) {
		seen := map[*symbol.Symbol]bool{}
		tc.mentionsIn(expr, func(s *symbol.Symbol) {
			if s.Kind == symbol.Local || seen[s] {
				return
			}
			seen[s] = true
			if own[s] {
				use(user, s)
				return
			}
			b := tc.lookup(s)
			mark(user, b.makesCells)
			for _, c := range b.scheme.Constraints { // a method needs its own trait
				use(user, c.Trait)
			}
		}, func(trait *symbol.Symbol) { use(user, trait) })
	}
	for _, d := range tc.definitions {
		mentions(d.sym, d.body)
	}
	ownImpls := map[*instance]bool{}
	for _, inst := range tc.impls {
		ownImpls[inst] = true
		mentions(inst, inst.decl)
	}
	known := slices.AppendSeq(slices.Collect(maps.Values(more)), maps.Values(tc.instances))
	slices.SortFunc(known, func(a, b *instance) int {
		return cmp.Or(compareSymbols(a.trait.Sym, b.trait.Sym), compareSymbols(a.target.Type, b.target.Type), cmp.Compare(a.target.Size, b.target.Size))
	})
	for _, inst := range known {
		use(inst.trait.Sym, inst)
		mark(inst, inst.makesCells)
		for _, n := range inst.needs {
			use(inst, n.trait)
		}
	}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, user := range users[node] {
			mark(user, found[node])
		}
	}

	tc.cellTraits = map[*symbol.Symbol]*cellSource{}
	for node, source := range found {
		switch n := node.(type) {
		case *symbol.Symbol:
			if n.Kind == symbol.Trait {
				tc.cellTraits[n] = source
			} else if b := tc.bindings[n]; b != nil {
				// One without a signature has no binding yet, but gets to know
				// this from its body. See inferDefinitions
				b.makesCells = source
			}
		case *instance:
			if ownImpls[n] {
				n.makesCells = source
			}
		}
	}
}

// mentionsIn calls name for every name in an expression, and trait for the traits that something else in it uses.
func (tc *checker) mentionsIn(expr ast.Expr, name, trait func(*symbol.Symbol)) {
	ast.Walk(expr, func(e ast.Expr) bool {
		switch e := e.(type) {
		case ast.Var:
			name(e.Sym)
		case ast.TaggedTemplate:
			name(e.Sym)
		case ast.TypeMember: // the type decides later which trait it is
			for _, t := range tc.traits {
				if _, ok := t.method(e.Member); ok || e.Member == "decode" && t.Sym == tc.source.Json.Decode {
					trait(t.Sym)
				}
			}
		case ast.Binop:
			if t := tc.traitOfOperator(e.Op); t != nil {
				trait(t)
			}
		case ast.StringInterp:
			trait(tc.source.Prelude.Show)
		}
		return true
	})
}

// cellsIn says what in local definitions can create cells, before they are checked. They are known to be functions that use
// each other. A name in them that has no type yet is one of them, is defined in one of them, or has no general type.
func (tc *checker) cellsIn(defs []*definition) *cellSource {
	outer := tc.cells
	tc.cells = nil
	for _, d := range defs {
		tc.mentionsIn(d.body, func(s *symbol.Symbol) {
			if b := tc.lookup(s); b != nil {
				tc.mentionsName(b)
			}
		}, tc.mentionsTrait)
	}
	found := tc.cells
	tc.cells = outer
	return found
}

// sharedVariable looks for a type variable of a signature that cannot stand for
// every type, because evaluating an expression of type ty can have created a cell
// for it. It returns nil if there is none. The definition that the expression is
// from has just been checked. fixed holds variables that are no problem.
func (tc *checker) sharedVariable(expr ast.Expr, ty types.Type, fixed []*types.Var) *types.Var {
	if tc.cells == nil || tc.isValue(expr) {
		return nil
	}
	var found *types.Var
	for accepted := range tc.accepted(ty) {
		v, ok := accepted.(*types.Var)
		if ok && v.Rigid != "" && !slices.Contains(fixed, v) && (found == nil || v.ID < found.ID) {
			found = v
		}
	}
	return found
}

// sharedByMethod does the same for a method of an impl. body is evaluated once
// all its parameters are given, which can be before the method has all the
// arguments that its type shows.
func (tc *checker) sharedByMethod(inst *instance, body ast.Expr, ty types.Type) *types.Var {
	fun, isFun := body.(ast.Fun)
	if !isFun {
		return tc.sharedVariable(body, ty, nil)
	}
	for isFun {
		_, result, ok := types.SplitFun(ty)
		if !ok {
			return nil
		}
		body, ty = fun.Body, result
		fun, isFun = body.(ast.Fun)
	}
	if _, _, more := types.SplitFun(ty); !more {
		return nil // only runs with all arguments
	}
	// What the type arguments of the impl stand for is fixed by now
	return tc.sharedVariable(body, ty, inst.vars)
}

// isValue reports whether evaluating an expression can create no cells. It only looks
// at the expression itself: a call can always create some.
func (tc *checker) isValue(expr ast.Expr) bool {
	return isBuilt(expr, func(head ast.Expr, args int) bool {
		v, ok := head.(ast.Var)
		if !ok {
			method, isDecode, err := tc.methodOf(head.(ast.TypeMember))
			return err == nil && !isDecode && args == 0 && arity(method.scheme.Ty) > 0
		}
		if v.Sym.Kind == symbol.Constructor {
			return true
		}
		b := tc.lookup(v.Sym)
		switch {
		case args > 0:
			return false
		case v.Sym.Kind == symbol.Method:
			// This evaluates what an impl has for it. If that is no function, it can
			// create cells. See checkImplMethod for those that are one
			return arity(b.scheme.Ty) > 0
		case b == nil || b.parameters > 0:
			return true
		}
		// A constant with constraints is worked out where it is mentioned. With an
		// impl that nobody knew where it was defined, that can create cells
		return !slices.ContainsFunc(b.scheme.Constraints, func(c types.Constraint) bool { return tc.cellTraits[c.Trait] != nil })
	})
}
