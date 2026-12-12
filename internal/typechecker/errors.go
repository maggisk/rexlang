package typechecker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

func errorAt(line int, format string, args ...any) error {
	return &types.TypeError{Msg: fmt.Sprintf(format, args...), Line: line}
}

// atLine adds a line to an error that has none.
func atLine(err error, line int) error {
	if te, ok := err.(*types.TypeError); ok && te.Line == 0 && te.File == "" {
		te.Line = line
	}
	return err
}

// because says where an expected type comes from, to explain a mismatch.
type because struct {
	kind  becauseKind
	name  string     // of the function, field, operator or definition
	of    string     // what the name belongs to
	index int        // which argument, from 1
	whole types.Type // what a signature says in full
	left  ast.Expr   // the other side of an operator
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
	case brokenImpl:
		return c.err
	case missingInstance:
		if c.trait == numTrait {
			return errorAt(exprLine(e), "%s is not a number: Num stands for Int and Float", types.TypeToString(c.a))
		}
		return errorAt(exprLine(e), "no %s instance for type %s", c.trait, types.TypeToString(c.a))
	case infinite:
		s := types.Strings(c.a, c.b)
		return errorAt(exprLine(e), "infinite type: this code needs a type %s that is the same as %s, which contains it", s[0], s[1])
	}
	whole := want.why.whole
	if whole == nil {
		whole = want.ty
	}
	s := types.Strings(want.ty, found, whole, c.a, c.b)
	w, f := s[0], s[1]

	var msg string
	switch why := want.why; why.kind {
	case becauseSignature:
		if types.Prune(want.ty) == nil || s[0] == s[2] {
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
		msg = fmt.Sprintf("if condition must be Bool, got %s", f)
	case becauseBranches:
		msg = fmt.Sprintf("if branches have different types: %s vs %s", w, f)
	case becauseArms:
		msg = fmt.Sprintf("match arms have different types: %s vs %s", w, f)
	case becauseElements:
		msg = fmt.Sprintf("list elements must all have the same type: expected %s, got %s", w, f)
	case becauseTail:
		msg = fmt.Sprintf("the right side of (::) must be a list of what is on the left, %s, but this is %s", w, f)
	case becauseAssert:
		msg = fmt.Sprintf("assert requires Bool, got %s", f)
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
	return errorAt(exprLine(e), "%s%s", msg, tc.hint(c, want, found, e, s[3], s[4]))
}

// hint adds what may help to solve a mismatch, or "". a and b are the parts of
// the types that differ.
func (tc *checker) hint(c *clash, want expected, found types.Type, e ast.Expr, a, b string) string {
	switch c.kind {
	case tooGeneral:
		if v, ok := c.b.(*types.Var); ok && v.Rigid != "" {
			return fmt.Sprintf(".\nThe signature lets %s and %s be different types, but the code only works if they are the same type", min(a, b), max(a, b))
		}
		any := "any type"
		if slices.Contains(c.a.(*types.Var).Traits, numTrait) {
			any = "any type of number"
		}
		return fmt.Sprintf(".\nThe signature lets %s be %s, but the code only works if it is %s", a, any, b)
	case outlives:
		return fmt.Sprintf(".\nThe signature lets %s be any type, but this is also used elsewhere with one particular type", b)
	}
	if isCon(want.ty, "Float") && isCon(found, "Int") {
		if want.why.kind == becausePattern {
			return ". Write the number with a point, such as 1.0"
		}
		return intAsFloat(e)
	}
	if isCon(want.ty, "Int") && isCon(found, "Float") && want.why.left != nil {
		return intAsFloat(want.why.left)
	}
	if _, _, ok := types.SplitFun(found); ok && !isCon(want.ty, "Fun") {
		if _, app := e.(ast.App); app {
			return ". Is an argument missing?"
		}
	}
	return ""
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

func tooManyArguments(name string, fn types.Type, takes, given, line int) error {
	what := "this"
	if name != "" {
		what = "'" + name + "'"
	}
	if takes == 0 {
		return errorAt(line, "%s is not a function, so it cannot have arguments: its type is %s", what, types.TypeToString(fn))
	}
	return errorAt(line, "%s takes %s, but is given %s: its type is %s", what, plural(takes, "argument"), count(given), types.TypeToString(fn))
}

// signatureLacks reports what the body of a definition needs of the type
// variables in its signature, and shows the signature that says so.
func (tc *checker) signatureLacks(d *definition) error {
	full := d.sig.scheme
	full.Constraints = slices.Clone(full.Constraints)
	var lacks []types.Constraint
	for _, m := range tc.missing {
		c := types.Constraint{Trait: m.trait, Var: m.v.Rigid}
		full.Constraints = append(full.Constraints, c)
		lacks = append(lacks, c)
	}
	needs := make([]string, len(lacks))
	for i, c := range lacks {
		needs[i] = c.Trait + " " + c.Var
	}
	return errorAt(d.sig.line, "the body of '%s' needs %s, but its signature does not say so. Change the signature to:\n\n    %s : %s",
		d.name, joinAnd(needs), d.name, types.SchemeToString(full))
}

func notExhaustive(missing []string) error {
	more := ""
	if len(missing) > maxExamples {
		missing = missing[:maxExamples]
		more = "\n    ..."
	}
	if len(missing) == 1 && missing[0] == "_" {
		return errorAt(0, "non-exhaustive patterns: this match only handles some values. Add a catch-all arm: when _ ->")
	}
	return errorAt(0, "non-exhaustive patterns: this match has no arm for\n\n    %s%s\n\nAdd one, or a catch-all arm: when _ ->", strings.Join(missing, "\n    "), more)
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

// didYouMean suggests the known name that looks most like a wrong one, or
// returns "" if there is none.
func didYouMean(name string, known []string) string {
	best, distance := "", max(1, len(name)/3)+1 // at most a third wrong, but allow one typo in short names
	known = slices.Clone(known)
	slices.Sort(known)
	for _, k := range known {
		if d := editDistance(strings.ToLower(name), strings.ToLower(k)); d < distance && d < len(k) {
			best, distance = k, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(". Did you mean '%s'?", best)
}

// editDistance counts the letters to insert, remove, replace or swap with their
// neighbour to turn one word into another.
func editDistance(a, b string) int {
	rows := make([][]int, len(a)+1)
	for i := range rows {
		rows[i] = make([]int, len(b)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			replace := rows[i-1][j-1]
			if a[i-1] != b[j-1] {
				replace++
			}
			rows[i][j] = min(replace, rows[i-1][j]+1, rows[i][j-1]+1)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(a)][len(b)]
}
