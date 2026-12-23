package typechecker

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file works out which traits type variables need.
//
// The types of a program do not depend on that. To give show (Node l x r) a
// type, it is enough to know that there is an impl Show (Tree a), which the
// heads of the impls say. What that impl needs of a follows from the bodies of
// its methods. Those can use other impls and definitions, also in circles.
//
// So while types are inferred, the checker only writes down what is required.
// At the end of the module, when all types are known, solveRequirements follows
// the requirements until nothing is added: the least that every variable needs.
// The result does not depend on the order in which anything was checked.
//
// There is one exception. A constant that is worked out once has no constraints (see
// values.go), so its type is not general in a variable that needs a trait. If only an
// impl of the module shows that it does, it is too late for that. Then the module is
// checked once more, and what its impls need is known from the start, as it is for the
// impls of other modules. Definitions come after those that they use, so this time
// every constraint is known when it matters. The same goes for derived impls, also those of
// types of other modules that nothing needed yet. Should the second time show that yet
// another one matters, it starts again. A test needs none of that, see settle.

// errCheckAgain asks for that. Nobody sees it.
var errCheckAgain = errors.New("check the module again")

// requirement says that a type must have a trait. If from is set, it says that
// the type must have every trait that this variable turns out to need: ty is
// what the variable stands for at one use of a definition.
//
// If of is set, it is what this derived impl needs for something in a value (derive.go). If that is
// impossible, it is only an error if something uses the impl.
type requirement struct {
	trait *symbol.Symbol
	from  types.Type
	ty    types.Type
	line  int // what caused it
	at    diag.Span
	of    *instance
}

// requirementSolver holds the state of solveRequirements.
type requirementSolver struct {
	tc     *checker
	needs  map[types.Type][]*symbol.Symbol // traits by variable
	passes map[types.Type][]requirement
	passed map[[3]any]bool
	queue  []requirement
	lacks  []requirement // types that need a trait and have no impl of it

	// The derived impls that are needed, and what for. Then those of which a value contains
	// something that lacks the trait, directly or through others
	derived    []*instance
	uses       map[*instance][]requirement
	impossible map[*instance]bool
}

// solveRequirements works out what each variable needs, and the types that lack
// a trait.
func (tc *checker) solveRequirements(required []requirement) *requirementSolver {
	s := &requirementSolver{
		tc:         tc,
		needs:      map[types.Type][]*symbol.Symbol{},
		passes:     map[types.Type][]requirement{},
		passed:     map[[3]any]bool{},
		uses:       map[*instance][]requirement{},
		impossible: map[*instance]bool{},
	}
	for _, r := range required {
		if r.from != nil {
			s.pass(r.from, r)
		} else {
			s.queue = append(s.queue, r)
		}
		for len(s.queue) > 0 {
			next := s.queue[len(s.queue)-1]
			s.queue = s.queue[:len(s.queue)-1]
			s.follow(next)
		}
	}
	// An impl that needs an impossible one is impossible too
	var queue []*instance
	mark := func(inst *instance) {
		if inst != nil && !s.impossible[inst] {
			s.impossible[inst] = true
			queue = append(queue, inst)
		}
	}
	for _, r := range s.lacks {
		mark(r.of)
	}
	for len(queue) > 0 {
		inst := queue[0]
		queue = queue[1:]
		for _, r := range s.uses[inst] {
			mark(r.of)
		}
	}
	return s
}

// follow adds what one requirement leads to. The queue only ever gets parts of
// types that are in the program, so this ends.
func (s *requirementSolver) follow(r requirement) {
	ty := types.Prune(r.ty)
	con, ok := ty.(types.TCon)
	if !ok {
		if slices.Contains(s.needs[ty], r.trait) {
			return
		}
		s.needs[ty] = append(s.needs[ty], r.trait)
		for _, p := range s.passes[ty] {
			p.trait = r.trait
			s.queue = append(s.queue, p)
		}
		return
	}
	if con.Sym == symbol.Never && s.tc.noValueNeeds(r.trait) {
		return
	}
	inst := s.tc.instance(r.trait, con.Target())
	if inst == nil {
		if how := s.tc.derivation(r.trait); r.of == nil || con.Sym != symbol.Fun || how == nil || !how.SaysLittle {
			s.lacks = append(s.lacks, r)
		}
		return
	}
	if inst.pending {
		s.derive(inst, r)
	}
	for i, arg := range con.Args {
		r.ty = arg
		if inst.open() {
			s.pass(inst.argument(i), r)
			continue
		}
		for _, n := range inst.needs {
			if n.argument == i {
				r.trait = n.trait
				s.queue = append(s.queue, r)
			}
		}
	}
}

// derive notes a use of a derived impl. With the first one, it adds what the impl needs for what
// is in a value.
func (s *requirementSolver) derive(inst *instance, use requirement) {
	uses, known := s.uses[inst]
	s.uses[inst] = append(uses, use)
	if known {
		return
	}
	s.derived = append(s.derived, inst)
	s.queue = append(s.queue, s.tc.ofValues(inst, use.line)...)
}

// pass notes that the type of a requirement needs whatever a variable needs.
func (s *requirementSolver) pass(from types.Type, p requirement) {
	from, p.from, p.ty = types.Prune(from), nil, types.Prune(p.ty)
	key := [3]any{from, identity(p.ty), p.of}
	if s.passed[key] {
		return
	}
	s.passed[key] = true
	s.passes[from] = append(s.passes[from], p)
	for _, trait := range s.needs[from] {
		p.trait = trait
		s.queue = append(s.queue, p)
	}
}

// identity returns something to recognize a pruned type by.
func identity(ty types.Type) any {
	con, ok := ty.(types.TCon)
	switch {
	case !ok:
		return ty
	case len(con.Args) == 0:
		return con.Sym
	}
	return &con.Args[0]
}

// compareSymbols orders symbols by name.
func compareSymbols(a, b *symbol.Symbol) int {
	return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Qualified(), b.Qualified()))
}

// unmet returns what a variable needs beyond the given traits, sorted.
func (s *requirementSolver) unmet(v types.Type, given []*symbol.Symbol) []*symbol.Symbol {
	var out []*symbol.Symbol
	for _, trait := range s.needs[v] {
		if !slices.Contains(given, trait) {
			out = append(out, trait)
		}
	}
	slices.SortFunc(out, compareSymbols)
	return out
}

// lacking returns an error for each type in the program that lacks a trait.
func (s *requirementSolver) lacking() []error {
	var problems []error
	for _, lack := range s.lacks {
		if lack.of == nil {
			problems = append(problems, diag.At(s.tc.lacksInstance(lack.trait, lack.ty, lack.line), lack.line, lack.at))
		}
	}
	for _, inst := range s.derived {
		for _, use := range s.uses[inst] {
			if use.of == nil && s.impossible[inst] {
				problems = append(problems, diag.At(s.tc.cannotDerive(s, inst, use.ty, use.line), use.line, use.at))
			}
		}
	}
	return problems
}

// ---------------------------------------------------------------------------
// Using the result
// ---------------------------------------------------------------------------

// finishRequirements completes the types of definitions and the needs of impls
// with the result, and compares it with what signatures and traits say.
func (tc *checker) finishRequirements() error {
	s := tc.solveRequirements(tc.required)
	problems := s.lacking()
	for _, u := range tc.endless {
		problems = append(problems, tc.neverEnds(u))
	}
	for _, d := range tc.signed {
		var lacks []types.Constraint
		for i, p := range d.def.sig.scheme.Params {
			for _, trait := range s.unmet(d.vars[i], d.vars[i].Traits) {
				lacks = append(lacks, types.Constraint{Trait: trait, Param: p})
			}
		}
		if len(lacks) > 0 {
			problems = append(problems, tc.signatureLacks(d.def, lacks))
		}
	}
	for _, m := range tc.methods {
		for i, v := range m.vars {
			if lacks := s.unmet(v, v.Traits); len(lacks) > 0 {
				problems = append(problems, tc.methodLacks(m, m.params[i], lacks))
			}
		}
	}
	if len(problems) > 0 {
		return together(problems)
	}
	for _, d := range tc.inferred {
		b := d.binding
		b.scheme.Constraints = nil // some are known already, but now all are, in order
		for i, p := range b.scheme.Params {
			for _, trait := range s.unmet(b.inside[i], nil) {
				b.scheme.Constraints = append(b.scheme.Constraints, types.Constraint{Trait: trait, Param: p})
			}
		}
	}
	// Of those in the source there are none if this is about the tests
	solved := slices.DeleteFunc(slices.Concat(tc.impls, s.derived), func(inst *instance) bool { return !inst.open() })
	s.findNeeds(solved)
	late := func(d inferredDefinition) bool { return d.def.hasOneType && len(d.binding.scheme.Constraints) > 0 }
	if slices.ContainsFunc(tc.inferred, late) && tc.learnNeeds(solved) {
		return errCheckAgain
	}
	tc.complete(solved)
	tc.required, tc.inferred = nil, nil
	return tc.finishTrees(s)
}

// findNeeds works out what impls need, with what each of their type arguments needs.
func (s *requirementSolver) findNeeds(impls []*instance) {
	for _, inst := range impls {
		inst.needs = nil // from the first time, if the module is checked again
		for i := range inst.tree.Scheme.Params {
			for _, trait := range s.unmet(inst.argument(i), nil) {
				inst.needs = append(inst.needs, need{trait, i})
			}
		}
	}
}

// learnNeeds notes what impls need for the case that the module is checked again. It reports
// whether that was not known of one of them.
func (tc *checker) learnNeeds(impls []*instance) bool {
	found := false
	for _, inst := range impls {
		key := instanceKey{inst.trait.Sym, inst.target}
		if _, known := tc.needs[key]; !known {
			found = true
		}
		tc.needs[key] = inst.needs
	}
	return found
}

// complete makes the needs of impls part of them. From now on, derived ones are there for all modules.
func (tc *checker) complete(impls []*instance) {
	for _, inst := range impls {
		scheme := &inst.tree.Scheme
		for _, n := range inst.needs {
			scheme.Constraints = append(scheme.Constraints, types.Constraint{Trait: n.trait, Param: scheme.Params[n.argument]})
		}
		if inst.pending {
			inst.pending = false
			tc.program.derived[instanceKey{inst.trait.Sym, inst.target}] = inst
		}
	}
}

// settle works out at once what a derived impl needs. That is possible in a test, when all
// impls in the source are known. So a constant in a test that needs a trait because of it has one
// type, as it should, and it makes no difference whether something else used the impl before.
// If the type cannot have one, the end of the tests says so.
func (tc *checker) settle(inst *instance) {
	s := tc.solveRequirements([]requirement{{trait: inst.trait.Sym, ty: inst.tree.Scheme.Ty, line: tc.line, at: tc.place}})
	possible := slices.DeleteFunc(s.derived, func(inst *instance) bool { return s.impossible[inst] })
	s.findNeeds(possible)
	tc.complete(possible)
}

// together returns errors as one, in the order of the source.
func together(problems []error) error {
	errs := make([]*diag.Diagnostic, len(problems))
	for i, err := range problems {
		errs[i] = diag.Of(err)
	}
	return diag.Together(diag.InOrder(errs))
}

// inferredDefinition is a definition without a signature, at top level or local.
type inferredDefinition struct {
	def     *definition
	binding *binding
}

// signedDefinition is a definition with a signature, and the variables that
// stand for the parameters of the signature in its body.
type signedDefinition struct {
	def  *definition
	vars []*types.Var
}

// checkedMethod is a method of an impl, and the variables of its type that do
// not belong to the type the impl is for. params has what they are in the trait.
type checkedMethod struct {
	impl   string
	trait  *Trait
	method traitMethod
	line   int
	params []*types.Param
	vars   []*types.Var
	tree   *core.Binding
}

// signatureLacks reports what the body of a definition needs of the type
// variables in its signature, and shows the signature that says so.
func (tc *checker) signatureLacks(d *definition, lacks []types.Constraint) error {
	needs, what, advice := tc.addToSignature(d, lacks)
	return errorAt(d.sig.line, "the body of '%s' needs %s, but its %s does not say so. %s", d.sym.Name, needs, what, advice)
}

// addToSignature says how to add constraints to a signature. what is what to call it, and needs the constraints.
func (tc *checker) addToSignature(d *definition, lacks []types.Constraint) (needs, what, advice string) {
	signature, needs, nameless := suggestSignature(tc.print, d.writtenAs(), d.sig.scheme, lacks)
	what, advice = "signature", "Change the signature to:"+signature
	leave := "Leave the signature out, or export what it needs"
	if p := d.sig.platform; p != nil {
		where := tc.module.Source.LineFrom(d.sig.line, p.Line)
		if d.sig.onlyDeclared {
			what, advice = fmt.Sprintf("declaration (%s)", where), "Change the declaration to:"+signature
		} else {
			advice += fmt.Sprintf("\n\nChange the declaration in the same way (%s)", where)
		}
		leave = "Export what it needs"
	}
	if nameless != "" {
		advice = fmt.Sprintf("It cannot either, because there is no way to import %s here. %s", nameless, leave)
	}
	return needs, what, advice
}

// methodLacks does the same for a method of an impl, whose type is in the trait.
func (tc *checker) methodLacks(m checkedMethod, p *types.Param, traits []*symbol.Symbol) error {
	scheme := m.method.scheme
	// It goes without saying that a has an impl of the trait
	scheme.Constraints = scheme.Constraints[1:]
	lacks := make([]types.Constraint, len(traits))
	for i, t := range traits {
		lacks[i] = types.Constraint{Trait: t, Param: p}
	}
	print, where := tc.print, ""
	for _, other := range tc.source.Modules {
		if other.ID == m.trait.Sym.Module && other != tc.module {
			print, where = types.Printer{In: other.Names()}, " in "+other.ID.String()
		}
	}
	signature, needs, nameless := suggestSignature(print, m.method.sym.Name, scheme, lacks)
	advice := fmt.Sprintf("Change its type there%s to:%s", where, signature)
	if nameless != "" {
		advice = fmt.Sprintf("It cannot either, because there is no way to import %s there. The method has to work without that", nameless)
	}
	return errorAt(m.line, "in %s, method '%s' needs %s, but the trait %s does not promise that. %s",
		m.impl, m.method.sym.Name, needs, tc.print.Symbols(m.trait.Sym)[0], advice)
}

// suggestSignature returns a signature that also has the constraints in lacks, on
// lines of its own and with the imports that it needs, and the constraints alone.
// nameless lists what the module cannot import. If there is anything, the
// signature does not work.
func suggestSignature(print types.Printer, name string, scheme types.Scheme, lacks []types.Constraint) (signature, needs, nameless string) {
	scheme.Constraints = append(slices.Clone(scheme.Constraints), lacks...)
	code := print.Code()
	signature = fmt.Sprintf("\n\n    %s : %s", name, code.Scheme(scheme))
	words := make([]string, len(lacks))
	for i, c := range lacks {
		words[i] = code.Name(c.Trait) + " " + c.Param.Name
	}
	if symbols := code.Nameless(); len(symbols) > 0 {
		nameless = joinAnd(print.Symbols(symbols...))
	}
	return signature + code.Imports("and import what it needs"), joinAnd(words), nameless
}

func (tc *checker) lacksInstance(trait *symbol.Symbol, ty types.Type, line int) error {
	name := tc.print.Symbols(trait)[0]
	if trait == symbol.Num {
		s := tc.print.Types(ty, types.TInt, types.TFloat)
		return errorAt(line, "%s is not a number: %s stands for %s and %s", s[0], name, s[1], s[2])
	}
	why, how := "", tc.derivation(trait)
	con, _ := types.Prune(ty).(types.TCon) // it can be known only since a variable was worked out
	if info := tc.types[con.Sym]; how != nil && con.Sym == symbol.Fun {
		why = fmt.Sprintf(", because functions cannot be %s", how.Done)
	} else if how != nil && info != nil && info.Kind == externalType {
		why = fmt.Sprintf(", because its values come from the host language and cannot be %s", how.Done)
	} else if tc.ownEq(trait, con.Target()) {
		advice := tc.writeImpl(trait, con.Sym, tc.print.Symbols(con.Sym)[0], con.Sym.Module) + somethingElse(how)
		return errorAt(line, "%s has no %s, because it has an impl of Eq of its own, which a derived order could contradict. %s",
			tc.print.Type(ty), name, upperFirst(advice))
	}
	return errorAt(line, "no %s instance for type %s%s", name, tc.print.Type(ty), why)
}
