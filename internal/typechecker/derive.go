package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/derive"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file gives every type impls of Show, Eq and Ord that nobody wrote. docs/derive-spec.md
// says which types have which, and what they do.
//
// The rest of the checker treats them like those in the source. They are found by instance, and
// come into being in three steps, each only if something needs it:
//
//  1. Types depend on the heads of impls alone. So the first time that something asks for an impl
//     of a type that has none, derive makes a head for it.
//  2. What an impl needs of the type arguments follows from what is in a value: showing a
//     Box a shows an a. That is one requirement for each argument of each constructor, and
//     requirements.go finds out what they lead to, together with the bodies of those impls that
//     are in the source. It also finds the types that cannot have an impl, because there is none for
//     something that they contain. Whether there is can depend on such a body, or on
//     another derived impl. So it is only known at the end of the module, and has nothing to do
//     with the order of anything.
//  3. If evidence refers to the impl, makeImpl makes its method, and adds it to the module of
//     the type. Evidence for what is in a value can refer to others, for which the same is done.
//
// A type of another module can get its impl here too, if that module had no use for it. From
// then on, the modules that are checked later use that one (program.derived).
//
// Functions need care. There is no impl of Show for them that a program could use, but the derived
// one of a type shows a function that is in a value as <function>. For that, the Prelude has one
// that only the evidence in derived impls refers to (shownFunction).

// derivation returns how impls of a trait are derived, or nil if they are not.
func (p *program) derivation(trait *symbol.Symbol) *derive.Trait {
	for _, t := range p.derives {
		if t.Sym == trait {
			return t
		}
	}
	return nil
}

// instance returns the impl of a trait for a type: the one in the source, or else a derived one.
// It returns nil if there is none. A derived one can turn out to be impossible, see
// requirementSolver.impossible.
func (tc *checker) instance(trait *symbol.Symbol, target types.Target) *instance {
	key := instanceKey{trait, target}
	if inst := tc.instances[key]; inst != nil {
		return inst
	}
	if inst := tc.program.derived[key]; inst != nil {
		return inst
	}
	if inst := tc.heads[key]; inst != nil {
		return inst
	}
	how := tc.derivation(trait)
	if how == nil {
		return nil
	}
	info := tc.types[target.Type]
	switch {
	case target.Type == symbol.Tuple:
	case info == nil || target.Type.Module == nil || info.Kind == aliasType: // those that are built in have their impls in the Prelude
		return nil
	case info.Kind == externalType && !how.SaysLittle:
		return nil
	}
	return tc.derive(key, how)
}

// derive makes the head of an impl.
func (tc *checker) derive(key instanceKey, how *derive.Trait) *instance {
	inst := &instance{trait: tc.traits[key.trait], target: key.target, how: how, pending: true, needs: tc.needs[key]}
	line, names := key.trait.Line, make([]string, key.target.Size)
	for i := range names {
		names[i] = types.Letters(i)
	}
	inst.home = key.target.Type.Module
	if info := tc.types[key.target.Type]; info != nil {
		line, names = info.line, paramNames(info.Params)
	} else if inst.home = tc.source.Prelude.ID; key.target.Type == symbol.Fun {
		names = []string{"a", "b"}
	}
	scheme := types.Scheme{Params: make([]*types.Param, len(names))}
	args := make([]types.Type, len(names))
	for i, name := range names {
		scheme.Params[i] = &types.Param{Name: name}
		args[i] = scheme.Params[i]
	}
	scheme.Ty = types.TCon{Sym: key.target.Type, Args: args}
	inst.tree = &core.Impl{Trait: key.trait, Target: key.target, Scheme: scheme, Line: line, Derived: true}
	tc.heads[key] = inst
	return inst
}

// shownFunction returns the impl that shows a function in a value as <function>.
func (tc *checker) shownFunction() *instance {
	key := instanceKey{tc.source.Prelude.Show, types.Target{Type: symbol.Fun}}
	if inst := tc.program.derived[key]; inst != nil {
		return inst
	}
	inst := tc.derive(key, tc.derivation(key.trait))
	inst.pending = false
	tc.program.derived[key] = inst
	return inst
}

// shape returns what the values of the type of a derived impl look like.
func (tc *checker) shape(inst *instance) derive.Shape {
	ty := inst.tree.Scheme.Ty.(types.TCon)
	line := int32(inst.tree.Line)
	s := derive.Shape{Ty: ty, At: diag.Span{Line: line, Col: 1, EndLine: line, EndCol: 2}}
	if ty.Sym == symbol.Tuple {
		s.Ctors = []derive.Ctor{{Args: ty.Args}}
		return s
	}
	info := tc.types[ty.Sym]
	if info == nil {
		return s
	}
	for _, c := range info.Ctors {
		args := make([]types.Type, len(c.Args))
		for i, arg := range c.Args {
			args[i] = types.Substitute(arg, info.Params, ty.Args)
		}
		s.Ctors = append(s.Ctors, derive.Ctor{Sym: c.sym, Args: args, Fields: c.Fields, Record: info.isRecord()})
	}
	return s
}

// makeImpl makes the method of a derived impl, and adds the impl to the module that it belongs
// to. Nothing that is in there already can need it, so it comes last.
func (f *finisher) makeImpl(inst *instance) {
	tc := f.tc
	method := inst.trait.Methods[0]
	// Evidence is known by types, and in memory these can be the same as others. But here it can
	// be for a function
	outer := f.found
	f.found, f.inDerived = map[evidenceKey]*core.ByImpl{}, true
	body := inst.how.Method(tc.shape(inst), tc.source.Prelude, func(trait *symbol.Symbol, ty types.Type) core.Evidence {
		return f.evidence(trait, ty, nil)
	})
	f.found, f.inDerived = outer, false
	tree := &core.Binding{Sym: method.sym, Body: body}
	tree.Scheme.Ty = types.Substitute(method.scheme.Ty, method.scheme.Params, []types.Type{inst.tree.Scheme.Ty})
	_, isFunction := body.(*core.Lambda)
	tree.PerUse = !isFunction
	inst.tree.Methods = []*core.Binding{tree}
	if home := tc.modules[inst.home]; home != nil {
		home.Steps = append(home.Steps, core.Step{Impl: inst.tree})
	} else { // it is this one, which is not complete
		tc.derivedHere = append(tc.derivedHere, inst)
	}
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// obstacle is something in the values of a type because of which that has no derived impl.
type obstacle struct {
	path   []string   // from the type to there: App, Config, onClick
	first  string     // the first part of a value that leads there, such as its field config
	is     bool       // this part is the obstacle itself, and does not only contain it
	what   types.TCon // a function or something of an external type
	lacks  *symbol.Symbol
	inside *symbol.Symbol // the type that contains it directly
}

// findObstacle finds the shortest way from a type with an impossible impl to an obstacle. Of
// several it takes the one that comes first in the declarations.
func (tc *checker) findObstacle(s *requirementSolver, inst *instance) obstacle {
	type place struct {
		inst  *instance
		path  []string
		first string
	}
	queue, seen := []place{{inst: inst}}, map[*instance]bool{inst: true}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, c := range tc.shape(at.inst).Ctors {
			for i, arg := range c.Args {
				label, name := partOf(c, i)
				next := place{path: append(slices.Clip(at.path), at.inst.target.String()), first: at.first}
				if next.first == "" {
					next.first = label
				}
				what, lacks, found := s.obstacleIn(at.inst.trait.Sym, arg, func(inst *instance) {
					if !seen[inst] {
						seen[inst] = true
						next.inst = inst
						queue = append(queue, next)
					}
				})
				if found {
					return obstacle{path: append(next.path, name), first: next.first, is: len(next.path) == 1 && core.Equal(arg, what),
						what: what, lacks: lacks, inside: at.inst.target.Type}
				}
			}
		}
	}
	return obstacle{}
}

// partOf says what an argument of a constructor is called in an error.
func partOf(c derive.Ctor, i int) (label, name string) {
	switch {
	case c.Record:
		return "its field " + c.Fields[i], c.Fields[i]
	case len(c.Args) == 1:
		return "the argument of its constructor " + c.Sym.Name, c.Sym.Name
	}
	return fmt.Sprintf("argument %d of its constructor %s", i+1, c.Sym.Name), c.Sym.Name
}

// obstacleIn finds something in a type that has no impl of a trait, also if it is only a type
// argument. If there is a derived impl that is impossible itself, it calls through for it
// instead.
func (s *requirementSolver) obstacleIn(trait *symbol.Symbol, ty types.Type, through func(*instance)) (types.TCon, *symbol.Symbol, bool) {
	con, ok := ty.(types.TCon)
	if !ok {
		return types.TCon{}, nil, false
	}
	inst := s.tc.instance(trait, con.Target())
	if inst == nil {
		if how := s.tc.derivation(trait); con.Sym == symbol.Fun && how != nil && how.SaysLittle {
			return types.TCon{}, nil, false
		}
		return con, trait, true
	}
	if s.impossible[inst] {
		through(inst)
		return types.TCon{}, nil, false
	}
	for i, arg := range con.Args {
		needs := s.needs[inst.argument(i)]
		for _, n := range inst.needs {
			if !inst.open() && n.argument == i {
				needs = append(slices.Clip(needs), n.trait)
			}
		}
		for _, n := range needs {
			if what, lacks, found := s.obstacleIn(n, arg, through); found {
				return what, lacks, true
			}
		}
	}
	return types.TCon{}, nil, false
}

// tooLateForImpl reports an impl of a derived trait that is not in the module of its type.
func (tc *checker) tooLateForImpl(how *derive.Trait, trait string, of types.TCon) error {
	ty, home := tc.print.Type(of), of.Sym.Module
	if home == nil {
		return errorAt(0, "%s already has an impl of %s, as all built-in types do, so there cannot be another one", ty, trait)
	}
	verb, advice := "show", ""
	if how.Verb != "shown" {
		verb = "compare"
	}
	if !home.Own {
		advice = fmt.Sprintf(". To %s it in another way, put it into a type of your own", verb)
	}
	return errorAt(0, "an impl of %s for %s can only be in %s, the module of the type. The derived impl could already be in use there, and a program must not %s a type in two ways%s",
		trait, ty, home, verb, advice)
}

// cannotDerive reports that something needs an impl that a type cannot have.
func (tc *checker) cannotDerive(s *requirementSolver, inst *instance, ty types.Type, line int) error {
	o := tc.findObstacle(s, inst)
	trait := tc.print.Symbols(inst.trait.Sym)[0]
	verb, way := "is", ""
	if !o.is {
		verb = "contains"
	}
	if len(o.path) > 2 {
		way = ": " + strings.Join(o.path, " -> ")
	}
	what := "a function"
	if o.what.Sym != symbol.Fun {
		what = fmt.Sprintf("a value of the external type %s", tc.print.Symbols(o.what.Sym)[0])
	}
	if o.lacks != inst.trait.Sym {
		what += ", which has no " + tc.print.Symbols(o.lacks)[0]
	}
	// Who can write an impl: the module of the type itself, or of the one with the obstacle
	advice := ""
	for _, t := range []*symbol.Symbol{o.inside, inst.target.Type} {
		if m := t.Module; m != nil && m.Own && advice == "" {
			advice = fmt.Sprintf("Write an impl of %s for %s", trait, tc.print.Symbols(t)[0])
			if m != tc.module.ID {
				advice += fmt.Sprintf(" in %s", m)
			}
			advice += ", or "
		}
	}
	return errorAt(line, "%s has no %s, because %s %s %s%s. %s", tc.print.Type(ty), trait, o.first, verb, what, way, upperFirst(advice+somethingElse(inst.how)))
}

// somethingElse says what to do without an impl.
func somethingElse(how *derive.Trait) string {
	if how.Verb == "shown" {
		return "show something else"
	}
	return "compare something else"
}

func upperFirst(s string) string { return strings.ToUpper(s[:1]) + s[1:] }
