package typechecker

import (
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file checks lines that only do something, in a let and in a test. See docs/let-spec.md.

const noIn = "this let has no 'in': write 'in' and what to do with the definition"

// checkEffect checks a line of a let or of a test that only does something. Its value is lost, so it
// has to be (). ofTest says that the line is not in a let. A line of zero means the one that it starts in.
func (tc *checker) checkEffect(e ast.Expr, line int, ofTest bool) (core.Expr, error) {
	tree, ty, err := tc.infer(e)
	if err != nil {
		return nil, err
	}
	if line == 0 {
		line = int(tree.Place().Line)
	}
	if ty, err = tc.settled(ty); err != nil {
		return nil, err
	}
	if v, ok := ty.(*types.Var); ok && v.Rigid == "" && !slices.Contains(v.Traits, symbol.Num) {
		if c := tc.unify(v, types.TUnit); c != nil {
			return nil, tc.explain(c, expected{ty: types.TUnit}, types.TUnit, e)
		}
		return tree, nil
	}
	if isCon(ty, symbol.Unit) {
		return tree, nil
	}
	return nil, tc.notUnit(ty, line, ofTest)
}

// settled returns a type, after working out what can be known about it by now.
func (tc *checker) settled(ty types.Type) (types.Type, error) {
	if _, unknown := tc.prune(ty).(*types.Var); unknown && len(tc.fields) > 0 {
		if err := tc.settleFields(false); err != nil {
			return nil, err
		}
	}
	return tc.prune(ty), nil
}

// notUnit is the error for a line that gives something and does nothing with it.
func (tc *checker) notUnit(ty types.Type, line int, ofTest bool) error {
	if v, ok := ty.(*types.Var); ok && v.Rigid == "" { // some number
		ty = types.TInt
	}
	shown := tc.print.Type(ty)
	name, ignore, pass := "x = ...", "_ = ...", ", pass the %s on with _ <- ...,"
	if ofTest {
		name, ignore, pass = "let x = ...", "let _ = ...", "%.0s,"
	}
	if end := tc.endingOf(ty); end != nil {
		return errorAt(line, "this line gives %s, and nothing looks at it. Handle the %s with 'match'"+pass+" or ignore it with %s", shown, end.bad.Name, end.bad.Name, ignore)
	}
	if _, _, ok := types.SplitFun(ty); ok {
		return errorAt(line, "this line does nothing, because it only gives a function: %s. Is an argument missing? If not, ignore it with %s", shown, ignore)
	}
	if isCon(ty, symbol.Bool) && tc.test() != nil {
		return errorAt(line, "this line gives a %s, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with %s", shown, ignore)
	}
	return errorAt(line, "this line gives %s, and nothing looks at it. A line without a name has to give (). Give it a name with %s, or ignore it with %s", shown, name, ignore)
}

// effect returns a line that only does something, followed by the rest.
func effect(line, rest core.Expr, at diag.Span) core.Expr {
	ignored := &core.Binding{Sym: symbol.NewLocal("_", diag.Span{}), Body: line}
	return &core.Let{Node: node(rest.Type(), at), Group: &core.Group{Bindings: []*core.Binding{ignored}}, Body: rest}
}

func (tc *checker) checkDo(e ast.Do, want expected) (core.Expr, error) {
	if e.InExpr == nil {
		return nil, errorAt(0, noIn)
	}
	line, err := tc.checkEffect(e.Body, e.Line, false)
	if err != nil {
		return nil, err
	}
	rest, err := tc.check(e.InExpr, want)
	if err != nil {
		return nil, err
	}
	return effect(line, rest, e.At), nil
}

// ending is one of the two types that <- is for: the constructor with the value, and the one that ends
// the let.
type ending struct {
	sym       *symbol.Symbol // the type
	good, bad *symbol.Symbol
	hasError  bool // bad has an argument, which is the second one of the type
}

func (tc *checker) endings() [2]ending {
	e := tc.source.Endings
	return [2]ending{{e.Result, e.Ok, e.Err, true}, {e.Maybe, e.Just, e.Nothing, false}}
}

// endingOf says which of them a type is, or returns nil.
func (tc *checker) endingOf(ty types.Type) *ending {
	con, ok := tc.prune(ty).(types.TCon)
	if !ok {
		return nil
	}
	for _, end := range tc.endings() {
		if end.sym != nil && end.sym == con.Sym {
			return &end
		}
	}
	return nil
}
