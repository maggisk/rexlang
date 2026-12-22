package typechecker

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/derive"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file gives every type impls of Show, Eq, Ord, Encode and Decode that nobody wrote. docs/derive-spec.md
// says which types have which, and what they do.
//
// The rest of the checker treats them like those in the source. They are found by instance, and
// come into being in three steps, each only if something needs it:
//
//  1. Types depend on the heads of impls alone. So the first time that something asks for an impl
//     of a type that has none, instance makes a head for it.
//  2. What an impl needs of the type arguments follows from what is in a value: showing a
//     Box a shows an a. That is one requirement for each argument of each constructor, and
//     requirements.go finds out what they lead to, together with the bodies of those impls that
//     are in the source. It also finds the types that cannot have an impl, because there is none for
//     something that they contain. Whether there is can depend on such a body, or on
//     another derived impl. So it is only known at the end of the module, and has nothing to do
//     with the order of anything.
//  3. If evidence refers to the impl, makeImpl makes its method, and adds it to the module that it
//     belongs to. Evidence for what is in a value can refer to others, for which the same is done.
//
// The impl belongs to the module of the type or to that of the trait, whichever is checked later
// (homeOf). For Show, Eq and Ord that is always the one of the type. Encode is in Std:Json, and
// Std:Maybe comes before that, so Encode of a Maybe belongs to Std:Json. Everything
// that an impl refers to is in one of the modules up to there: the types in its values are declared
// before the type itself, and the impls for them stand with their type or with the trait.
//
// A type of another module can get its impl here too, if that module had no use for it. From
// then on, the modules that are checked later use that one (program.derived).
//
// A derived Decode makes values without asking the module of the type, so for an opaque type only
// that module can use it. See closed.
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
	how := tc.derivable(key)
	if how == nil {
		return nil
	}
	inst := tc.head(key, how)
	tc.heads[key] = inst
	return inst
}

// derivable returns how to derive an impl, or nil if the kind of type has none, whatever is in its
// values.
func (tc *checker) derivable(key instanceKey) *derive.Trait {
	how, info := tc.derivation(key.trait), tc.types[key.target.Type]
	switch {
	case how == nil || key.target.Type == symbol.Tuple:
		return how
	case info == nil || key.target.Type.Module == nil || info.Kind == aliasType: // those that are built in have their impls in the Prelude
		return nil
	case info.Kind == externalType && !how.SaysLittle:
		return nil
	case tc.ownEq(key.trait, key.target):
		return nil
	}
	return how
}

// ownEq reports that a trait is Ord and somebody wrote the impl of Eq for a type. Such a type has no derived
// impl of Ord, which could put one of two values before the other that are equal.
func (tc *checker) ownEq(trait *symbol.Symbol, target types.Target) bool {
	prelude := tc.source.Prelude
	return trait == prelude.Ord && tc.instances[instanceKey{prelude.Eq, target}] != nil
}

// head makes the head of a derived impl.
func (tc *checker) head(key instanceKey, how *derive.Trait) *instance {
	inst := &instance{trait: tc.traits[key.trait], target: key.target, how: how, pending: true, needs: tc.needs[key]}
	line, names := key.trait.Line, make([]string, key.target.Size)
	for i := range names {
		names[i] = types.Letters(i)
	}
	inst.home = tc.homeOf(key)
	if info := tc.types[key.target.Type]; info != nil {
		line, names = info.line, paramNames(info.Params)
	} else if key.target.Type == symbol.Fun {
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
	return inst
}

// homeOf returns the module that a derived impl belongs to.
func (p *program) homeOf(key instanceKey) *symbol.Module {
	ofType, ofTrait := key.target.Type.Module, key.trait.Module
	if ofType == nil { // a tuple or a function
		return ofTrait
	}
	for _, m := range p.source.Modules {
		switch m.ID {
		case ofType:
			return ofTrait // which is a later one, or the same
		case ofTrait:
			return ofType
		}
	}
	return ofType
}

// shownFunction returns the impl that shows a function in a value as <function>. It is not among
// the others, so that instance does not find it, whatever was derived before.
func (tc *checker) shownFunction() *instance {
	if tc.program.forFunctions == nil {
		trait := tc.source.Prelude.Show
		inst := tc.head(instanceKey{trait, types.Target{Type: symbol.Fun}}, tc.derivation(trait))
		inst.pending = false // it needs nothing
		tc.program.forFunctions = inst
	}
	return tc.program.forFunctions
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

// ofValues returns what a derived impl needs for what is in a value. line is where it is used.
func (tc *checker) ofValues(inst *instance, line int) []requirement {
	var needs []requirement
	for _, c := range tc.shape(inst).Ctors {
		for i := range c.Args {
			needs = append(needs, requirement{trait: inst.trait.Sym, ty: inst.how.Needs(c, i), line: line, of: inst})
		}
	}
	return needs
}

// makeImpl makes the method of a derived impl, and adds the impl to the module that it belongs
// to. Nothing that is in there already can need it, so it comes last.
func (f *finisher) makeImpl(inst *instance) {
	tc := f.tc
	method := inst.trait.Methods[0]
	f.inDerived = true
	body := inst.how.Method(tc.shape(inst), func(trait *symbol.Symbol, ty types.Type) core.Evidence {
		return f.evidence(trait, ty, asker{}) // of a type without anything undecided
	})
	f.inDerived = false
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

// canDerive reports whether a type could have a derived impl, also if it has one in the source. required
// is what the module needs otherwise, as long as that is not worked out.
func (tc *checker) canDerive(key instanceKey, required []requirement) bool {
	how := tc.derivable(key)
	if how == nil {
		return false
	}
	inst := tc.head(key, how)
	s := tc.solveRequirements(append(slices.Clip(required), tc.ofValues(inst, 0)...))
	return !s.impossible[inst]
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// obstacle is something in the values of a type because of which that has no derived impl.
type obstacle struct {
	// way has the types from the one without an impl to the one that contains the obstacle, and
	// last what the part with the obstacle is called there: App, Config and onClick. It ends at an
	// opaque type of another module, because what is in there is not for others to see. Then last is "".
	way  []*symbol.Symbol
	last string
	// first is the part of a value that leads there, such as its field config. It is "" if the type
	// is such an opaque one itself. is says that this part is the obstacle and does not only contain it
	first string
	is    bool
	what  types.TCon     // a function, a value of an external type, or something without an impl of another trait
	lacks *symbol.Symbol // the trait
}

// findObstacle finds the shortest way from a type with an impossible impl to an obstacle. Of
// several it takes the one that comes first in the declarations.
func (tc *checker) findObstacle(s *requirementSolver, inst *instance) obstacle {
	type place struct {
		obstacle // as far as it is known here
		inst     *instance
		hidden   bool // in an opaque type
	}
	queue, seen := []place{{inst: inst}}, map[*instance]bool{inst: true}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if !at.hidden {
			at.way = append(slices.Clip(at.way), at.inst.target.Type)
			info := tc.types[at.inst.target.Type]
			at.hidden = info != nil && info.Opaque && info.Sym.Module != tc.module.ID
		}
		for _, c := range tc.shape(at.inst).Ctors {
			for i, arg := range c.Args {
				next := at
				if label, name := partOf(c, i); !at.hidden {
					if next.last = name; len(at.way) == 1 {
						next.first = label
					}
				}
				what, lacks, found := s.obstacleIn(at.inst.trait.Sym, at.inst.how.Needs(c, i), func(inst *instance) {
					if !seen[inst] {
						seen[inst] = true
						next.inst = inst
						queue = append(queue, next)
					}
				})
				if found {
					if at.hidden {
						next.last = ""
					}
					next.is = !at.hidden && len(at.way) == 1 && core.Equal(arg, what)
					next.what, next.lacks = what, lacks
					return next.obstacle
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
// argument. If not, it calls through for the derived impls that are impossible themselves.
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
	if s.impossible[inst] {
		through(inst)
	}
	return types.TCon{}, nil, false
}

// cannotDerive reports that something needs an impl that a type cannot have.
func (tc *checker) cannotDerive(s *requirementSolver, inst *instance, ty types.Type, line int) error {
	o := tc.findObstacle(s, inst)
	if len(o.way) == 0 { // there always is one, but an error without the reason would do too
		return tc.lacksInstance(inst.trait.Sym, ty, line)
	}
	trait := tc.print.Symbols(inst.trait.Sym)[0]
	// All types together, so that no two of them look the same
	mentioned := []types.Type{ty, o.what, generalized(o.what)}
	for _, t := range o.way {
		mentioned = append(mentioned, types.TCon{Sym: t})
	}
	names := tc.print.Types(mentioned...)
	whole, obstacle, obstacleInGeneral, way := names[0], names[1], names[2], names[3:]

	what := "a value of type " + obstacle
	if info := tc.types[o.what.Sym]; o.what.Sym == symbol.Fun {
		what = "a function"
	} else if info != nil && info.Kind == externalType {
		what = "a value of the external type " + tc.print.Symbols(o.what.Sym)[0]
	}
	ownEq := tc.ownEq(o.lacks, o.what.Target())
	if ownEq {
		what += ", which has an impl of Eq of its own"
	} else if o.lacks != inst.trait.Sym {
		what += ", which has no " + tc.print.Symbols(o.lacks)[0]
	}
	because := strings.TrimSpace(o.first + " contains " + what)
	if o.is {
		because = o.first + " is " + what
	} else if o.first == "" {
		because = "it " + because
	}
	if elements := append(slices.Clip(way), o.last); o.last != "" && len(elements) > 2 {
		because += ": " + strings.Join(elements, " -> ")
	} else if len(way) > 2 {
		because += ": " + strings.Join(way, " -> ")
	}

	advice := ""
	if (tc.derivation(o.lacks) == nil || ownEq) && o.lacks != symbol.Num && o.what.Sym != symbol.Fun {
		// Somebody has to write the impl that is missing. Num has none
		advice = tc.writeImpl(o.lacks, o.what.Sym, obstacleInGeneral, o.what.Sym.Module, o.lacks.Module)
	}
	// Otherwise whoever can write an impl for the type with the obstacle, or the one that is used
	for _, i := range []int{len(way) - 1, 0} {
		if advice == "" {
			advice = tc.writeImpl(inst.trait.Sym, o.way[i], way[i], o.way[i].Module)
		}
	}
	return errorAt(line, "%s has no %s, because %s. %s", whole, trait, because, upperFirst(advice+somethingElse(inst.how)))
}

// closed reports that a use of a derived impl goes through that of Decode for an opaque type of
// another module. That would make values without the functions of the module, which can check something
// first. The answer depends on who asks, so it has nothing to do with whether there is an impl.
//
// This follows derived impls to those that they need, of any trait: an impl of Show that somebody wrote
// can need Decode of its type argument, and then showing a type that contains it needs that too. What a written impl
// uses in its methods is fine: that was looked at in the module that it is in. ty is only for the error, and
// what an impl needs of the type arguments at a use is evidence of its own.
func (tc *checker) closed(inst *instance, ty types.Type, line int) error {
	decode := tc.source.Json.Decode
	if decode == nil || inst.how == nil || tc.notClosed[inst] {
		return nil
	}
	isClosed := func(inst *instance) bool {
		if inst.how == nil || inst.trait.Sym != decode {
			return false
		}
		info := tc.types[inst.target.Type]
		return info != nil && info.Opaque && info.Sym.Module != tc.module.ID
	}
	type place struct {
		inst *instance
		way  []string // to it, with the names of types and fields
	}
	queue, seen := []place{{inst, []string{tc.print.Symbols(inst.target.Type)[0]}}}, map[*instance]bool{inst: true}
	// Several impls can need the same of a type argument, and each of those too, so this would double with
	// each level of a type
	followed := map[evidenceKey]bool{}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if isClosed(at.inst) {
			of := at.inst.target.Type
			name := tc.print.Symbols(of)[0]
			advice := fmt.Sprintf("%s is opaque — its derived decoder would bypass the module's smart constructors. ", name)
			if of.Module.Own {
				advice += fmt.Sprintf("Define `impl Decode %s` in module %s to allow decoding.", of.Name, of.Module)
			} else {
				advice += fmt.Sprintf("%s has no impl of Decode for it, so decode something else", of.Module)
			}
			if len(at.way) > 1 {
				why := "it contains " + name
				if inst.trait.Sym != decode {
					why = "that takes the decoder of " + name
				}
				advice = fmt.Sprintf("%s cannot be %s here, because %s: %s. %s", tc.print.Type(ty), inst.how.Done, why, strings.Join(at.way, " -> "), advice)
			}
			return errorAt(line, "%s", advice)
		}
		for _, c := range tc.shape(at.inst).Ctors {
			for i := range c.Args {
				var follow func(trait *symbol.Symbol, ty types.Type)
				follow = func(trait *symbol.Symbol, ty types.Type) {
					con, ok := ty.(types.TCon)
					if !ok || con.Sym == symbol.Never {
						return
					}
					inner := tc.instance(trait, con.Target())
					if inner == nil {
						return
					}
					if inner.how != nil && !seen[inner] && !tc.notClosed[inner] {
						seen[inner] = true
						_, name := partOf(c, i) // not of a tuple, whose impl only has type parameters there
						way := append(slices.Clip(at.way), name)
						if isClosed(inner) {
							way = append(way, tc.print.Symbols(con.Sym)[0])
						}
						queue = append(queue, place{inner, way})
					}
					if len(con.Args) == 0 {
						return
					}
					key := evidenceKey{trait, con.Sym, &con.Args[0]}
					if followed[key] {
						return
					}
					followed[key] = true
					for _, n := range inner.needs {
						follow(n.trait, con.Args[n.argument])
					}
				}
				follow(at.inst.trait.Sym, at.inst.how.Needs(c, i))
			}
		}
	}
	maps.Copy(tc.notClosed, seen)
	return nil
}

// writeImpl returns advice to write an impl in one of some modules, or "" if none of them belongs to
// the project.
func (tc *checker) writeImpl(trait, of *symbol.Symbol, name string, homes ...*symbol.Module) string {
	in := ""
	for _, m := range slices.Backward(homes) {
		if m == tc.module.ID {
			in = "here"
		} else if m != nil && m.Own && in != "here" {
			in = " in " + m.String()
		}
	}
	if in == "" {
		return ""
	}
	return fmt.Sprintf("write an impl of %s for %s%s, or ", tc.print.Symbols(trait)[0], name, strings.TrimPrefix(in, "here"))
}

// generalized returns a type with any arguments, as an impl is for.
func generalized(con types.TCon) types.TCon {
	general := types.TCon{Sym: con.Sym}
	for range con.Args {
		general.Args = append(general.Args, &types.Param{})
	}
	return general
}

// misplaced reports an impl that is neither in the module of its trait nor in that of its type.
func (tc *checker) misplaced(d ast.ImplDecl, of types.TCon) error {
	how := tc.derivation(d.Trait)
	if how == nil {
		return errorAt(0, "orphan impl: 'impl %s %s' is not allowed here — the impl must be in the same module that defines either the trait or the type", d.TraitName, of.Target())
	}
	ty, home := tc.print.Type(generalized(of)), of.Sym.Module
	if home == nil {
		return errorAt(0, "%s already has an impl of %s, as all built-in types do, so there cannot be another one", ty, d.TraitName)
	}
	verb, why, advice := how.Does, ":", ""
	if tc.canDerive(instanceKey{d.Trait, of.Target()}, nil) {
		why = ". The derived impl could already be in use there, and"
	}
	if !home.Own {
		advice = fmt.Sprintf(". To %s it in another way, put it into a type of your own", verb)
	}
	return errorAt(0, "an impl of %s for %s can only be in %s, the module of the type%s a program must not %s a type in two ways%s",
		d.TraitName, ty, home, why, verb, advice)
}

// somethingElse says what to do without an impl.
func somethingElse(how *derive.Trait) string { return how.Does + " something else" }

func upperFirst(s string) string { return strings.ToUpper(s[:1]) + s[1:] }
