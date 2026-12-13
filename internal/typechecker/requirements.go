package typechecker

import (
	"cmp"
	"fmt"
	"slices"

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
		for _, name := range d.def.sig.scheme.Vars {
			for _, trait := range s.unmet(d.vars[name], d.vars[name].(*types.Var).Traits) {
				lacks = append(lacks, types.Constraint{Trait: trait, Var: name})
			}
		}
		if len(lacks) > 0 {
			problems = append(problems, tc.signatureLacks(d.def, lacks))
		}
	}
	for _, m := range tc.methods {
		for _, v := range m.vars {
			if lacks := s.unmet(v, v.Traits); len(lacks) > 0 {
				problems = append(problems, tc.methodLacks(m, v, lacks))
			}
		}
	}
	if len(problems) > 0 {
		return slices.MinFunc(problems, func(a, b error) int {
			return diag.Of(a).Line - diag.Of(b).Line
		})
	}
	for _, b := range tc.inferred {
		for _, name := range b.scheme.Vars {
			for _, trait := range s.unmet(types.TVar{Name: name}, nil) {
				c := types.Constraint{Trait: trait, Var: name}
				if !slices.Contains(b.scheme.Constraints, c) {
					b.scheme.Constraints = append(b.scheme.Constraints, c)
				}
			}
		}
		b.open = false
	}
	for _, inst := range tc.impls {
		for i, v := range inst.vars {
			for _, trait := range s.unmet(v, nil) {
				inst.needs = append(inst.needs, need{trait, i})
			}
		}
		inst.vars = nil
	}
	// A type that only the tests will decide has to satisfy what was found here
	for _, u := range tc.unfinished {
		for _, v := range unknowns(u.binding.scheme.Ty) {
			v.Traits = append(slices.Clone(v.Traits), s.unmet(v, v.Traits)...)
		}
	}
	// That settles the module. What comes now is only about its tests
	tc.required, tc.signed, tc.methods, tc.inferred = nil, nil, nil, nil
	return nil
}

// signedDefinition is a definition with a signature, and the variables that
// stood for those of the signature in its body.
type signedDefinition struct {
	def  *definition
	vars map[string]types.Type
}

// checkedMethod is a method of an impl, and the variables of its type that do
// not belong to the type the impl is for.
type checkedMethod struct {
	impl   string
	trait  *Trait
	method traitMethod
	line   int
	names  []string // of the variables in the trait
	vars   []*types.Var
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
func (tc *checker) methodLacks(m checkedMethod, v *types.Var, traits []*symbol.Symbol) error {
	scheme := m.method.scheme
	// It goes without saying that a has an impl of the trait
	own := types.Constraint{Trait: m.trait.Sym, Var: m.trait.Param}
	scheme.Constraints = slices.DeleteFunc(slices.Clone(scheme.Constraints), func(c types.Constraint) bool { return c == own })
	variable := m.names[slices.Index(m.vars, v)]
	lacks := make([]types.Constraint, len(traits))
	for i, t := range traits {
		lacks[i] = types.Constraint{Trait: t, Var: variable}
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
		words[i] = code.Name(c.Trait) + " " + c.Var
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
