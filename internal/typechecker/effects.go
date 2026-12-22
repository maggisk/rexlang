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

const noIn = "this let has no 'in': write 'in', and then what the let gives"

// effectLine is a line of a let or of a test that only does something. Its value is lost, so it has to
// be ().
type effectLine struct {
	ty      types.Type
	line    int
	ofTest  bool // it is not in a let
	current int  // see checker.current
}

// checkEffect checks such a line. If nothing before it says what it gives, something after it can, such as
// another arm of a function that uses itself. Then the line waits for that, see decideLines.
func (tc *checker) checkEffect(e ast.Expr, line int, ofTest bool) (core.Expr, error) {
	tree, ty, err := tc.infer(e)
	if err != nil {
		return nil, err
	}
	l := effectLine{ty, line, ofTest, tc.current}
	if v, ok := tc.prune(ty).(*types.Var); ok && v.Rigid == "" {
		tc.lines = append(tc.lines, l)
		return tree, nil
	}
	return tree, tc.decideLine(l)
}

// decideLines checks the lines that have waited. What is still not known, and belongs to a deeper level than
// this one, becomes (). That has to come before generalize. The others wait for a definition further out, or for the
// end of the module if they have to do with a constant that has one type.
func (tc *checker) decideLines(level int32) error {
	waiting := tc.lines
	tc.lines = nil
	for _, l := range waiting {
		if v, ok := tc.prune(l.ty).(*types.Var); ok && v.Rigid == "" && v.Level <= level {
			tc.lines = append(tc.lines, l)
		} else if err := tc.decideLine(l); err != nil {
			return err
		}
	}
	return nil
}

// decideLine checks that a line gives (), and makes it so if nothing says what it gives.
func (tc *checker) decideLine(l effectLine) error {
	ty := tc.prune(l.ty)
	if v, ok := ty.(*types.Var); ok && v.Rigid == "" && !slices.Contains(v.Traits, symbol.Num) {
		line, current := tc.line, tc.current
		tc.line, tc.current = l.line, l.current
		c := tc.unify(v, types.TUnit)
		tc.line, tc.current = line, current
		if c == nil {
			return nil
		}
		return tc.unusedValue(l, "something with "+tc.print.Symbols(c.trait)[0]+", which () does not have")
	}
	if isCon(ty, symbol.Unit) {
		return nil
	}
	return tc.notUnit(ty, l)
}

// notUnit is the error for a line that gives something of another type.
func (tc *checker) notUnit(ty types.Type, l effectLine) error {
	if v, ok := ty.(*types.Var); ok && v.Rigid == "" { // some number
		ty = types.TInt
	}
	shown := tc.print.Type(ty)
	if end := tc.endingOf(ty); end != nil && l.ofTest {
		return errorAt(l.line, "this line gives %s, and nothing looks at it. Handle the %s with 'match', or ignore it with %s", shown, end.bad.Name, l.ignored())
	} else if end != nil {
		return errorAt(l.line, "this line gives %s, and nothing looks at it. Handle the %s with 'match', pass the %s on with _ <- ..., or ignore it with %s", shown, end.bad.Name, end.bad.Name, l.ignored())
	}
	if _, _, ok := types.SplitFun(ty); ok {
		return errorAt(l.line, "this line does nothing, because it only gives a function: %s. Is an argument missing? If not, ignore it with %s", shown, l.ignored())
	}
	if isCon(ty, symbol.Bool) && tc.test() != nil {
		return errorAt(l.line, "this line gives a %s, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with %s", shown, l.ignored())
	}
	return tc.unusedValue(l, shown)
}

func (tc *checker) unusedValue(l effectLine, what string) error {
	name := "x = ..."
	if l.ofTest {
		name = "let x = ..."
	}
	return errorAt(l.line, "this line gives %s, and nothing looks at it. A line without a name has to give (). Give it a name with %s, or ignore it with %s", what, name, l.ignored())
}

// ignored is how to write the line if its value is not needed.
func (l effectLine) ignored() string {
	if l.ofTest {
		return "let _ = ..."
	}
	return "_ = ..."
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
