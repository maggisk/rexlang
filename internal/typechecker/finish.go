package typechecker

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file completes the typed tree of a module.
//
// While the checker goes through a module, it already builds the tree. But types
// still contain variables, and it does not know yet what definitions without a
// signature and impls need (see requirements.go). So about the use of something
// with a general type, it only notes what its type parameters stand for.
//
// At the end of the module all of that is known, and one walk over the tree makes
// it final:
//
//   - A variable that was worked out is replaced by what it stands for.
//   - A variable that stands for a parameter of a signature, an impl or a method is
//     replaced by that parameter.
//   - A variable that nothing decided becomes Int if it has to be a number, and
//     otherwise Never, which has no values.
//   - Definitions without signatures that use each other were inferred with one set
//     of variables. In each body they are replaced by the type parameters of that
//     definition. A variable that is not in its type is one that nothing decides.
//
// Then the evidence for each use follows from the types. For a trait and a type
// there is at most one impl, so there is nothing to choose. If evidence for Never
// is needed, it depends on the trait whether it matters which type it is: if every
// method first takes a value of it, none can ever run.

// finisher holds the state of completing a tree.
type finisher struct {
	tc *checker
	s  *requirementSolver
	// What the variables of definitions that were inferred together stand for in the
	// bodies around this place
	stands map[*types.Param]types.Type
	// The evidence that was worked out, by trait and by the arguments of the type,
	// whose place in memory tells types apart. Showing a Box (Box (Box Int)) can need
	// Show and Ord of what is in it, for which each needs both again
	found map[evidenceKey]*core.ByImpl
	// The derived impls that still need their method, and whether this is one of them
	make      []*instance
	inDerived bool
	// The variables that are left in the types of top-level definitions, and the
	// definition whose type says what the mention at hand needs. Both are for errors
	left  map[*types.Var]*definition
	asked *definition

	// Errors. What is wrong with a method itself is in unclear, and goes first:
	// in f 1 def it is def that needs a type, although f needs it too
	unclear, problems []error
}

type evidenceKey struct {
	trait, of *symbol.Symbol
	args      *types.Type
}

// looseTree is a test, or the mention of main that a program starts with. A test can
// know more traits than its module, and have other names for things.
type looseTree struct {
	expr   core.Expr
	traits map[*symbol.Symbol]*Trait
	print  types.Printer
}

// finishTrees completes everything that was checked since the last time. s says
// what each variable needs.
func (tc *checker) finishTrees(s *requirementSolver) error {
	f := &finisher{tc: tc, s: s, stands: map[*types.Param]types.Type{}, found: map[evidenceKey]*core.ByImpl{}, left: map[*types.Var]*definition{}}
	for _, u := range tc.unfinished {
		for _, v := range unknowns(u.binding.scheme.Ty) {
			if u.def.pattern == "" && !u.def.isPart() && f.left[v] == nil {
				f.left[v] = u.def
			}
		}
	}
	for _, u := range tc.unfinished {
		u.binding.scheme.Ty = f.typ(u.binding.scheme.Ty)
	}
	tc.unfinished = nil
	for _, inst := range tc.impls {
		link(inst.vars, inst.tree.Scheme.Params)
		inst.vars = nil
	}
	for _, d := range tc.signed {
		link(d.vars, d.def.sig.scheme.Params)
	}
	for _, m := range tc.methods {
		link(m.vars, m.tree.Scheme.Params)
		f.body(m.tree)
	}
	if tc.ownTree == nil { // otherwise this is about tests
		for _, d := range tc.definitions {
			f.binding(d.tree, tc.bindings[d.sym])
		}
	}
	traits, print := tc.traits, tc.print
	for _, l := range tc.loose {
		tc.traits, tc.print = l.traits, l.print
		f.expr(l.expr)
	}
	tc.traits, tc.print = traits, print
	for i := 0; i < len(f.make); i++ { // one can need others
		f.makeImpl(f.make[i])
	}
	methods := tc.methods
	tc.signed, tc.methods, tc.loose = nil, nil, nil
	clear(tc.general)
	if problems := append(f.unclear, f.problems...); len(problems) > 0 {
		return first(problems)
	}
	return tc.methodsEnd(methods)
}

// methodsEnd requires that no method without parameters needs itself to be worked out, as in
//
//	impl Decode Tree where
//	    decoder = map2 Tree (field "name" string) (field "kids" (list decoder))
//
// What is in a function does not count, because it runs later, if at all. This only follows mentions of
// such methods, and not what is in the definitions that a method mentions.
func (tc *checker) methodsEnd(methods []checkedMethod) error {
	needs := map[*core.Binding][]*core.Binding{}
	var worksOut func(b *core.Binding) []*core.Binding
	worksOut = func(b *core.Binding) []*core.Binding {
		if found, ok := needs[b]; ok {
			return found
		}
		var found []*core.Binding
		var all func(by *core.ByImpl)
		add := func(by *core.ByImpl, only *symbol.Symbol) {
			for _, m := range by.Impl.Methods {
				if m.PerUse && (only == nil || m.Sym == only) {
					found = append(found, m)
				}
			}
			for _, n := range by.Needs {
				if by, ok := n.(*core.ByImpl); ok {
					all(by)
				}
			}
		}
		all = func(by *core.ByImpl) { add(by, nil) }
		core.Walk(b.Body, func(e core.Expr) bool {
			if v, ok := e.(*core.Var); ok && v.Sym.Kind == symbol.Method && len(v.Evidence) > 0 {
				if by, ok := v.Evidence[0].(*core.ByImpl); ok {
					add(by, v.Sym)
				}
			}
			_, later := e.(*core.Lambda)
			return !later
		})
		needs[b] = found
		return found
	}
	for _, m := range methods {
		seen, queue := map[*core.Binding]bool{}, []*core.Binding{m.tree}
		for len(queue) > 0 && m.tree.PerUse {
			b := queue[0]
			queue = queue[1:]
			for _, next := range worksOut(b) {
				if next == m.tree {
					advice := "Use it inside of a function that runs later"
					if m.trait.Sym == tc.source.Json.Decode {
						advice = "For what is inside of the value, write succeed () |> andThen (\\_ -> decoder), which looks for the decoder when there is something to decode"
					}
					return errorAt(m.line, "in %s, '%s' takes no argument, so it is worked out where it is used, and that needs it again, so it would never end. %s", m.impl, m.method.sym.Name, advice)
				}
				if !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	return nil
}

// link makes variables that stood for type parameters stand for nothing else from
// now on.
func link(vars []*types.Var, params []*types.Param) {
	for i, v := range vars {
		v.Is = params[i]
	}
}

// binding completes a definition. b is what the checker found out about its type,
// or nil if it has no type parameters.
func (f *finisher) binding(tree *core.Binding, b *binding) {
	if b == nil {
		f.expr(tree.Body)
		tree.Scheme = types.Scheme{Ty: tree.Body.Type()}
		return
	}
	for _, p := range b.group {
		if i := slices.Index(b.inside, types.Type(p)); i >= 0 {
			f.stands[p] = b.scheme.Params[i]
		} else {
			f.stands[p] = f.undecided(p)
		}
	}
	tree.Scheme = types.Scheme{Params: b.scheme.Params, Constraints: b.scheme.Constraints, Ty: f.typ(b.scheme.Ty)}
	f.body(tree)
	for _, p := range b.group {
		delete(f.stands, p)
	}
	b.inside = nil
}

// body completes the body of a definition or method whose type is final.
func (f *finisher) body(tree *core.Binding) {
	f.expr(tree.Body)
	_, isFunction := tree.Body.(*core.Lambda)
	tree.PerUse = !isFunction && (len(tree.Scheme.Constraints) > 0 || tree.Sym.Kind == symbol.Method)
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// typ returns the final form of a type.
func (f *finisher) typ(ty types.Type) types.Type {
	switch t := ty.(type) {
	case *types.Param:
		if is := f.stands[t]; is != nil {
			return is
		}
	case *types.Var:
		if t.Is == nil {
			t.Is = f.undecided(t)
		}
		final := f.typ(t.Is)
		if len(f.stands) == 0 && !isCon(final, symbol.Never) { // see decidedBy
			t.Is = final
		}
		return final
	case types.TCon:
		if len(f.stands) == 0 {
			// Replacing a variable by what it is changes no type, so this can be
			// done in place. A type without any is not touched: others can use it
			for i, arg := range t.Args {
				switch arg := arg.(type) {
				case *types.Var:
					t.Args[i] = f.typ(arg)
				case types.TCon:
					f.typ(t.Args[i])
				}
			}
			return ty
		}
		return types.Map(t, func(leaf types.Type) types.Type { return f.typ(leaf) })
	}
	return ty
}

// decidedBy returns the top-level definition whose type has a variable that nothing
// decides, so that a signature can decide it, or nil.
func (f *finisher) decidedBy(ty types.Type) *definition {
	for v, ok := ty.(*types.Var); ok; v, ok = v.Is.(*types.Var) {
		if d := f.left[v]; d != nil {
			return d
		}
	}
	return nil
}

// undecided returns what becomes of a variable that nothing decides.
func (f *finisher) undecided(v types.Type) types.Type {
	if slices.Contains(f.s.needs[v], symbol.Num) {
		return types.TInt
	}
	return types.TNever
}

// ---------------------------------------------------------------------------
// Evidence
// ---------------------------------------------------------------------------

// asker is what needs evidence: the mention of a name, or something without one.
type asker struct {
	at      core.Expr
	mention *core.Var
	// Without a mention, what it looks like in the source, such as (==), and what it does with
	// values of which type: it compares values of type Int
	sign, does string
	of         types.Type
}

// evidence returns the evidence that a type has a trait, which something needs.
func (f *finisher) evidence(trait *symbol.Symbol, ty types.Type, from asker) core.Evidence {
	con, ok := ty.(types.TCon)
	if !ok {
		return core.Given{Constraint: types.Constraint{Trait: trait, Param: ty.(*types.Param)}}
	}
	if con.Sym == symbol.Never && trait != symbol.Num {
		if !f.tc.noValueNeeds(trait) {
			f.whichImpl(trait, from)
		}
		return core.NoValue{Trait: trait}
	}
	inst := f.tc.instance(trait, con.Target())
	if inst == nil && f.inDerived && con.Sym == symbol.Fun {
		inst = f.tc.shownFunction()
	}
	if inst == nil {
		f.problems = append(f.problems, f.tc.lacksInstance(trait, ty, int(from.at.Place().Line)))
		return nil
	}
	if trait == symbol.Num {
		return core.Number{Type: con.Sym}
	}
	if !f.inDerived {
		if err := f.tc.closed(inst, ty, int(from.at.Place().Line)); err != nil {
			f.problems = append(f.problems, err)
		}
	}
	if inst.how != nil && !inst.made {
		inst.made = true
		f.make = append(f.make, inst)
	}
	if len(con.Args) == 0 {
		if inst.evidence == nil {
			inst.evidence = &core.ByImpl{Impl: inst.tree}
		}
		return inst.evidence
	}
	key := evidenceKey{trait, con.Sym, &con.Args[0]}
	if known := f.found[key]; known != nil {
		return known
	}
	by := &core.ByImpl{Impl: inst.tree, Types: con.Args, Needs: make([]core.Evidence, len(inst.needs))}
	for i, n := range inst.needs {
		by.Needs[i] = f.evidence(n.trait, con.Args[n.argument], from)
	}
	f.found[key] = by
	return by
}

// noValueNeeds reports whether it makes no difference which impl of a trait a type without values
// has. Types in a module that nothing decides are like that, and its tests can use them.
func (tc *checker) noValueNeeds(trait *symbol.Symbol) bool {
	return trait != symbol.Num && tc.traits[trait].takesValue()
}

// takesValue reports whether every method of the trait takes a value of the type
// as its first argument. Then no method can run for a type without values.
func (t *Trait) takesValue() bool {
	return !slices.ContainsFunc(t.Methods, func(m traitMethod) bool {
		arg, _, ok := types.SplitFun(m.scheme.Ty)
		return !ok || arg != types.Type(m.self())
	})
}

// sayItInASignature is advice for everything that has a type.
const sayItInASignature = ". Use a definition at top level here, with a signature that says it"

// whichImpl reports that it matters which type something is, and nothing says it.
func (f *finisher) whichImpl(trait *symbol.Symbol, from asker) {
	tc, at := f.tc, from.mention
	if at == nil {
		f.problems = append(f.problems, errorAt(int(from.at.Place().Line), "cannot tell which impl of %s %s needs here: it %s of type %s, and nothing says what _ is%s",
			tc.print.Symbols(trait)[0], from.sign, from.does, tc.print.Type(from.of), sayItInASignature))
		return
	}
	name := at.Sym.Name
	isMethod := at.Sym.Kind == symbol.Method && at.Sym.Owner == trait
	advice := ""
	if isMethod && isCon(at.Types[0], symbol.Never) {
		write := fmt.Sprintf("rite Type:%s%s", name, tc.exampleOfMember(at.Sym))
		switch {
		case f.asked != nil:
			advice = fmt.Sprintf(". Say it in a signature of '%s', or w%s", f.asked.sym.Name, write)
		case trait == tc.source.Json.Decode: // what is decoded often goes to a function that has a signature
			advice = sayItInASignature + ", or w" + write
		default:
			advice = ". W" + write
		}
	} else {
		advice = tc.exampleOfUse(at)
	}
	err := errorAt(int(at.At.Line), "cannot tell which impl of %s '%s' needs here: its type is %s, and nothing says what _ is%s",
		tc.print.Symbols(trait)[0], name, tc.print.Type(at.Ty), advice)
	if isMethod {
		f.unclear = append(f.unclear, err)
	} else {
		f.problems = append(f.problems, err)
	}
}

// evidenceFor returns the constraints of something for which a use has evidence.
// A signature in a trait can ask for another trait of the trait's own type. An
// impl does not need to be told about that, see core.Method.
func evidenceFor(s *symbol.Symbol, scheme types.Scheme) []types.Constraint {
	if s.Kind != symbol.Method {
		return scheme.Constraints
	}
	others := slices.DeleteFunc(slices.Clone(scheme.Constraints[1:]), func(c types.Constraint) bool { return c.Param == scheme.Params[0] })
	return append(scheme.Constraints[:1:1], others...)
}

// ---------------------------------------------------------------------------
// The walk
// ---------------------------------------------------------------------------

func (f *finisher) exprs(exprs []core.Expr) {
	for _, e := range exprs {
		f.expr(e)
	}
}

func (f *finisher) expr(expr core.Expr) {
	switch e := expr.(type) {
	case *core.Int, *core.Float, *core.String, *core.Bool, *core.Unit:
		// These have a type without variables
	case *core.Var:
		e.Ty = f.typ(e.Ty)
		if len(e.Types) == 0 {
			return
		}
		if f.asked = nil; len(f.left) > 0 {
			f.asked = f.decidedBy(e.Types[0])
		}
		for i, ty := range e.Types {
			e.Types[i] = f.typ(ty)
		}
		b := f.tc.general[e.Sym]
		if b == nil {
			b = f.tc.lookup(e.Sym)
		}
		if len(b.scheme.Constraints) == 0 {
			return
		}
		constraints := evidenceFor(e.Sym, b.scheme)
		e.Evidence = make([]core.Evidence, len(constraints))
		for i, c := range constraints {
			e.Evidence[i] = f.evidence(c.Trait, e.Types[slices.Index(b.scheme.Params, c.Param)], asker{at: e, mention: e})
		}
	case *core.Lambda:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Body)
	case *core.App:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Func)
		f.expr(e.Arg)
	case *core.Let:
		e.Ty = f.typ(e.Ty)
		for _, b := range e.Group.Bindings {
			f.binding(b, f.tc.general[b.Sym])
		}
		f.expr(e.Body)
	case *core.If:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Cond)
		f.expr(e.Then)
		f.expr(e.Else)
	case *core.Match:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Scrutinee)
		for _, arm := range e.Arms {
			f.pattern(arm.Pat)
			f.expr(arm.Body)
		}
	case *core.Binary:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Left)
		f.expr(e.Right)
		operator := asker{at: e, sign: "(" + ast.BinopSym[e.Op] + ")", does: "compares values", of: e.Left.Type()}
		switch e.Op {
		case "Add", "Sub", "Mul", "Div":
			e.Evidence = f.evidence(symbol.Num, e.Ty, operator)
		default:
			if trait := f.tc.traitOfOperator(e.Op); trait != nil {
				e.Evidence = f.evidence(trait, e.Left.Type(), operator)
			}
		}
	case *core.Negate:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Expr)
		e.Evidence = f.evidence(symbol.Num, e.Ty, asker{at: e})
	case *core.List:
		e.Ty = f.typ(e.Ty)
		f.exprs(e.Items)
	case *core.Tuple:
		e.Ty = f.typ(e.Ty)
		f.exprs(e.Items)
	case *core.Record:
		e.Ty = f.typ(e.Ty)
		for _, field := range e.Fields {
			f.expr(field.Value)
		}
	case *core.Access:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Record)
	case *core.Update:
		e.Ty = f.typ(e.Ty)
		f.expr(e.Record)
		for _, c := range e.Changes {
			for i, part := range c.Path {
				c.Path[i].Record = f.typ(part.Record)
			}
			f.expr(c.Value)
		}
	case *core.Interp:
		f.exprs(e.Parts)
		e.Shows = make([]core.Evidence, len(e.Parts))
		for i, part := range e.Parts {
			if !isCon(part.Type(), symbol.String) {
				e.Shows[i] = f.evidence(f.tc.source.Prelude.Show, part.Type(), asker{at: part, sign: "${...}", does: "shows a value", of: part.Type()})
			}
		}
	case *core.Assert:
		f.expr(e.Expr)
	default:
		panic(fmt.Sprintf("unknown expression %T", expr))
	}
}

func (f *finisher) pattern(pat core.Pattern) {
	switch p := pat.(type) {
	case *core.PWild:
		p.Ty = f.typ(p.Ty)
	case *core.PVar:
		p.Ty = f.typ(p.Ty)
	case *core.PInt:
		p.Ty = f.typ(p.Ty)
	case *core.PFloat:
		p.Ty = f.typ(p.Ty)
	case *core.PString:
		p.Ty = f.typ(p.Ty)
	case *core.PBool:
		p.Ty = f.typ(p.Ty)
	case *core.PUnit:
		p.Ty = f.typ(p.Ty)
	case *core.PNil:
		p.Ty = f.typ(p.Ty)
	case *core.PCons:
		p.Ty = f.typ(p.Ty)
		f.pattern(p.Head)
		f.pattern(p.Tail)
	case *core.PTuple:
		p.Ty = f.typ(p.Ty)
		for _, item := range p.Items {
			f.pattern(item)
		}
	case *core.PCtor:
		p.Ty = f.typ(p.Ty)
		for _, arg := range p.Args {
			f.pattern(arg)
		}
	case *core.PRecord:
		p.Ty = f.typ(p.Ty)
		for _, field := range p.Fields {
			f.pattern(field.Pat)
		}
	default:
		panic(fmt.Sprintf("unknown pattern %T", pat))
	}
}

// ---------------------------------------------------------------------------
// The module as a whole
// ---------------------------------------------------------------------------

// addTree adds the module to the typed program, now that its tree is final. What
// comes after this is only about its tests.
func (tc *checker) addTree() error {
	m := &core.Module{ID: tc.module.ID, Source: tc.module.Source}
	for _, d := range tc.module.Types {
		info := tc.types[d.Sym]
		if info.Kind == aliasType {
			continue
		}
		t := &core.Type{Sym: info.Sym, Params: info.Params, Record: info.isRecord(), External: info.Kind == externalType}
		for _, c := range info.Ctors {
			t.Ctors = append(t.Ctors, &core.Ctor{Sym: c.sym, Args: c.Args, Fields: c.Fields})
		}
		m.Types = append(m.Types, t)
	}
	for _, d := range tc.module.Traits {
		t := &core.Trait{Sym: d.Sym}
		for _, method := range tc.traits[d.Sym].Methods {
			scheme := method.scheme
			scheme.Constraints = evidenceFor(method.sym, scheme)
			t.Methods = append(t.Methods, &core.Method{Sym: method.sym, Scheme: scheme})
		}
		m.Traits = append(m.Traits, t)
	}
	for _, d := range tc.module.Externals {
		m.Externals = append(m.Externals, &core.External{Sym: d.Sym, Scheme: tc.bindings[d.Sym].scheme})
	}
	var err error
	if m.Steps, err = tc.sortDefinitions(); err != nil {
		return err
	}
	tc.tree.Modules = append(tc.tree.Modules, m)
	if tc.module.Source.Entry {
		tc.tree.Entries = append(tc.tree.Entries, m)
	}
	tc.ownTree, tc.modules[m.ID] = m, m
	return nil
}
