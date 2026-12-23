package typechecker

import (
	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

func (tc *checker) checkBinop(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.Binop)
	sign := ast.BinopSym[e.Op]
	// both checks operands that have to be of a certain type
	both := func(ty types.Type) (left, right core.Expr, err error) {
		operand := expected{ty, because{kind: becauseOperand, name: sign}}
		if left, err = tc.check(e.Left, operand); err == nil {
			right, err = tc.check(e.Right, operand)
		}
		return left, right, err
	}
	binary := func(ty types.Type, left, right core.Expr) (core.Expr, error) {
		return &core.Binary{Node: node(ty, e.At), Op: e.Op, Left: left, Right: right}, tc.expect(expr, want, ty)
	}
	switch e.Op {
	case "Add", "Sub", "Mul", "Div":
		left, ty, err := tc.infer(e.Left)
		if err != nil {
			return nil, err
		}
		if err := tc.isNumber(ty, sign, e.Left); err != nil {
			return nil, err
		}
		right, rightType, err := tc.infer(e.Right)
		if err != nil {
			return nil, err
		}
		if err := tc.isNumber(rightType, sign, e.Right); err != nil {
			return nil, err
		}
		if c := tc.attempt(ty, rightType); c != nil {
			return nil, tc.explain(c, expected{ty, because{kind: becauseArithmetic, name: sign, left: e.Left}}, rightType, e.Right)
		}
		return binary(ty, left, right)

	case "Mod":
		left, right, err := both(types.TInt)
		if err != nil {
			return nil, err
		}
		return binary(types.TInt, left, right)

	case "Concat":
		left, right, err := both(types.TString)
		if err != nil {
			return nil, err
		}
		return binary(types.TString, left, right)

	case "And", "Or":
		left, right, err := both(types.TBool)
		if err != nil {
			return nil, err
		}
		tree := &core.If{Node: node(types.TBool, e.At), Cond: left}
		if e.Op == "And" {
			tree.Then, tree.Else = right, &core.Bool{Node: node(types.TBool, e.At)}
		} else {
			tree.Then, tree.Else = &core.Bool{Node: node(types.TBool, e.At), Value: true}, right
		}
		return tree, tc.expect(expr, want, types.TBool)

	case "Lt", "Gt", "Leq", "Geq", "Eq", "Neq":
		left, ty, err := tc.infer(e.Left)
		if err != nil {
			return nil, err
		}
		right, rightType, err := tc.infer(e.Right)
		if err != nil {
			return nil, err
		}
		if c := tc.attempt(ty, rightType); c != nil {
			return nil, tc.explain(c, expected{ty, because{kind: becauseCompared, name: sign, left: e.Left}}, rightType, e.Right)
		}
		trait := tc.traitOfOperator(e.Op)
		if c := tc.ask(trait, ty, e); c != nil {
			return nil, tc.explain(c, expected{ty: ty}, ty, e)
		}
		tc.mentionsTrait(trait)
		return binary(types.TBool, left, right)

	case "Cons":
		elem, mismatch := tc.elementOf(want)
		left, err := tc.check(e.Left, elem)
		if err != nil {
			return nil, err
		}
		list := types.TList(elem.ty)
		right, err := tc.check(e.Right, expected{list, because{kind: becauseTail}})
		if err != nil {
			return nil, err
		}
		if mismatch != nil {
			return nil, tc.explain(mismatch, want, list, e)
		}
		return &core.Binary{Node: node(list, e.At), Op: e.Op, Left: left, Right: right}, nil
	}
	return nil, errorAt(0, "unknown operator: %s", e.Op)
}

func (tc *checker) isNumber(ty types.Type, sign string, e ast.Expr) error {
	if tc.require(symbol.Num, ty) != nil {
		hint := ""
		if sign == "+" && isCon(ty, symbol.String) {
			hint = ". Use ++ to join strings"
		}
		s := tc.print.Types(ty, types.TInt, types.TFloat)
		return diag.At(errorAt(0, "(%s) works on %s and %s, but this is %s%s", sign, s[1], s[2], s[0], hint), ast.LineOf(e), ast.PlaceOf(e))
	}
	return nil
}

func (tc *checker) checkNegation(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.UnaryMinus)
	operand, ty, err := tc.infer(e.Expr)
	if err != nil {
		return nil, err
	}
	if err := tc.isNumber(ty, "-", e.Expr); err != nil {
		return nil, err
	}
	return &core.Negate{Node: node(ty, e.At), Expr: operand}, tc.expect(expr, want, ty)
}

func isCon(ty types.Type, s *symbol.Symbol) bool {
	con, ok := types.Prune(ty).(types.TCon)
	return ok && con.Sym == s
}

// traitOfOperator returns the trait that gives an operator its meaning, or nil.
func (tc *checker) traitOfOperator(op string) *symbol.Symbol {
	switch op {
	case "Eq", "Neq":
		return tc.source.Prelude.Eq
	case "Lt", "Gt", "Leq", "Geq":
		return tc.source.Prelude.Ord
	}
	return nil
}
