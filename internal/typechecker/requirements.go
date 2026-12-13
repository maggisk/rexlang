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
// every constraint is known when it matters.

// errCheckAgain asks for that. Nobody sees it.
var errCheckAgain = errors.New("check the module again")

// requirement says that a type must have a trait. If from is set, it says that
// the type must have every trait that this variable turns out to need: ty is
// what the variable stands for at one use of a definition.
type requirement struct {
	trait *symbol.Symbol
	from  types.Type
	ty    types.Type
	line  int // what caused it
}

// requirementSolver holds the state of solveRequirements.
type requirementSolver struct {
	tc     *checker
	needs  map[types.Type][]*symbol.Symbol // traits by variable
	passes map[types.Type][]requirement
	passed map[[2]any]bool
	queue  []requirement
	lacks  []requirement // types that need a trait and have no impl of it
}

// solveRequirements works out what each variable needs, and the types that lack
// a trait.
func (tc *checker) solveRequirements() *requirementSolver {
	s := &requirementSolver{
		tc:     tc,
		needs:  map[types.Type][]*symbol.Symbol{},
		passes: map[types.Type][]requirement{},
		passed: map[[2]any]bool{},
	}
	for _, r := range tc.required {
		if r.from != nil {
			s.pass(r.from, r.ty, r.line)
		} else {
			s.queue = append(s.queue, r)
		}
		for len(s.queue) > 0 {
			next := s.queue[len(s.queue)-1]
			s.queue = s.queue[:len(s.queue)-1]
			s.follow(next)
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
			s.queue = append(s.queue, requirement{trait: r.trait, ty: p.ty, line: p.line})
		}
		return
	}
	inst := s.tc.instances[instanceKey{r.trait, con.Target()}]
	if inst == nil {
		s.lacks = append(s.lacks, r)
		return
	}
	for i, arg := range con.Args {
		if inst.open() {
			if i < len(inst.vars) {
				s.pass(inst.vars[i], arg, r.line)
			}
			continue
		}
		for _, n := range inst.needs {
			if n.argument == i {
				s.queue = append(s.queue, requirement{trait: n.trait, ty: arg, line: r.line})
			}
		}
	}
}

// pass notes that ty needs whatever a variable needs.
func (s *requirementSolver) pass(from, ty types.Type, line int) {
	from, ty = types.Prune(from), types.Prune(ty)
	key := [2]any{from, identity(ty)}
	if s.passed[key] {
		return
	}
	s.passed[key] = true
	p := requirement{from: from, ty: ty, line: line}
	s.passes[from] = append(s.passes[from], p)
	for _, trait := range s.needs[from] {
		s.queue = append(s.queue, requirement{trait: trait, ty: ty, line: line})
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

// ---------------------------------------------------------------------------
// Using the result
// ---------------------------------------------------------------------------

// finishRequirements completes the types of definitions and the needs of impls
// with the result, and compares it with what signatures and traits say.
func (tc *checker) finishRequirements() error {
	s := tc.solveRequirements()
	var problems []error
	for _, lack := range s.lacks {
		problems = append(problems, tc.lacksInstance(lack.trait, lack.ty, lack.line))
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
		return first(problems)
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
	open := slices.DeleteFunc(slices.Clone(tc.impls), func(inst *instance) bool { return !inst.open() })
	for _, inst := range open { // none if this is about the tests
		inst.needs = nil // from the first time, if the module is checked again
		for i, v := range inst.vars {
			for _, trait := range s.unmet(v, nil) {
				inst.needs = append(inst.needs, need{trait, i})
			}
		}
	}
	late := func(d inferredDefinition) bool { return d.def.hasOneType && len(d.binding.scheme.Constraints) > 0 }
	if !tc.needsKnown && slices.ContainsFunc(tc.inferred, late) {
		return errCheckAgain
	}
	for _, inst := range open {
		scheme := &inst.tree.Scheme
		for _, n := range inst.needs {
			scheme.Constraints = append(scheme.Constraints, types.Constraint{Trait: n.trait, Param: scheme.Params[n.argument]})
		}
	}
	tc.required, tc.inferred = nil, nil
	return tc.finishTrees(s)
}

// first returns the error that comes first in the source.
func first(problems []error) error {
	return slices.MinFunc(problems, func(a, b error) int { return diag.Of(a).Line - diag.Of(b).Line })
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
	signature, needs, nameless := suggestSignature(tc.print, d.sym.Name, d.sig.scheme, lacks)
	advice := "Change the signature to:" + signature
	if nameless != "" {
		advice = fmt.Sprintf("It cannot either, because there is no way to import %s here. Leave the signature out, or export what it needs", nameless)
	}
	return errorAt(d.sig.line, "the body of '%s' needs %s, but its signature does not say so. %s", d.sym.Name, needs, advice)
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
	return errorAt(line, "no %s instance for type %s", name, tc.print.Type(ty))
}
