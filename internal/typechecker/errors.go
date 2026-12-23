package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

func errorAt(line int, format string, args ...any) error {
	return diag.Errorf("Type error", line, format, args...)
}

// because says where an expected type comes from, to explain a mismatch.
type because struct {
	kind  becauseKind
	name  string     // of the function, field, operator or definition
	of    string     // what the name belongs to, or the file that declares it with platform
	index int        // which argument, from 1
	whole types.Type // what a signature says in full
	left  ast.Expr   // the other side of an operator
	arrow *arrow     // the line before it
}

type becauseKind int

const (
	becauseNothing   becauseKind = iota
	becauseSignature             // the signature of name
	becauseMethod                // the type of the method name in a trait, for the impl of
	becauseRecursive             // the type of name where it uses itself
	becauseArgument              // argument index of the function name
	becauseReturned              // the result of a function that is argument index of name
	becauseField                 // the field name of the record of
	becauseCondition
	becauseBranches
	becauseArms
	becauseElements
	becauseTail
	becauseAssert
	becauseOperand    // either side of the operator name
	becauseArithmetic // the left side of the arithmetic operator name
	becauseCompared   // the left side of the comparison name
	becausePattern
	becauseTemplate
	becauseArrow // a line x <- e before it. For what that does not say, it has the reason in it
)

// inside is the reason for the type of a part, such as an element of a list.
func (b because) inside() because {
	switch b.kind {
	case becauseSignature, becauseMethod:
		return b
	case becauseElements, becauseTail:
		return because{kind: becauseElements}
	}
	return because{}
}

// result is the reason for the type of the body of a lambda.
func (b because) result() because {
	switch b.kind {
	case becauseSignature, becauseMethod:
		return b
	case becauseArgument:
		b.kind = becauseReturned
		return b
	}
	return because{}
}

// explain turns a clash into an error: an expression e (or nil) was expected to
// have one type, but has another.
func (tc *checker) explain(c *clash, want expected, found types.Type, e ast.Expr) error {
	switch c.kind {
	case missingInstance:
		line, at := tc.askedAt(c.trait, c.of)
		if line == 0 {
			line, at = ast.LineOf(e), ast.PlaceOf(e)
		}
		return diag.At(tc.lacksInstance(c.trait, c.a, line), line, at)
	case infinite:
		s := tc.print.Types(c.a, c.b)
		return diag.At(errorAt(0, "infinite type: this code needs a type %s that is the same as %s, which contains it", s[0], s[1]), ast.LineOf(e), ast.PlaceOf(e))
	}
	if a := want.why.arrow; a != nil {
		err := tc.explainAfter(c, a, want, found, ast.LineOf(e), func(a, b string) string { return tc.hint(c, want, found, e, a, b) })
		if err != nil {
			return err
		}
		want.why = a.outer
	}
	whole := want.why.whole
	if whole == nil {
		whole = want.ty
	}
	s := tc.print.Types(want.ty, found, whole, c.a, c.b)
	w, f := s[0], s[1]

	var msg string
	switch why := want.why; why.kind {
	case becauseSignature:
		if why.of != "" && s[0] == s[2] {
			msg = fmt.Sprintf("%s declares '%s' as %s, but this is %s", why.of, why.name, w, f)
		} else if why.of != "" {
			msg = fmt.Sprintf("%s declares '%s' as %s, so this must be %s, but it is %s", why.of, why.name, s[2], w, f)
		} else if s[0] == s[2] {
			msg = fmt.Sprintf("type annotation mismatch for '%s': declared %s but inferred %s", why.name, w, f)
		} else {
			msg = fmt.Sprintf("type annotation mismatch for '%s': declared %s, so this must be %s, but it is %s", why.name, s[2], w, f)
		}
	case becauseMethod:
		msg = fmt.Sprintf("in %s, method '%s': its type there is %s, so this must be %s, but it is %s", why.of, why.name, s[2], w, f)
	case becauseRecursive:
		msg = fmt.Sprintf("'%s' uses itself as %s, but its definition is %s", why.name, w, f)
	case becauseArgument:
		if why.name == "" {
			msg = fmt.Sprintf("this argument must be %s, but it is %s", w, f)
		} else {
			msg = fmt.Sprintf("argument %d of '%s' must be %s, but this is %s", why.index, why.name, w, f)
		}
	case becauseReturned:
		what := "this function"
		if why.name != "" {
			what = fmt.Sprintf("the function that is argument %d of '%s'", why.index, why.name)
		}
		msg = fmt.Sprintf("%s must return %s, but this is %s", what, w, f)
	case becauseField:
		msg = fmt.Sprintf("field '%s' of %s must be %s, but this is %s", why.name, why.of, w, f)
	case becauseCondition:
		msg = fmt.Sprintf("if condition must be %s, got %s", w, f)
	case becauseBranches:
		msg = fmt.Sprintf("if branches have different types: %s vs %s", w, f)
	case becauseArms:
		msg = fmt.Sprintf("match arms have different types: %s vs %s", w, f)
	case becauseElements:
		msg = fmt.Sprintf("list elements must all have the same type: expected %s, got %s", w, f)
	case becauseTail:
		msg = fmt.Sprintf("the right side of (::) must be a list of what is on the left, %s, but this is %s", w, f)
	case becauseAssert:
		msg = fmt.Sprintf("assert requires %s, got %s", w, f)
	case becauseOperand:
		msg = fmt.Sprintf("(%s) requires %s, got %s", why.name, w, f)
	case becauseArithmetic:
		msg = fmt.Sprintf("(%s) needs the same type on both sides, but the left side is %s and the right side is %s", why.name, w, f)
	case becauseCompared:
		msg = fmt.Sprintf("(%s) needs the same type on both sides, but the left side is %s and the right side is %s", why.name, w, f)
	case becausePattern:
		msg = fmt.Sprintf("pattern type mismatch: the value is %s, but the pattern matches %s", w, f)
	case becauseTemplate:
		msg = fmt.Sprintf("the values in a %s`...` template must all be %s, but this is %s", why.name, w, f)
	default:
		msg = fmt.Sprintf("type mismatch: expected %s, got %s", w, f)
	}
	return diag.At(tc.withHint(ast.LineOf(e), msg, tc.hint(c, want, found, e, s[3], s[4])), ast.LineOf(e), ast.PlaceOf(e))
}

// withHint returns an error that can have its cause somewhere else in the module. Then
// other advice takes the place of the hint, see advice.go.
func (tc *checker) withHint(line int, msg, hint string) error {
	tc.explained = diag.Errorf("Type error", line, "%s%s", msg, hint)
	tc.hinted = hint
	return tc.explained
}

// hint adds what may help to solve a mismatch, or "". a and b are the parts of
// the types that differ.
func (tc *checker) hint(c *clash, want expected, found types.Type, e ast.Expr, a, b string) string {
	if isCon(c.a, symbol.Never) || isCon(c.b, symbol.Never) {
		return ".\nNothing in the module says what _ is, and a module does not depend on its tests. Say it in a signature"
	}
	switch c.kind {
	case tooGeneral:
		if advice := tc.sharesWith(want.why, c.a, a); advice != "" {
			return advice
		}
		says := tc.whoLets(c.a)
		if v, ok := c.b.(*types.Var); ok && v.Rigid != "" {
			if says != tc.whoLets(v) {
				return fmt.Sprintf(".\nThe signatures let %s and %s be different types, but the code only works if they are the same type", min(a, b), max(a, b))
			}
			return fmt.Sprintf(".\n%s lets %s and %s be different types, but the code only works if they are the same type", says, min(a, b), max(a, b))
		}
		what := "any type"
		if slices.Contains(c.a.(*types.Var).Traits, symbol.Num) {
			what = "any type of number"
		}
		return fmt.Sprintf(".\n%s lets %s be %s, but the code only works if it is %s", says, a, what, b)
	case outlives:
		if advice := tc.sharesWith(want.why, c.b, b); advice != "" {
			return advice
		}
		return fmt.Sprintf(".\n%s lets %s be any type, but this is also used elsewhere with one particular type", tc.whoLets(c.b), b)
	}
	if isCon(want.ty, symbol.Float) && isCon(found, symbol.Int) {
		if want.why.kind == becausePattern {
			return ". Write the number with a point, such as 1.0"
		}
		return intAsFloat(e)
	}
	if isCon(want.ty, symbol.Int) && isCon(found, symbol.Float) && want.why.left != nil {
		return intAsFloat(want.why.left)
	}
	if _, _, ok := types.SplitFun(found); ok && !isCon(want.ty, symbol.Fun) {
		if _, app := e.(ast.App); app {
			return ". Is an argument missing?"
		}
	}
	return ""
}

// sharesWith returns the advice for an argument of a local function if its signature shares a type variable with one
// around it, or "". The variable is called name in the message.
func (tc *checker) sharesWith(why because, v types.Type, name string) string {
	if why.kind != becauseArgument || !slices.Contains(tc.shares, shared{v.(*types.Var), why.name}) {
		return ""
	}
	return fmt.Sprintf(".\nThe signature of '%s' has the type variable %s of a signature around it, so it means the same type there. With another name, it stands for any type", why.name, name)
}

// whoLets returns what says that a type variable can be any type: the signature here, by name if there are others
// around it.
func (tc *checker) whoLets(v types.Type) string {
	var of *definition
	several := false
	for _, around := range tc.around {
		if around.of != tc.around[0].of {
			several = true
		}
		if around.is == v {
			of = around.of
			several = several || slices.ContainsFunc(tc.shares, func(s shared) bool { return s.is == v })
		}
	}
	says, declared := "The signature", tc.onlyDeclared
	if of != nil {
		declared = of.sig.onlyDeclared
	}
	if declared {
		says = "The declaration"
	}
	if of == nil || !several {
		return says
	}
	return fmt.Sprintf("%s of '%s'", says, of.label())
}

// withoutNever replaces what nothing decides in a finished type.
func withoutNever(ty types.Type, by func() types.Type) types.Type {
	con, ok := ty.(types.TCon)
	if !ok {
		return ty
	}
	if con.Sym == symbol.Never {
		return by()
	}
	args := make([]types.Type, len(con.Args))
	for i, arg := range con.Args {
		args[i] = withoutNever(arg, by)
	}
	return types.TCon{Sym: con.Sym, Args: args}
}

// intAsFloat says how to get a Float where there is an Int.
func intAsFloat(e ast.Expr) string {
	minus := ""
	if negated, ok := e.(ast.UnaryMinus); ok {
		minus, e = "-", negated.Expr
	}
	if lit, ok := e.(ast.IntLit); ok {
		return fmt.Sprintf(". Write %s%d.0 for a Float", minus, lit.Value)
	}
	return ". Use toFloat from Std:Math to turn the Int into a Float"
}

func (tc *checker) tooManyArguments(name string, fn types.Type, takes, given, line int) error {
	what := "this"
	if name != "" {
		what = "'" + name + "'"
	}
	if takes == 0 {
		return errorAt(line, "%s is not a function, so it cannot have arguments: its type is %s", what, tc.print.Type(fn))
	}
	return errorAt(line, "%s takes %s, but is given %s: its type is %s", what, plural(takes, "argument"), count(given), tc.print.Type(fn))
}

func notExhaustive(missing []string, code *types.Code) error {
	more := ""
	if len(missing) > maxExamples {
		missing = missing[:maxExamples]
		more = "\n    ..."
	}
	advice := "\n\nAdd one, or a catch-all arm: when _ ->"
	if imports := code.Imports("Add one and import what it needs"); imports != "" {
		advice = imports + "\n\nOr add a catch-all arm: when _ ->"
	}
	if nameless := code.Nameless(); len(nameless) > 0 {
		names := make([]string, len(nameless))
		for i, s := range nameless {
			names[i] = s.Name
		}
		advice = fmt.Sprintf("\n\nThere is no way to import %s here, so it needs a catch-all arm: when _ ->", joinAnd(names))
	}
	return errorAt(0, "non-exhaustive patterns: this match has no arm for\n\n    %s%s%s", strings.Join(missing, "\n    "), more, advice)
}

// ---------------------------------------------------------------------------
// Words
// ---------------------------------------------------------------------------

func count(n int) string {
	words := []string{"none", "1", "2", "3"}
	if n < len(words) {
		return words[n]
	}
	return fmt.Sprint(n)
}

// joinAnd joins words the way a sentence does: a, b and c.
func joinAnd(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	last := len(words) - 1
	return strings.Join(words[:last], ", ") + " and " + words[last]
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if n == 0 {
		return "no " + noun + "s"
	}
	return count(n) + " " + noun + "s"
}
