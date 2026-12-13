package typechecker

import (
	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

func (tc *checker) checkBinop(e ast.Binop, want expected) error {
	sign := ast.BinopSym[e.Op]
	operand := func(ty types.Type) expected {
		return expected{ty, because{kind: becauseOperand, name: sign}}
	}
	both := func(ty types.Type) error {
		if err := tc.check(e.Left, operand(ty)); err != nil {
			return err
		}
		return tc.check(e.Right, operand(ty))
	}
	switch e.Op {
	case "Add", "Sub", "Mul", "Div":
		ty, err := tc.inferArithmetic(e, sign)
		if err != nil {
			return err
		}
		return tc.expect(e, want, ty)

	case "Mod":
		if err := both(types.TInt); err != nil {
			return err
		}
		return tc.expect(e, want, types.TInt)

	case "Concat":
		if err := both(types.TString); err != nil {
			return err
		}
		return tc.expect(e, want, types.TString)

	case "And", "Or":
		if err := both(types.TBool); err != nil {
			return err
		}
		return tc.expect(e, want, types.TBool)

	case "Lt", "Gt", "Leq", "Geq", "Eq", "Neq":
		left, err := tc.infer(e.Left)
		if err != nil {
			return err
		}
		right, err := tc.infer(e.Right)
		if err != nil {
			return err
		}
		if c := tc.attempt(left, right); c != nil {
			return tc.explain(c, expected{left, because{kind: becauseCompared, name: sign, left: e.Left}}, right, e.Right)
		}
		tc.compared = append(tc.compared, comparison{e.Op, left, e.Line})
		tc.mentionsTrait(tc.traitOfOperator(e.Op))
		return tc.expect(e, want, types.TBool)

	case "Cons":
		elem, mismatch := tc.elementOf(want)
		if err := tc.check(e.Left, elem); err != nil {
			return err
		}
		list := types.TList(elem.ty)
		if err := tc.check(e.Right, expected{list, because{kind: becauseTail}}); err != nil {
			return err
		}
		if mismatch != nil {
			return tc.explain(mismatch, want, list, e)
		}
		return nil
	}
	return errorAt(0, "unknown operator: %s", e.Op)
}

// inferArithmetic returns the type of both sides of an arithmetic operator and
// its result: some type of numbers.
func (tc *checker) inferArithmetic(e ast.Binop, sign string) (types.Type, error) {
	left, err := tc.infer(e.Left)
	if err != nil {
		return nil, err
	}
	if err := tc.isNumber(left, sign, e.Left); err != nil {
		return nil, err
	}
	right, err := tc.infer(e.Right)
	if err != nil {
		return nil, err
	}
	if err := tc.isNumber(right, sign, e.Right); err != nil {
		return nil, err
	}
	if c := tc.attempt(left, right); c != nil {
		return nil, tc.explain(c, expected{left, because{kind: becauseArithmetic, name: sign, left: e.Left}}, right, e.Right)
	}
	return left, nil
}

func (tc *checker) isNumber(ty types.Type, sign string, e ast.Expr) error {
	if tc.require(symbol.Num, ty) != nil {
		hint := ""
		if sign == "+" && isCon(ty, symbol.String) {
			hint = ". Use ++ to join strings"
		}
		s := tc.print.Types(ty, types.TInt, types.TFloat)
		return errorAt(ast.LineOf(e), "(%s) works on %s and %s, but this is %s%s", sign, s[1], s[2], s[0], hint)
	}
	return nil
}

func (tc *checker) checkNegation(e ast.UnaryMinus, want expected) error {
	ty, err := tc.infer(e.Expr)
	if err != nil {
		return err
	}
	if err := tc.isNumber(ty, "-", e.Expr); err != nil {
		return err
	}
	return tc.expect(e, want, ty)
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

// comparison is a use of == or <. Until the end of the definition, it may not
// be known what is compared.
type comparison struct {
	op   string
	ty   types.Type
	line int
}

// checkComparisons rejects comparing functions, which have neither an order nor
// a way to tell whether they are equal.
func (tc *checker) checkComparisons() error {
	for _, c := range tc.compared {
		if !tc.containsFunction(c.ty) {
			continue
		}
		trait := tc.print.Symbols(tc.traitOfOperator(c.op))[0]
		if isCon(c.ty, symbol.Fun) {
			return errorAt(c.line, "(%s) cannot compare functions: there is no %s instance for %s", ast.BinopSym[c.op], trait, tc.print.Type(c.ty))
		}
		return errorAt(c.line, "(%s) cannot compare values of type %s: they contain functions, which have no %s instance", ast.BinopSym[c.op], tc.print.Type(c.ty), trait)
	}
	return nil
}
