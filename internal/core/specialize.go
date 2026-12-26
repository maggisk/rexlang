package core

import (
	"slices"

	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file makes local definitions as specific as their uses are.
//
// The checker gives a local function the most general type that it can have. In
//
//	total xs =
//	    let rec go acc rest =
//	        match rest
//	            when [] ->
//	                acc
//	            when [x|more] ->
//	                go (acc + x) more
//	    in go 0 xs
//
// go works for all kinds of numbers. But everything that mentions it wants one for Ints, and
// nobody else can mention it. So go can as well be a function for Ints only. The backends then know
// what acc is, and how to add to it, without a dictionary of Num.
//
// A type parameter goes away if all mentions of the definition say the same about it. What a
// mention says can itself be a type parameter of another local definition that goes away, and
// definitions that use each other pass on their own ones, so that takes a few rounds (see
// solve). A definition with mentions that differ stays as it is: nothing is copied.

// Specialize prepares the tree for the backends. It also takes the variables out of alternatives in patterns, see
// alternatives.go.
//
// It removes type parameters of local definitions that always stand for the same type. The
// constraints about them go away too: what had evidence from the mentions has that evidence itself. It
// changes the tree. The result makes as much sense as before (see Verify), and does the same.
//
// Nothing else that an expression can do with a value of any type is different once the type is known.
// Arithmetic is the same operation, == says what eq says, also for NaN, and "${x}" is show x, which
// changes nothing about a String. Only < and the like are not what compare says, see Binary.NaNLast.
func Specialize(p *Program) {
	for _, m := range p.Modules {
		for _, step := range m.Steps {
			if step.Group != nil {
				for _, b := range step.Group.Bindings {
					specialize(b.Body, b.Scheme.Params)
				}
				continue
			}
			for _, method := range step.Impl.Methods { // it can have type parameters of its own
				specialize(method.Body, slices.Concat(step.Impl.Scheme.Params, method.Scheme.Params))
			}
		}
		for _, t := range m.Tests {
			specialize(t.Body, nil)
		}
	}
}

// local is a local definition.
type local struct {
	binding  *Binding
	scheme   types.Scheme // before any change
	in       *local       // the innermost one whose body this is in, or nil
	mentions []*Var
}

type specializer struct {
	around []*types.Param // of what all of this is in. They mean something everywhere
	locals []*local
	of     map[*symbol.Symbol]*local
	owner  map[*types.Param]*local
	// Parameters that do not go away. At first these are the ones of what is worked out for each use,
	// because that could do something
	stays map[*types.Param]bool
	// What type parameters stand for that go away, and the evidence of the mention that said so
	// first. This only has types in which none of them is left
	types map[*types.Param]types.Type
	from  map[*types.Param][]Evidence
	// Evidence that was looked at. Written out, it could be enormous
	evidence map[*ByImpl]*ByImpl
}

// specialize does this in the body of a definition, of a method or of a test. around has the type
// parameters that there are in all of it.
func specialize(body Expr, around []*types.Param) {
	s := &specializer{
		around: around,
		of:     map[*symbol.Symbol]*local{}, owner: map[*types.Param]*local{}, stays: map[*types.Param]bool{},
		evidence: map[*ByImpl]*ByImpl{},
	}
	s.collect(body, nil)
	if len(s.locals) > 0 {
		s.solve()
	}
	if len(s.types) > 0 {
		s.change(body)
	}
	splitAlternatives(body)
}

// collect finds the local definitions and what mentions them.
func (s *specializer) collect(expr Expr, in *local) {
	Walk(expr, func(e Expr) bool {
		switch e := e.(type) {
		case *Var:
			if l := s.of[e.Sym]; l != nil {
				l.mentions = append(l.mentions, e)
			}
		case *Let:
			group := make([]*local, len(e.Group.Bindings))
			for i, b := range e.Group.Bindings { // all of them, because they can mention each other
				group[i] = &local{binding: b, scheme: b.Scheme, in: in}
				for _, p := range b.Scheme.Params {
					s.owner[p], s.stays[p] = group[i], b.PerUse
				}
				if len(b.Scheme.Params) > 0 && !b.PerUse {
					s.locals = append(s.locals, group[i])
					s.of[b.Sym] = group[i]
				}
			}
			for _, l := range group {
				s.collect(l.binding.Body, l)
			}
			s.collect(e.Body, in)
			return false
		}
		return true
	})
}

// solve finds out which type parameters go away. At first all of them do. If two mentions then say
// something different about one, or something that means nothing where the definition is, this one
// stays, and everything is worked out again: others can depend on it. So at the end all mentions agree.
func (s *specializer) solve() {
	for again := true; again; {
		again = false
		s.types, s.from = map[*types.Param]types.Type{}, map[*types.Param][]Evidence{}
		differs := map[*types.Param]bool{}
		for changed := true; changed; {
			changed = false
			// What comes later often decides, and what is inside of something else comes after that
			slices.Reverse(s.locals)
			for _, l := range s.locals {
				for i, p := range l.scheme.Params {
					for _, mention := range l.mentions {
						if s.stays[p] || differs[p] {
							break
						}
						ty, known := s.standsFor(mention.Types[i])
						switch {
						case !known: // that can also be the parameter itself
						case s.types[p] == nil && !s.means(ty, l):
							s.stays[p], changed = true, true // nothing can depend on it yet
						case s.types[p] == nil:
							s.types[p], s.from[p] = ty, mention.Evidence
							changed = true
						case !Equal(s.types[p], ty):
							differs[p] = true
						}
					}
				}
			}
		}
		// No mention says what one without a type is: what depends on one that differs has got a type from it
		for _, l := range s.locals {
			for _, p := range l.scheme.Params {
				if !s.stays[p] && (differs[p] || s.types[p] == nil) {
					s.stays[p], again = true, true
				}
			}
		}
	}
}

// standsFor returns a type without the parameters that go away. If it is not known what one of them
// stands for, the result is false.
func (s *specializer) standsFor(ty types.Type) (types.Type, bool) {
	known := true
	ty = types.Map(ty, func(leaf types.Type) types.Type {
		if p, ok := leaf.(*types.Param); ok && s.owner[p] != nil && !s.stays[p] {
			if is := s.types[p]; is != nil {
				return is
			}
			known = false
		}
		return leaf
	})
	return ty, known
}

// means reports whether a type means something where a local definition is: whether it has only type
// parameters of what is around that.
func (s *specializer) means(ty types.Type, at *local) bool {
	if p, ok := ty.(*types.Param); ok {
		for l := at.in; l != nil; l = l.in {
			if l == s.owner[p] {
				return true
			}
		}
		return slices.Contains(s.around, p)
	}
	con, _ := ty.(types.TCon)
	return !slices.ContainsFunc(con.Args, func(arg types.Type) bool { return !s.means(arg, at) })
}

// change rewrites an expression and everything in it.
func (s *specializer) change(expr Expr) {
	Walk(expr, func(e Expr) bool {
		switch e := e.(type) {
		case *Var:
			e.Ty = s.typ(e.Ty)
			if l := s.of[e.Sym]; l != nil {
				e.Types, e.Evidence = s.left(l.scheme, e.Types, e.Evidence)
			}
			e.Types = s.each(e.Types)
			e.Evidence = s.proofs(e.Evidence)
		case *Lambda:
			e.Ty = s.typ(e.Ty)
		case *App:
			e.Ty = s.typ(e.Ty)
		case *Let:
			e.Ty = s.typ(e.Ty)
			for _, b := range e.Group.Bindings {
				b.Scheme.Params = slices.DeleteFunc(slices.Clone(b.Scheme.Params), s.goes)
				b.Scheme.Constraints = slices.DeleteFunc(slices.Clone(b.Scheme.Constraints), func(c types.Constraint) bool { return s.goes(c.Param) })
				b.Scheme.Ty = s.typ(b.Scheme.Ty)
			}
		case *If:
			e.Ty = s.typ(e.Ty)
		case *Match:
			e.Ty = s.typ(e.Ty)
			for _, arm := range e.Arms {
				s.pattern(arm.Pat)
			}
		case *Binary:
			// The operands are changed after this
			if _, ok := e.Left.Type().(*types.Param); ok && Orders(e.Op) && Equal(s.typ(e.Left.Type()), types.TFloat) {
				e.NaNLast = true
			}
			e.Ty, e.Evidence = s.typ(e.Ty), s.proof(e.Evidence)
		case *Negate:
			e.Ty, e.Evidence = s.typ(e.Ty), s.proof(e.Evidence)
		case *List:
			e.Ty = s.typ(e.Ty)
		case *Tuple:
			e.Ty = s.typ(e.Ty)
		case *Record:
			e.Ty = s.typ(e.Ty)
		case *Access:
			e.Ty = s.typ(e.Ty)
		case *Update:
			e.Ty = s.typ(e.Ty)
			for _, c := range e.Changes {
				for i, part := range c.Path {
					c.Path[i].Record = s.typ(part.Record)
				}
			}
		case *Interp:
			for i, part := range e.Parts {
				// The parts are changed after this
				if e.Shows[i] = s.proof(e.Shows[i]); Equal(s.typ(part.Type()), types.TString) {
					e.Shows[i] = nil // a text stands there as it is
				}
			}
		case *Assert:
			e.Show = s.proof(e.Show)
		}
		return true
	})
}

// goes reports whether a type parameter goes away.
func (s *specializer) goes(p *types.Param) bool { return s.types[p] != nil }

// left returns the types and the evidence of a mention without those for what goes away.
func (s *specializer) left(of types.Scheme, args []types.Type, evidence []Evidence) ([]types.Type, []Evidence) {
	var leftArgs []types.Type
	var leftEvidence []Evidence
	for i, p := range of.Params {
		if !s.goes(p) {
			leftArgs = append(leftArgs, args[i])
		}
	}
	for i, c := range of.Constraints {
		if !s.goes(c.Param) {
			leftEvidence = append(leftEvidence, evidence[i])
		}
	}
	return leftArgs, leftEvidence
}

func (s *specializer) typ(ty types.Type) types.Type {
	return types.Map(ty, func(leaf types.Type) types.Type {
		if p, ok := leaf.(*types.Param); ok && s.goes(p) {
			return s.types[p]
		}
		return leaf
	})
}

func (s *specializer) each(tys []types.Type) []types.Type {
	var out []types.Type
	for _, ty := range tys {
		out = append(out, s.typ(ty))
	}
	return out
}

func (s *specializer) proofs(evidence []Evidence) []Evidence {
	var out []Evidence
	for _, e := range evidence {
		out = append(out, s.proof(e))
	}
	return out
}

// proof returns evidence for the type that there is now.
func (s *specializer) proof(evidence Evidence) Evidence {
	switch e := evidence.(type) {
	case Given:
		if !s.goes(e.Param) {
			return e
		}
		return s.proof(s.from[e.Param][slices.Index(s.owner[e.Param].scheme.Constraints, e.Constraint)])
	case *ByImpl:
		if s.evidence[e] == nil {
			s.evidence[e] = &ByImpl{Impl: e.Impl, Types: s.each(e.Types), Needs: s.proofs(e.Needs)}
		}
		return s.evidence[e]
	}
	return evidence
}

func (s *specializer) pattern(pat Pattern) {
	switch p := pat.(type) {
	case *PWild:
		p.Ty = s.typ(p.Ty)
	case *PVar:
		p.Ty = s.typ(p.Ty)
	case *PNil:
		p.Ty = s.typ(p.Ty)
	case *PCons:
		p.Ty = s.typ(p.Ty)
		s.pattern(p.Head)
		s.pattern(p.Tail)
	case *PTuple:
		p.Ty = s.typ(p.Ty)
		for _, item := range p.Items {
			s.pattern(item)
		}
	case *PCtor:
		p.Ty = s.typ(p.Ty)
		for _, arg := range p.Args {
			s.pattern(arg)
		}
	case *PRecord:
		p.Ty = s.typ(p.Ty)
		for _, f := range p.Fields {
			s.pattern(f.Pat)
		}
	case *POr:
		p.Ty = s.typ(p.Ty)
		for _, alt := range p.Alts {
			s.pattern(alt)
		}
	}
}
