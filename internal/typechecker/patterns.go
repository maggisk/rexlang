package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/types"
)

// patternVariable is a name that a pattern gives to a part of a value.
type patternVariable struct {
	name string
	ty   types.Type
}

// pattern checks that a pattern fits values of a type. It returns what the
// pattern matches and adds its variables to vars.
func (tc *checker) pattern(pat ast.Pattern, ty types.Type, vars *[]patternVariable) (shape, error) {
	// fits compares with the type that the pattern is for
	fits := func(of types.Type) error {
		if c := tc.unify(ty, of); c != nil {
			return tc.explain(c, expected{ty, because{kind: becausePattern}}, of, nil)
		}
		return nil
	}
	literal := func(of types.Type, text string) (shape, error) {
		return shape{ctor: &Ctor{Name: text}}, fits(of)
	}
	switch p := pat.(type) {
	case ast.PWild:
		return shape{}, nil
	case ast.PVar:
		if slices.ContainsFunc(*vars, func(v patternVariable) bool { return v.name == p.Name }) {
			return shape{}, errorAt(0, "the pattern uses the name '%s' twice. Give the parts different names and compare them afterwards", p.Name)
		}
		*vars = append(*vars, patternVariable{p.Name, ty})
		return shape{}, nil
	case ast.PUnit:
		return shape{ctor: unitCtor}, fits(types.TUnit)
	case ast.PBool:
		if p.Value {
			return shape{ctor: trueCtor}, fits(types.TBool)
		}
		return shape{ctor: falseCtor}, fits(types.TBool)
	case ast.PInt:
		return literal(types.TInt, fmt.Sprint(p.Value))
	case ast.PFloat:
		text := fmt.Sprint(p.Value)
		if !strings.ContainsAny(text, ".e") {
			text += ".0"
		}
		return literal(types.TFloat, text)
	case ast.PString:
		return literal(types.TString, fmt.Sprintf("%q", p.Value))
	case ast.PNil:
		return shape{ctor: nilCtor}, fits(types.TList(tc.fresh()))

	case ast.PCons:
		elem := tc.fresh()
		if err := fits(types.TList(elem)); err != nil {
			return shape{}, err
		}
		return tc.patterns(consCtor, []ast.Pattern{p.Head, p.Tail}, []types.Type{elem, ty}, vars)

	case ast.PTuple:
		elems := make([]types.Type, len(p.Pats))
		for i := range elems {
			elems[i] = tc.fresh()
		}
		if err := fits(types.TTuple(elems)); err != nil {
			return shape{}, err
		}
		return tc.patterns(tupleCtor(len(elems)), p.Pats, elems, vars)

	case ast.PCtor:
		b := tc.lookup(p.Name)
		if alias, name, ok := strings.Cut(p.Name, "."); ok && tc.modules[alias] != nil {
			b = tc.modules[alias].exports[name]
		}
		if b == nil || b.ctor == nil {
			return shape{}, errorAt(0, "unknown constructor: %s", p.Name)
		}
		ctor := b.ctor
		if ctor.Type.isRecord() {
			return shape{}, errorAt(0, "%s is a record, so match it with braces: %s", p.Name, recordPatternExample(ctor))
		}
		if len(p.Args) != len(ctor.Args) {
			return shape{}, errorAt(0, "the constructor %s has %s, but the pattern has %s", p.Name, plural(len(ctor.Args), "argument"), count(len(p.Args)))
		}
		args := make([]types.Type, len(ctor.Type.Params))
		for i := range args {
			args[i] = tc.fresh()
		}
		if err := fits(ctor.Type.applied(args)); err != nil {
			return shape{}, err
		}
		values := ctor.Type.substitution(args)
		tys := make([]types.Type, len(ctor.Args))
		for i, arg := range ctor.Args {
			tys[i] = substituteNames(arg, values)
		}
		return tc.patterns(ctor, p.Args, tys, vars)

	case ast.PRecord:
		info, err := tc.namedRecord(p.TypeName)
		if err != nil {
			return shape{}, err
		}
		args := make([]types.Type, len(info.Params))
		for i := range args {
			args[i] = tc.fresh()
		}
		if err := fits(info.applied(args)); err != nil {
			return shape{}, err
		}
		ctor := info.Ctors[0]
		// Fields that the pattern leaves out can be anything
		s := shape{ctor: ctor, args: make([]shape, len(ctor.Fields))}
		var seen []string
		for _, f := range p.Fields {
			index, ok := info.field(f.Name)
			if !ok {
				return shape{}, errorAt(0, "record '%s' has no field '%s'%s", p.TypeName, f.Name, diag.DidYouMean(f.Name, ctor.Fields))
			}
			if slices.Contains(seen, f.Name) {
				return shape{}, errorAt(0, "the pattern has the field '%s' twice", f.Name)
			}
			seen = append(seen, f.Name)
			if s.args[index], err = tc.pattern(f.Pat, info.fieldType(index, args), vars); err != nil {
				return shape{}, err
			}
		}
		return s, nil
	}
	return shape{}, errorAt(0, "unknown pattern %T", pat)
}

// patterns checks the patterns for the arguments of a constructor.
func (tc *checker) patterns(ctor *Ctor, pats []ast.Pattern, tys []types.Type, vars *[]patternVariable) (shape, error) {
	s := shape{ctor: ctor, args: make([]shape, len(pats))}
	for i, p := range pats {
		var err error
		if s.args[i], err = tc.pattern(p, tys[i], vars); err != nil {
			return shape{}, err
		}
	}
	return s, nil
}

func recordPatternExample(ctor *Ctor) string {
	s := ctor.Name + " { "
	for i, f := range ctor.Fields {
		if i > 0 {
			s += ", "
		}
		s += f + " = " + f
	}
	return s + " }"
}
