package typechecker

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// patternInside is pattern. Its errors can lack the place.
func (tc *checker) patternInside(pat ast.Pattern, ty types.Type) (core.Pattern, shape, error) {
	// fits compares with the type that the pattern is for
	fits := func(of types.Type) error {
		if c := tc.unify(ty, of); c != nil {
			return tc.explain(c, expected{ty, because{kind: becausePattern}}, of, nil)
		}
		return nil
	}
	literal := func(text string) shape { return shape{ctor: &Ctor{Name: text}} }
	switch p := pat.(type) {
	case ast.PWild:
		return &core.PWild{Node: node(ty, p.At)}, shape{}, nil
	case ast.PVar:
		if before, ok := tc.alternatives[p.Sym]; ok && tc.unify(before.ty, ty) != nil {
			s := tc.print.Types(before.ty, ty)
			return nil, shape{}, errorAt(0, "'%s' is %s in the alternative %s, but %s in this one. A variable has one type", p.Name, s[0], before.text, s[1])
		}
		tc.locals[p.Sym] = local{ty: ty}
		return &core.PVar{Node: node(ty, p.At), Sym: p.Sym}, shape{}, nil
	case ast.PUnit:
		return &core.PUnit{Node: node(ty, p.At)}, shape{ctor: unitCtor}, fits(types.TUnit)
	case ast.PBool:
		ctor := falseCtor
		if p.Value {
			ctor = trueCtor
		}
		return &core.PBool{Node: node(ty, p.At), Value: p.Value}, shape{ctor: ctor}, fits(types.TBool)
	case ast.PInt:
		return &core.PInt{Node: node(ty, p.At), Value: p.Value}, literal(fmt.Sprint(p.Value)), fits(types.TInt)
	case ast.PFloat:
		text := fmt.Sprint(p.Value + 0) // -0.0 matches the same values as 0.0
		if !strings.ContainsAny(text, ".e") {
			text += ".0"
		}
		return &core.PFloat{Node: node(ty, p.At), Value: p.Value}, literal(text), fits(types.TFloat)
	case ast.PString:
		return &core.PString{Node: node(ty, p.At), Value: p.Value}, literal(fmt.Sprintf("%q", p.Value)), fits(types.TString)
	case ast.PNil:
		return &core.PNil{Node: node(ty, p.At)}, shape{ctor: nilCtor}, fits(types.TList(tc.fresh()))

	case ast.PCons:
		elem := tc.fresh()
		if err := fits(types.TList(elem)); err != nil {
			return nil, shape{}, err
		}
		parts, s, err := tc.patterns(consCtor, []ast.Pattern{p.Head, p.Tail}, []types.Type{elem, ty})
		if err != nil {
			return nil, s, err
		}
		return &core.PCons{Node: node(ty, p.At), Head: parts[0], Tail: parts[1]}, s, nil

	case ast.PTuple:
		elems := make([]types.Type, len(p.Pats))
		for i := range elems {
			elems[i] = tc.fresh()
		}
		if err := fits(types.TTuple(elems)); err != nil {
			return nil, shape{}, err
		}
		items, s, err := tc.patterns(tupleCtor(len(elems)), p.Pats, elems)
		return &core.PTuple{Node: node(ty, p.At), Items: items}, s, err

	case ast.PCtor:
		ctor := tc.bindings[p.Sym].ctor
		if ctor.Type.isRecord() {
			return nil, shape{}, errorAt(0, "%s is a record, so match it with braces: %s", p.Name, recordPatternExample(p.Name, ctor))
		}
		if len(p.Args) != len(ctor.Args) {
			return nil, shape{}, errorAt(0, "the constructor %s has %s, but the pattern has %s", p.Name, plural(len(ctor.Args), "argument"), count(len(p.Args)))
		}
		args := make([]types.Type, len(ctor.Type.Params))
		for i := range args {
			args[i] = tc.fresh()
		}
		if err := fits(ctor.Type.applied(args)); err != nil {
			return nil, shape{}, err
		}
		tys := make([]types.Type, len(ctor.Args))
		for i, arg := range ctor.Args {
			tys[i] = types.Substitute(arg, ctor.Type.Params, args)
		}
		parts, s, err := tc.patterns(ctor, p.Args, tys)
		return &core.PCtor{Node: node(ty, p.At), Sym: p.Sym, Args: parts}, s, err

	case ast.PRecord:
		info, err := tc.namedRecord(p.TypeName, p.Sym)
		if err != nil {
			return nil, shape{}, err
		}
		args := make([]types.Type, len(info.Params))
		for i := range args {
			args[i] = tc.fresh()
		}
		if err := fits(info.applied(args)); err != nil {
			return nil, shape{}, err
		}
		ctor := info.Ctors[0]
		tree := &core.PRecord{Node: node(ty, p.At), Fields: make([]core.PField, len(p.Fields))}
		// Fields that the pattern leaves out can be anything
		s := shape{ctor: ctor, args: make([]shape, len(ctor.Fields))}
		for i, f := range p.Fields {
			index, ok := info.field(f.Name)
			if !ok {
				err := errorAt(0, "record '%s' has no field '%s'%s", p.TypeName, f.Name, diag.DidYouMean(f.Name, ctor.Fields))
				return nil, shape{}, diag.At(err, int(f.At.Line), f.At)
			}
			if slices.ContainsFunc(p.Fields[:i], func(other ast.PRecordField) bool { return other.Name == f.Name }) {
				return nil, shape{}, diag.At(errorAt(0, "the pattern has the field '%s' twice", f.Name), int(f.At.Line), f.At)
			}
			tc.noteField(f.At, info.applied(args), f.Name)
			tree.Fields[i].Name = f.Name
			if tree.Fields[i].Pat, s.args[index], err = tc.pattern(f.Pat, info.fieldType(index, args)); err != nil {
				return nil, shape{}, err
			}
		}
		return tree, s, nil

	case ast.POr:
		tree, s := &core.POr{Node: node(ty, p.At), Alts: make([]core.Pattern, len(p.Alts))}, shape{alts: make([]shape, len(p.Alts)), at: p.Alts}
		around := tc.alternatives
		defer func() { tc.alternatives = around }()
		for i, alt := range p.Alts {
			var err error
			if tree.Alts[i], s.alts[i], err = tc.pattern(alt, ty); err != nil {
				return nil, shape{}, err
			}
			if i == 0 {
				known := maps.Clone(around)
				ast.WalkVars(alt, func(v ast.PVar) {
					if known == nil {
						known = map[*symbol.Symbol]alternative{}
					}
					if _, ok := known[v.Sym]; !ok {
						known[v.Sym] = alternative{tc.locals[v.Sym].ty, ast.PatternText(alt)}
					}
				})
				tc.alternatives = known
			}
		}
		return tree, s, nil
	}
	return nil, shape{}, errorAt(0, "unknown pattern %T", pat)
}

// alternative says which type a variable has in one of several alternatives, and what that looks like.
type alternative struct {
	ty   types.Type
	text string
}

// pattern checks that a pattern fits values of a type, and gives its variables
// their types. It returns the pattern in the typed tree, and what it matches.
func (tc *checker) pattern(pat ast.Pattern, ty types.Type) (core.Pattern, shape, error) {
	tree, s, err := tc.patternInside(pat, ty)
	if err != nil {
		at := ast.PatternPlace(pat)
		return nil, shape{}, diag.At(err, int(at.Line), at)
	}
	return tree, s, nil
}

// patterns checks the patterns for the arguments of a constructor.
func (tc *checker) patterns(ctor *Ctor, pats []ast.Pattern, tys []types.Type) ([]core.Pattern, shape, error) {
	trees := make([]core.Pattern, len(pats))
	s := shape{ctor: ctor, args: make([]shape, len(pats))}
	for i, p := range pats {
		var err error
		if trees[i], s.args[i], err = tc.pattern(p, tys[i]); err != nil {
			return nil, shape{}, err
		}
	}
	return trees, s, nil
}

func recordPatternExample(name string, ctor *Ctor) string {
	s := name + " { "
	for i, f := range ctor.Fields {
		if i > 0 {
			s += ", "
		}
		s += f + " = " + f
	}
	return s + " }"
}
