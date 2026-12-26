package typechecker

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// expected is the type that an expression must have, and why.
type expected struct {
	ty  types.Type
	why because
}

// infer returns an expression of the typed tree and its type.
func (tc *checker) infer(e ast.Expr) (core.Expr, types.Type, error) {
	ty := tc.fresh()
	tree, err := tc.check(e, expected{ty: ty})
	if err != nil {
		return nil, nil, err
	}
	return tree, tc.prune(ty), nil
}

// check makes sure that an expression has the expected type. What is not known
// about the type yet is learned from the expression. The result is the expression
// in the typed tree, in which types and evidence become final at the end of the
// module, see finish.go. If there is an error, it can be anything.
func (tc *checker) check(e ast.Expr, want expected) (core.Expr, error) {
	tc.at(e)
	tree, err := tc.checkExpr(e, want)
	if err != nil {
		return nil, diag.At(err, ast.LineOf(e), ast.PlaceOf(e))
	}
	return tree, nil
}

// node is what an expression of the typed tree has in common with others.
func node(ty types.Type, at diag.Span) core.Node { return core.Node{Ty: ty, At: at} }

// at notes which expression is being looked at, for what is checked later.
func (tc *checker) at(e ast.Expr) {
	if line := ast.LineOf(e); line > 0 {
		tc.line, tc.place = line, ast.PlaceOf(e)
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

func (tc *checker) checkExpr(expr ast.Expr, want expected) (core.Expr, error) {
	switch e := expr.(type) {
	case ast.IntLit:
		return &core.Int{Node: node(types.TInt, e.At), Value: e.Value}, tc.expect(expr, want, types.TInt)
	case ast.FloatLit:
		return &core.Float{Node: node(types.TFloat, e.At), Value: e.Value}, tc.expect(expr, want, types.TFloat)
	case ast.StringLit:
		return &core.String{Node: node(types.TString, e.At), Value: e.Value}, tc.expect(expr, want, types.TString)
	case ast.BoolLit:
		return &core.Bool{Node: node(types.TBool, e.At), Value: e.Value}, tc.expect(expr, want, types.TBool)
	case ast.UnitLit:
		return &core.Unit{Node: node(types.TUnit, e.At)}, tc.expect(expr, want, types.TUnit)

	case ast.Var:
		if e.Sym == symbol.Todo {
			tc.warn(e.Line, "todo remains in code").Todo = true
		}
		v := tc.use(e.Sym, e.At)
		return v, tc.expect(expr, want, v.Ty)

	case ast.TypeMember:
		v, err := tc.inferTypeMember(e)
		if err != nil {
			return nil, err
		}
		return v, tc.expect(expr, want, v.Type())

	case ast.StringInterp:
		tc.mentionsTrait(tc.source.Prelude.Show)
		tree := &core.Interp{Node: node(types.TString, e.At), Parts: make([]core.Expr, len(e.Parts))}
		for i, part := range e.Parts {
			shown, ty, err := tc.infer(part)
			if err != nil {
				return nil, err
			}
			tree.Parts[i] = shown
			if c := tc.ask(tc.source.Prelude.Show, ty, part); c != nil {
				return nil, tc.explain(c, expected{ty: ty}, ty, part)
			}
		}
		return tree, tc.expect(expr, want, types.TString)

	case ast.TaggedTemplate:
		return tc.checkTaggedTemplate(expr, want)

	case ast.UnaryMinus:
		return tc.checkNegation(expr, want)

	case ast.Binop:
		return tc.checkBinop(expr, want)

	case ast.If:
		cond, err := tc.check(e.Cond, expected{types.TBool, because{kind: becauseCondition}})
		if err != nil {
			return nil, err
		}
		branch := tc.sharedBy(want, becauseBranches)
		then, err := tc.check(e.ThenExpr, branch)
		if err != nil {
			return nil, err
		}
		other, err := tc.check(e.ElseExpr, branch)
		return &core.If{Node: node(want.ty, e.At), Cond: cond, Then: then, Else: other}, err

	case ast.Match:
		return tc.checkMatch(expr, want)

	case ast.Fun:
		return tc.checkFun(expr, want)

	case ast.App:
		return tc.checkApp(expr, want)

	case ast.Let:
		return tc.checkLet(e.At, e.InExpr, want, func() (inside, error) { return tc.defineLet(e) })
	case ast.LetRec:
		return tc.checkLet(e.At, e.InExpr, want, func() (inside, error) { return tc.defineLetRec(e) })
	case ast.LetPat:
		return tc.checkLet(e.At, e.InExpr, want, func() (inside, error) { return tc.definePattern(e) })
	case ast.Do:
		return tc.checkDo(e, want)
	case ast.Bind:
		return tc.checkBind(e, want)

	case ast.ListLit:
		elem, mismatch := tc.elementOf(want)
		tree := &core.List{Node: node(want.ty, e.At), Items: make([]core.Expr, len(e.Items))}
		for i, item := range e.Items {
			var err error
			if tree.Items[i], err = tc.check(item, elem); err != nil {
				return nil, err
			}
		}
		if mismatch != nil {
			return nil, tc.explain(mismatch, want, types.TList(elem.ty), e)
		}
		return tree, nil

	case ast.TupleLit:
		items := make([]types.Type, len(e.Items))
		for i := range items {
			items[i] = tc.fresh()
		}
		ty := types.TTuple(items)
		mismatch := tc.attempt(want.ty, ty)
		tree := &core.Tuple{Node: node(ty, e.At), Items: make([]core.Expr, len(e.Items))}
		for i, item := range e.Items {
			var err error
			if tree.Items[i], err = tc.check(item, expected{items[i], want.why.inside()}); err != nil {
				return nil, err
			}
		}
		if mismatch != nil {
			return nil, tc.explain(mismatch, want, ty, e)
		}
		return tree, nil

	case ast.RecordCreate:
		return tc.checkRecordCreate(expr, want)

	case ast.FieldAccess:
		tree, err := tc.inferFieldAccess(e)
		if err != nil {
			return nil, err
		}
		return tree, tc.expect(expr, want, tree.Ty)

	case ast.RecordUpdate:
		return tc.checkRecordUpdate(expr, want)

	case ast.Assert:
		cond, err := tc.check(e.Expr, expected{types.TBool, because{kind: becauseAssert}})
		if err != nil {
			return nil, err
		}
		return &core.Assert{Node: node(types.TUnit, e.At), Expr: cond}, tc.expect(expr, want, types.TUnit)

	case ast.TypeDecl, ast.Import, ast.Export, ast.TraitDecl, ast.ImplDecl, ast.TypeAnnotation, ast.ExternalDecl, ast.PlatformDecl, ast.TestDecl:
		return nil, errorAt(0, "this declaration can only stand at the top level of a module")
	}
	return nil, errorAt(0, "unknown expression %T", expr)
}

// use returns one mention of a name. Which impls it needs follows from what its
// types turn out to be.
func (tc *checker) use(s *symbol.Symbol, at diag.Span) *core.Var {
	if l := tc.locals[s]; l.ty != nil {
		return &core.Var{Node: node(l.ty, at), Sym: s}
	}
	b := tc.lookup(s)
	tc.mentionsName(b)
	ty, args := tc.instantiate(b)
	v := &core.Var{Node: node(ty, at), Sym: s, Types: args}
	if b.mentions != nil {
		*b.mentions = append(*b.mentions, v)
	}
	return v
}

// sharedBy returns what is expected of expressions that must all have the
// expected type. If that type is not known, they decide it together, and then a
// mismatch is between them.
func (tc *checker) sharedBy(want expected, kind becauseKind) expected {
	if _, unknown := tc.prune(want.ty).(*types.Var); unknown {
		want.why = because{kind: kind}
	} else if a := want.why.arrow; a != nil && a.outer.kind == becauseNothing {
		// x <- e only says a part of the type
		inside := *a
		inside.outer = because{kind: kind}
		want.why.arrow = &inside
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

// inside puts an expression inside of a definition: after its in. at is what both
// cover together.
type inside func(body core.Expr, at diag.Span) core.Expr

func (tc *checker) checkLet(at diag.Span, in ast.Expr, want expected, define func() (inside, error)) (core.Expr, error) {
	if in == nil {
		return nil, errorAt(0, noIn)
	}
	definition, err := define()
	if err != nil {
		return nil, err
	}
	body, err := tc.check(in, want)
	if err != nil {
		return nil, err
	}
	return definition(body, at), nil
}

func (tc *checker) checkFun(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.Fun)
	param, result, ok := types.SplitFun(want.ty)
	var mismatch *clash
	var ty types.Type
	if !ok {
		param, result = tc.fresh(), tc.fresh()
		ty = types.TFun(param, result)
		mismatch = tc.attempt(want.ty, ty)
	}
	tc.locals[e.Sym] = local{ty: param}
	var pat core.Pattern
	if e.Pat != nil {
		var err error
		if pat, err = tc.parameter(e, param); err != nil {
			return nil, err
		}
	}
	body, err := tc.check(e.Body, expected{result, want.why.result()})
	if err == nil && mismatch != nil {
		err = tc.explain(mismatch, want, ty, e)
	}
	tree := &core.Lambda{Node: node(want.ty, e.At), Param: e.Sym, Body: body}
	if e.Pat != nil && err == nil {
		takeApart(tree, e.ParamAt, pat, param)
	}
	return tree, err
}

// parameter checks the pattern that is the parameter of a function. It has to match every value.
func (tc *checker) parameter(e ast.Fun, ty types.Type) (core.Pattern, error) {
	tc.line, tc.place = int(e.ParamAt.Line), e.ParamAt
	pat, matched, err := tc.pattern(e.Pat, ty)
	if err != nil {
		d := diag.Of(err)
		d.Msg = fmt.Sprintf("in the parameter %s: %s", e.ParamText(), d.Msg)
		return nil, diag.At(d, int(e.ParamAt.Line), e.ParamAt)
	}
	if missing := missingPatterns([]shape{matched}, tc.print.Code()); len(missing) > 0 {
		err := errorAt(0, "the parameter %s does not match every value, for example not %s. Give it a name, and use 'match' in the function to say what happens then",
			e.ParamText(), missing[0])
		return nil, diag.At(err, int(e.ParamAt.Line), e.ParamAt)
	}
	tc.warnOfAlternatives([]shape{matched}, 0)
	return pat, nil
}

// warnOfAlternatives warns of alternatives that never match, in one arm of a match or in a pattern on its own.
func (tc *checker) warnOfAlternatives(shapes []shape, arm int) {
	for _, alt := range unreachableAlternatives(shapes, arm) {
		tc.warn(int(ast.PatternPlace(alt).Line), fmt.Sprintf("unreachable alternative %s: what comes before it already matches every value that it matches", ast.PatternText(alt)))
	}
}

// takeApart puts the match for the parameter of a function into it. That goes into the innermost function, after
// all parameters: \(a, b) -> \c -> e is \p -> \c -> match p when (a, b) -> e. So a function has as many parameters
// as in the source. A match with one arm that fits every value does nothing, so it makes no difference when it runs.
func takeApart(fn *core.Lambda, at diag.Span, pat core.Pattern, ty types.Type) {
	argument := &core.Var{Node: node(ty, at), Sym: fn.Param}
	for {
		inner, ok := fn.Body.(*core.Lambda)
		if !ok {
			break
		}
		inner.At = at.To(inner.At) // the pattern is a part of it now
		fn = inner
	}
	fn.Body = &core.Match{Node: node(fn.Body.Type(), at.To(fn.Body.Place())), Scrutinee: argument, Arms: []core.Arm{{Pat: pat, Body: fn.Body}}}
}

// checkApp checks a function with all its arguments at once. What is expected
// of the result is compared first, so that it is known inside the arguments.
func (tc *checker) checkApp(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.App)
	var few [4]ast.App
	apps := append(few[:0], e) // from the outside, so the last argument comes first
	head := e.Func
	for {
		app, ok := head.(ast.App)
		if !ok {
			break
		}
		apps = append(apps, app)
		head = app.Func
	}
	tree, fn, err := tc.infer(head)
	if err != nil {
		return nil, err
	}
	result, known := fn, true
	for range apps {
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
	for i := range apps {
		app := apps[len(apps)-1-i]
		param, rest, ok := types.SplitFun(ty)
		if !ok {
			v, unknown := tc.prune(ty).(*types.Var)
			if !unknown || v.Rigid != "" {
				err, wrong := tc.tooManyArguments(name, fn, i, len(apps), ast.LineOf(app.Arg)), app.Arg
				if i == 0 {
					wrong = head
				}
				return nil, diag.At(err, ast.LineOf(wrong), ast.PlaceOf(wrong))
			}
			param, rest = tc.fresh(), tc.fresh()
			if c := tc.unify(ty, types.TFun(param, rest)); c != nil {
				return nil, tc.explain(c, expected{ty: ty}, types.TFun(param, rest), e)
			}
		}
		why := because{kind: becauseArgument, name: name, index: i + 1}
		arg, err := tc.check(app.Arg, expected{param, why})
		if err != nil {
			return nil, err
		}
		ty = rest
		tree = &core.App{Node: node(rest, app.At), Func: tree, Arg: arg, Pipe: app.Pipe}
	}
	if mismatch != nil {
		return nil, tc.explain(mismatch, want, result, e)
	}
	if known {
		return tree, nil
	}
	return tree, tc.expect(expr, want, ty)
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

func (tc *checker) checkTaggedTemplate(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.TaggedTemplate)
	tag := tc.use(e.Sym, e.At)
	elem, result := tc.fresh(), tc.fresh()
	texts, values := types.TList(types.TString), types.TList(elem)
	if c := tc.attempt(types.TFun(texts, types.TFun(values, result)), tag.Ty); c != nil {
		return nil, errorAt(0, "'%s' cannot be the tag of a template: it must be a function that takes [String] and a list of the values, but it is %s", e.Tag, tc.print.Type(tag.Ty))
	}
	textList := &core.List{Node: node(texts, e.At), Items: make([]core.Expr, len(e.Strings))}
	for i, s := range e.Strings {
		textList.Items[i] = &core.String{Node: node(types.TString, e.At), Value: s}
	}
	valueList := &core.List{Node: node(values, e.At), Items: make([]core.Expr, len(e.Values))}
	for i, value := range e.Values {
		var err error
		if valueList.Items[i], err = tc.check(value, expected{elem, because{kind: becauseTemplate, name: e.Tag}}); err != nil {
			return nil, err
		}
	}
	tree := &core.App{Node: node(types.TFun(values, result), e.At), Func: tag, Arg: textList}
	return &core.App{Node: node(result, e.At), Func: tree, Arg: valueList}, tc.expect(expr, want, result)
}

func (tc *checker) checkMatch(expr ast.Expr, want expected) (core.Expr, error) {
	e := expr.(ast.Match)
	scrutinee, value, err := tc.infer(e.Scrutinee)
	if err != nil {
		return nil, err
	}
	arm := tc.sharedBy(want, becauseArms)
	tree := &core.Match{Node: node(want.ty, e.At), Scrutinee: scrutinee, Arms: make([]core.Arm, len(e.Arms))}
	shapes := make([]shape, len(e.Arms))
	for i, a := range e.Arms {
		tc.line, tc.place = a.Line, ast.PatternPlace(a.Pat)
		if tree.Arms[i].Pat, shapes[i], err = tc.pattern(a.Pat, value); err != nil {
			return nil, diag.AtLine(err, a.Line)
		}
		if tree.Arms[i].Body, err = tc.check(a.Body, arm); err != nil {
			return nil, err
		}
	}
	code := tc.print.Code()
	if missing := missingPatterns(shapes, code); len(missing) > 0 {
		return nil, notExhaustive(missing, code)
	}
	unreachable := unreachablePatterns(shapes)
	for i, arm := range e.Arms {
		if slices.Contains(unreachable, i) {
			tc.warn(arm.Line, "unreachable pattern: the arms above it already match every value that it matches")
			continue
		}
		tc.warnOfAlternatives(shapes, i)
	}
	return tree, nil
}
