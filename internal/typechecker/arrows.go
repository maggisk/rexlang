package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file checks x <- e in a let. See docs/let-spec.md.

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

// of returns the type with a value, and with the error of another one of the same type.
func (e *ending) of(value types.Type, like types.Type) types.TCon {
	args := []types.Type{value}
	if e.hasError {
		args = append(args, errorOf(like))
	}
	return types.TCon{Sym: e.sym, Args: args}
}

// errorOf returns the type of the error in a Result.
func errorOf(ty types.Type) types.Type { return types.Prune(ty).(types.TCon).Args[1] }

// arrow is a line with <- that comes before an expression and decides what type that must have.
type arrow struct {
	ending
	text  string  // the line, such as x <- ...
	outer because // where the type of the let comes from, if that was known
}

// checkBind checks let x <- e in rest, which becomes
//
//	match e
//	    when Ok x -> rest
//	    when Err problem -> Err problem
func (tc *checker) checkBind(e ast.Bind, want expected) (core.Expr, error) {
	if e.InExpr == nil {
		return nil, errorAt(0, noIn)
	}
	this := &arrow{text: "'" + patternText(e.Pat) + " <- ...'"}
	value, ty, err := tc.infer(e.Body)
	if err != nil {
		return nil, err
	}
	tc.line, tc.place = e.Line, e.ArrowAt
	if ty, err = tc.settled(ty); err != nil {
		return nil, err
	}
	end := tc.endingOf(ty)
	if end == nil {
		if end, err = tc.expectedEnding(this, ty, want, e.Line); err != nil {
			return nil, err
		}
		ty = tc.prune(ty)
	}
	this.ending = *end

	result := end.of(tc.fresh(), ty)
	_, unknown := tc.prune(want.ty).(*types.Var)
	if c := tc.attempt(want.ty, result); c != nil {
		return nil, tc.explainOuter(c, this, ty, want, e.Line)
	}
	if want.why.arrow != nil {
		this.outer = want.why.arrow.outer
	} else if !unknown {
		this.outer = want.why
	}

	pat, matched, err := tc.pattern(e.Pat, ty.(types.TCon).Args[0])
	if err != nil {
		return nil, diag.AtLine(err, e.Line)
	}
	if missing := missingPatterns([]shape{matched}, tc.print.Code()); len(missing) > 0 {
		err := errorAt(e.Line, "the pattern before '<-' does not match every value, for example not %s. Use 'match' to say what happens then", missing[0])
		return nil, diag.At(err, e.Line, ast.PatternPlace(e.Pat))
	}
	tc.warnOfAlternatives([]shape{matched}, 0)
	rest, err := tc.check(e.InExpr, expected{result, because{kind: becauseArrow, arrow: this}})
	if err != nil {
		return nil, err
	}

	good := core.Arm{Pat: &core.PCtor{Node: node(ty, pat.Place()), Sym: end.good, Args: []core.Pattern{pat}}, Body: rest}
	again := tc.use(end.bad, e.ArrowAt)
	bad := core.Arm{Pat: &core.PCtor{Node: node(ty, e.ArrowAt), Sym: end.bad}, Body: again}
	var made types.Type = result
	if end.hasError {
		problem, of := symbol.NewLocal("problem", e.ArrowAt), errorOf(ty)
		bad.Pat.(*core.PCtor).Args = []core.Pattern{&core.PVar{Node: node(of, e.ArrowAt), Sym: problem}}
		bad.Body = &core.App{Node: node(result, e.ArrowAt), Func: again, Arg: &core.Var{Node: node(of, e.ArrowAt), Sym: problem}}
		made = types.TFun(of, result)
	}
	if c := tc.unify(again.Ty, made); c != nil {
		return nil, tc.explain(c, expected{ty: made}, again.Ty, nil)
	}
	return &core.Match{Node: node(result, e.At), Scrutinee: value, Arms: []core.Arm{good, bad}}, nil
}

// patternText returns what to call the left side of a line. A pattern is only written out if it is short.
func patternText(pat ast.Pattern) string {
	switch p := pat.(type) {
	case ast.PVar:
		return p.Name
	case ast.PWild:
		return "_"
	case ast.PUnit:
		return "()"
	case ast.PRecord:
		return p.TypeName + " { ... }"
	case ast.PTuple:
		parts := make([]string, len(p.Pats))
		for i, part := range p.Pats {
			if parts[i] = patternText(part); parts[i][0] == '(' {
				return "(...)"
			}
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	return "(...)"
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

// expectedEnding decides whether something is a Result or a Maybe that does not say so itself. Then the type
// that the let must have does, because that is the same one.
func (tc *checker) expectedEnding(this *arrow, ty types.Type, want expected, line int) (*ending, error) {
	v, unknown := ty.(*types.Var)
	if !unknown || v.Rigid != "" || slices.Contains(v.Traits, symbol.Num) {
		return nil, tc.noEnding(ty, line)
	}
	outer, err := tc.settled(want.ty)
	if err != nil {
		return nil, err
	}
	if end := tc.endingOf(outer); end != nil {
		result := types.TCon{Sym: end.sym, Args: make([]types.Type, len(outer.(types.TCon).Args))}
		for i := range result.Args {
			result.Args[i] = tc.fresh()
		}
		if c := tc.unify(v, result); c != nil {
			return nil, tc.explain(c, expected{ty: v}, result, nil)
		}
		return end, nil
	}
	o, unknown := outer.(*types.Var)
	if !unknown || o.Rigid != "" {
		return nil, errorAt(line, "%s passes an Err or a Nothing on, so this let has to give a Result or a Maybe, but here it must be %s. Use 'match' instead", this.text, tc.print.Type(outer))
	}
	advice := "Move the line into a definition of its own that has a signature"
	for i, d := range tc.group {
		// A signature only says something about what is in the type of the definition, and not about the
		// parameters of a function inside
		if in := unknowns(tc.groupTypes[i]); slices.Contains(in, v) || slices.Contains(in, o) {
			advice = fmt.Sprintf("Say it in a signature for '%s'", d.label())
			break
		}
	}
	return nil, errorAt(line, "nothing says here whether the right side of %s is a Result or a Maybe. %s, or use 'match' instead", this.text, advice)
}

// namesake reports whether a type only has the name of another one. In a module with a Result of its own,
// a message has to say which one it means.
func namesake(ty types.Type, sym *symbol.Symbol) bool {
	con, ok := ty.(types.TCon)
	return ok && con.Sym != sym && con.Sym.Name == sym.Name
}

// noEnding is the error for x <- e where e is something else.
func (tc *checker) noEnding(ty types.Type, line int) error {
	number := isCon(ty, symbol.Int) || isCon(ty, symbol.Float)
	if v, ok := ty.(*types.Var); ok && v.Rigid == "" {
		ty, number = types.TInt, true
	}
	msg := "the right side of '<-' has to be a Result or a Maybe, but this is " + tc.print.Type(ty)
	if _, _, ok := types.SplitFun(ty); ok {
		return errorAt(line, "%s. Is an argument missing?", msg)
	}
	if con, ok := ty.(types.TCon); ok && (con.Sym.Name == "Result" || con.Sym.Name == "Maybe") {
		return errorAt(line, "%s, which is another type with that name. '<-' only knows the %s of Std:%s, so use 'match' here", msg, con.Sym.Name, con.Sym.Name)
	}
	if number {
		msg += ". To compare with a negative number, write x < -1"
	}
	return errorAt(line, "%s. For a value as it is, write '=' in place of '<-'", msg)
}

// passes says what a line with <- does: 'x <- ...' passes an Err on.
func (a *arrow) passes() string {
	if a.hasError {
		return a.text + " passes an Err on"
	}
	return a.text + " passes a Nothing on"
}

// needs is what everything after the line must be.
func (a *arrow) needs() string {
	if a.hasError {
		return "a Result"
	}
	return "a Maybe"
}

// converts says how to get from one of the types to this one.
func (a *arrow) converts() string {
	if a.hasError {
		return "toResult from Std:Convert makes a Result of a Maybe"
	}
	return "toMaybe from Std:Convert makes a Maybe of a Result"
}

const convertsError = "mapErr from Std:Result converts an error"

// explainOuter explains why a let with x <- e, where e has type ty, cannot give what it has to. c is where the types differ.
func (tc *checker) explainOuter(c *clash, this *arrow, ty types.Type, want expected, line int) error {
	outer := tc.prune(want.ty)
	other := tc.endingOf(outer)
	before := want.why.arrow
	switch {
	case c.kind == missingInstance || c.kind == infinite:
		return diag.AtLine(tc.explain(c, want, ty, nil), line)
	case other == nil && namesake(outer, this.sym):
		return errorAt(line, "%s, so this let has to give %s, but here it must be %s, which is another type with that name. '<-' only knows the %s of Std:%s, so use 'match' here",
			this.passes(), this.needs(), tc.print.Type(outer), this.sym.Name, this.sym.Name)
	case other == nil:
		return errorAt(line, "%s, so this let has to give %s, but here it must be %s. Handle the %s with 'match', or change that to %s and end with %s ...",
			this.passes(), this.needs(), tc.print.Type(outer), this.bad.Name, this.needs(), this.good.Name)
	case other.sym != this.sym && before != nil:
		return errorAt(line, "%s, but %s. Both have to be the same type. %s", this.passes(), before.passes(), before.converts())
	case other.sym != this.sym:
		into := arrow{ending: *other}
		return errorAt(line, "%s, so this let has to give %s, but here it must be %s. %s", this.passes(), this.needs(), tc.print.Type(outer), into.converts())
	}
	s := tc.print.Types(errorOf(ty), errorOf(outer), outer, c.a, c.b)
	advice := ". " + convertsError
	if hint := tc.hint(c, expected{ty: errorOf(outer)}, errorOf(ty), nil, s[3], s[4]); hint != "" {
		advice = hint
	}
	if before != nil {
		return tc.withHint(line, fmt.Sprintf("the errors of %s and %s have different types: %s and %s. A let passes one type of error on", before.text, this.text, s[1], s[0]), advice)
	}
	return tc.withHint(line, fmt.Sprintf("%s with an error of type %s, but this let must be %s", this.passes(), s[0], s[2]), advice)
}

// explainAfter explains why something after x <- e has the wrong type, or returns nil if that line is not
// the reason.
func (tc *checker) explainAfter(c *clash, a *arrow, want expected, found types.Type, line int, hint func(a, b string) string) error {
	if c.kind == missingInstance || c.kind == infinite {
		return nil
	}
	found = tc.prune(found)
	other := tc.endingOf(found)
	if other == nil {
		s := tc.print.Type(found)
		if namesake(found, a.sym) {
			return errorAt(line, "%s, so what comes after it has to give %s, but this is %s, which is another type with that name. '<-' only knows the %s of Std:%s",
				a.passes(), a.needs(), s, a.sym.Name, a.sym.Name)
		}
		advice := fmt.Sprintf("Should it be %s ...?", a.good.Name)
		if _, _, ok := types.SplitFun(found); ok {
			advice = "Is an argument missing?"
		}
		return errorAt(line, "%s, so what comes after it has to give %s too, but this is %s. %s", a.passes(), a.needs(), s, advice)
	}
	if other.sym != a.sym {
		return errorAt(line, "%s, so what comes after it has to give %s too, but this is %s. %s", a.passes(), a.needs(), tc.print.Type(found), a.converts())
	}
	if !a.hasError {
		return nil
	}
	inError := tc.attempt(errorOf(want.ty), errorOf(found))
	if inError == nil {
		return nil // the values differ
	}
	s := tc.print.Types(errorOf(want.ty), errorOf(found), inError.a, inError.b)
	advice := hint(s[2], s[3])
	if advice == "" {
		advice = ". " + convertsError
	}
	return tc.withHint(line, fmt.Sprintf("%s with an error of type %s, so what comes after it needs the same type of error, but here it is %s", a.passes(), s[0], s[1]), advice)
}
