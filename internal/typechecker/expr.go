package typechecker

import (
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// expected is the type that an expression must have, and why.
type expected struct {
	ty  types.Type
	why because
}

// infer returns the type of an expression.
func (tc *checker) infer(e ast.Expr) (types.Type, error) {
	ty := tc.fresh()
	if err := tc.check(e, expected{ty: ty}); err != nil {
		return nil, err
	}
	return tc.prune(ty), nil
}

// check makes sure that an expression has the expected type. What is not known
// about the type yet is learned from the expression.
func (tc *checker) check(e ast.Expr, want expected) error {
	tc.at(e)
	return diag.AtLine(tc.checkExpr(e, want), ast.LineOf(e))
}

// at notes which expression is being looked at, for what is checked later.
func (tc *checker) at(e ast.Expr) {
	if line := ast.LineOf(e); line > 0 {
		tc.line = line
	}
}

// expect compares the type that was found for an expression with the expected
// one.
func (tc *checker) expect(e ast.Expr, want expected, found types.Type) error {
	tc.at(e)
	if c := tc.unify(want.ty, found); c != nil {
		return tc.explain(c, want, found, e)
	}
	return nil
}

func (tc *checker) checkExpr(expr ast.Expr, want expected) error {
	switch e := expr.(type) {
	case ast.IntLit:
		return tc.expect(e, want, types.TInt)
	case ast.FloatLit:
		return tc.expect(e, want, types.TFloat)
	case ast.StringLit:
		return tc.expect(e, want, types.TString)
	case ast.BoolLit:
		return tc.expect(e, want, types.TBool)
	case ast.UnitLit:
		return tc.expect(e, want, types.TUnit)

	case ast.Var:
		if e.Sym == symbol.Todo {
			tc.warn(e.Line, "todo remains in code").Todo = true
		}
		ty, err := tc.use(e.Name, e.Sym)
		if err != nil {
			return err
		}
		return tc.expect(e, want, ty)

	case ast.TypeMember:
		ty, err := tc.inferTypeMember(e)
		if err != nil {
			return err
		}
		return tc.expect(e, want, ty)

	case ast.StringInterp:
		tc.mentionsTrait(tc.source.Prelude.Show)
		for _, part := range e.Parts {
			if _, err := tc.infer(part); err != nil {
				return err
			}
		}
		return tc.expect(e, want, types.TString)

	case ast.TaggedTemplate:
		return tc.checkTaggedTemplate(e, want)

	case ast.UnaryMinus:
		return tc.checkNegation(e, want)

	case ast.Binop:
		return tc.checkBinop(e, want)

	case ast.If:
		if err := tc.check(e.Cond, expected{types.TBool, because{kind: becauseCondition}}); err != nil {
			return err
		}
		branch := tc.sharedBy(want, becauseBranches)
		if err := tc.check(e.ThenExpr, branch); err != nil {
			return err
		}
		return tc.check(e.ElseExpr, branch)

	case ast.Match:
		return tc.checkMatch(e, want)

	case ast.Fun:
		return tc.checkFun(e, want)

	case ast.App:
		return tc.checkApp(e, want)

	case ast.Let:
		return tc.checkLet(e, e.InExpr, want, func() error { return tc.defineLet(e) })
	case ast.LetRec:
		return tc.checkLet(e, e.InExpr, want, func() error { return tc.defineLetRec(e) })
	case ast.LetPat:
		return tc.checkLet(e, e.InExpr, want, func() error { return tc.definePattern(e) })

	case ast.ListLit:
		elem, mismatch := tc.elementOf(want)
		for _, item := range e.Items {
			if err := tc.check(item, elem); err != nil {
				return err
			}
		}
		if mismatch != nil {
			return tc.explain(mismatch, want, types.TList(elem.ty), e)
		}
		return nil

	case ast.TupleLit:
		items := make([]types.Type, len(e.Items))
		for i := range items {
			items[i] = tc.fresh()
		}
		ty := types.TTuple(items)
		mismatch := tc.attempt(want.ty, ty)
		for i, item := range e.Items {
			if err := tc.check(item, expected{items[i], want.why.inside()}); err != nil {
				return err
			}
		}
		if mismatch != nil {
			return tc.explain(mismatch, want, ty, e)
		}
		return nil

	case ast.RecordCreate:
		return tc.checkRecordCreate(e, want)

	case ast.FieldAccess:
		ty, err := tc.inferFieldAccess(e)
		if err != nil {
			return err
		}
		return tc.expect(e, want, ty)

	case ast.RecordUpdate:
		return tc.checkRecordUpdate(e, want)

	case ast.Assert:
		if err := tc.check(e.Expr, expected{types.TBool, because{kind: becauseAssert}}); err != nil {
			return err
		}
		return tc.expect(e, want, types.TUnit)

	case ast.TypeDecl, ast.Import, ast.Export, ast.TraitDecl, ast.ImplDecl, ast.TypeAnnotation, ast.ExternalDecl, ast.TestDecl:
		return errorAt(0, "this declaration can only stand at the top level of a module")
	}
	return errorAt(0, "unknown expression %T", expr)
}

// use returns the type of a name at one place where it is used.
func (tc *checker) use(name string, s *symbol.Symbol) (types.Type, error) {
	b := tc.lookup(s)
	// Which impl of a trait method runs is decided by the arguments, when the
	// program runs. If only the result mentions the type, it cannot be decided.
	if s.Kind == symbol.Method {
		for _, c := range b.scheme.Constraints {
			if c.Trait == s.Owner && !isAccepted(b.scheme.Ty, c.Param) {
				return nil, errorAt(0, "cannot infer which impl of `%s` to use — the type appears only in the return position. Use the qualified form: Type:%s%s", name, s.Name, tc.exampleOfMember(s))
			}
		}
	}
	tc.mentionsName(b)
	if b.undecided != nil {
		tc.undecided = b.undecided
	}
	ty, _ := tc.instantiate(b)
	return ty, nil
}

// isAccepted reports whether a type variable occurs in an argument of a
// function type.
func isAccepted(ty types.Type, variable *types.Param) bool {
	for {
		arg, result, ok := types.SplitFun(ty)
		if !ok {
			return false
		}
		if slices.Contains(paramsIn(arg), variable) {
			return true
		}
		ty = result
	}
}

// sharedBy returns what is expected of expressions that must all have the
// expected type. If that type is not known, they decide it together, and then a
// mismatch is between them.
func (tc *checker) sharedBy(want expected, kind becauseKind) expected {
	if _, unknown := tc.prune(want.ty).(*types.Var); unknown {
		want.why = because{kind: kind}
	}
	return want
}

// elementOf returns what is expected of the elements of a list, and what is
// wrong if no list is expected at all.
func (tc *checker) elementOf(want expected) (expected, *clash) {
	elem := tc.fresh()
	mismatch := tc.attempt(want.ty, types.TList(elem))
	inside := expected{elem, want.why.inside()}
	return tc.sharedBy(inside, becauseElements), mismatch
}

func (tc *checker) checkLet(e, in ast.Expr, want expected, define func() error) error {
	if in == nil {
		return errorAt(0, "this let has no 'in': write 'in' and what to do with the definition")
	}
	if err := define(); err != nil {
		return err
	}
	return tc.check(in, want)
}

func (tc *checker) checkFun(e ast.Fun, want expected) error {
	param, result, ok := types.SplitFun(want.ty)
	var mismatch *clash
	var ty types.Type
	if !ok {
		param, result = tc.fresh(), tc.fresh()
		ty = types.TFun(param, result)
		mismatch = tc.attempt(want.ty, ty)
	}
	tc.bind(e.Sym, &binding{scheme: types.Scheme{Ty: param}})
	err := tc.check(e.Body, expected{result, want.why.result()})
	if err == nil && mismatch != nil {
		return tc.explain(mismatch, want, ty, e)
	}
	return err
}

// checkApp checks a function with all its arguments at once. What is expected
// of the result is compared first, so that it is known inside the arguments.
func (tc *checker) checkApp(e ast.App, want expected) error {
	head, args := ast.Expr(e), []ast.Expr{}
	for {
		app, ok := head.(ast.App)
		if !ok {
			break
		}
		args = append(args, app.Arg)
		head = app.Func
	}
	fn, err := tc.infer(head)
	if err != nil {
		return err
	}
	result, known := fn, true
	for range args {
		if _, result, known = types.SplitFun(result); !known {
			break
		}
	}
	var mismatch *clash
	if known {
		mismatch = tc.attempt(want.ty, result)
	}
	name := calledName(head)
	ty := fn
	for i := range args {
		arg := args[len(args)-1-i]
		param, rest, ok := types.SplitFun(ty)
		if !ok {
			v, unknown := tc.prune(ty).(*types.Var)
			if !unknown || v.Rigid != "" {
				return tc.tooManyArguments(name, fn, i, len(args), ast.LineOf(arg))
			}
			param, rest = tc.fresh(), tc.fresh()
			if c := tc.unify(ty, types.TFun(param, rest)); c != nil {
				return tc.explain(c, expected{ty: ty}, types.TFun(param, rest), e)
			}
		}
		why := because{kind: becauseArgument, name: name, index: i + 1}
		if err := tc.check(arg, expected{param, why}); err != nil {
			return err
		}
		ty = rest
	}
	if mismatch != nil {
		return tc.explain(mismatch, want, result, e)
	}
	if known {
		return nil
	}
	return tc.expect(e, want, ty)
}

// calledName returns what a function is called in the source, or "".
func calledName(head ast.Expr) string {
	switch h := head.(type) {
	case ast.Var:
		return h.Name
	case ast.TypeMember:
		return h.TypeName + ":" + h.Member
	case ast.FieldAccess:
		return h.Field
	}
	return ""
}

func (tc *checker) checkTaggedTemplate(e ast.TaggedTemplate, want expected) error {
	tag, err := tc.use(e.Tag, e.Sym)
	if err != nil {
		return err
	}
	elem, result := tc.fresh(), tc.fresh()
	shape := types.TFun(types.TList(types.TString), types.TFun(types.TList(elem), result))
	if c := tc.attempt(shape, tag); c != nil {
		return errorAt(0, "'%s' cannot be the tag of a template: it must be a function that takes [String] and a list of the values, but it is %s", e.Tag, tc.print.Type(tag))
	}
	for _, value := range e.Values {
		if err := tc.check(value, expected{elem, because{kind: becauseTemplate, name: e.Tag}}); err != nil {
			return err
		}
	}
	return tc.expect(e, want, result)
}

func (tc *checker) checkMatch(e ast.Match, want expected) error {
	value, err := tc.infer(e.Scrutinee)
	if err != nil {
		return err
	}
	arm := tc.sharedBy(want, becauseArms)
	shapes := make([]shape, len(e.Arms))
	for i, a := range e.Arms {
		tc.line = a.Line
		if shapes[i], err = tc.pattern(a.Pat, value); err != nil {
			return diag.AtLine(err, a.Line)
		}
		if err := tc.check(a.Body, arm); err != nil {
			return err
		}
	}
	code := tc.print.Code()
	if missing := missingPatterns(shapes, code); len(missing) > 0 {
		return notExhaustive(missing, code)
	}
	for _, i := range unreachablePatterns(shapes) {
		tc.warn(e.Arms[i].Line, "unreachable pattern: the arms above it already match every value that it matches")
	}
	return nil
}
