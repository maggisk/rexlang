package parser

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// patternOf returns the first pattern of a match.
func patternOf(code string) (ast.Pattern, error) {
	decls, err := Parse("f x =\n    match x\n        when " + code + " ->\n            1\n")
	if err != nil {
		return nil, err
	}
	return decls[0].(ast.Let).Body.(ast.Fun).Body.(ast.Match).Arms[0].Pat, nil
}

func TestNegativeNumbersInPatterns(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"-1", "-1"},
		{"-1.5", "-1.5"},
		{"-1e3", "-1000.0"},
		{"-0x1F", "-31"},
		{"-1_000", "-1000"},
		{"-9223372036854775808", "-9223372036854775808"},
		{"-9_223_372_036_854_775_808", "-9223372036854775808"},
		{"(-1)", "-1"},
		{"(-1, -2.5, x)", "(-1, -2.5, x)"},
		{"[-1]", "[-1]"},
		{"[-1, -2 | rest]", "[-1, -2|rest]"},
		{"[-1 | rest]", "[-1|rest]"},
		{"Just (-1)", "Just (-1)"},
		{"Just (Just (-1))", "Just (Just (-1))"},
		{"Pair (-1) [-1]", "Pair (-1) [-1]"},
		{"T { a = -1, b = [-2], c = Just (-3) }", "T { a = -1, b = [-2], c = Just (-3) }"},
	} {
		pat, err := patternOf(tt.code)
		if err != nil {
			t.Errorf("%s: %v", tt.code, err)
		} else if got := ast.PatternText(pat); got != tt.want {
			t.Errorf("%s is %s, want %s", tt.code, got, tt.want)
		}
	}
	pat, err := patternOf("-0.0")
	if err != nil {
		t.Fatal(err)
	}
	if !math.Signbit(pat.(ast.PFloat).Value) {
		t.Errorf("-0.0 is %v, %v", pat, err)
	}
	// The whole pattern is where the number is with its sign
	if at := spanOf(pat); at.Col != 14 || at.EndCol != 18 {
		t.Errorf("-0.0 is at %v", at)
	}
}

func TestMistakesInPatterns(t *testing.T) {
	const list = "a list is taken apart with "
	for _, tt := range []struct{ code, want string }{
		{"Just -1", "3:19 a negative number needs parentheses here: Just (-1)"},
		{"Just -1.5", "a negative number needs parentheses here: Just (-1.5)"},
		{"Pair -1 -2", "3:19 a negative number needs parentheses here: Pair (-1) (-2)"},
		{"Pair a -2", "3:21 a negative number needs parentheses here: Pair a (-2)"},
		{"A.Pair -1 b", "a negative number needs parentheses here: A.Pair (-1) b"},
		{"(Just -1, x)", "a negative number needs parentheses here: Just (-1)"},
		{"[Just -1]", "a negative number needs parentheses here: Just (-1)"},
		{"T { a = Just -1 }", "a negative number needs parentheses here: Just (-1)"},
		{"- 1", "3:14 a negative number has no space after the '-': -1"},
		{"Just Just -1", "3:24 a negative number needs parentheses here: (-1). If it belongs to Just, write (Just (-1))"},
		{"Pair Nothing -1", "a negative number needs parentheses here: (-1). If it belongs to Nothing, write (Nothing (-1))"},
		{"Pair -1 Just -2", "3:19 a negative number needs parentheses here: (-1)"},
		{"Just Just Task { a = 1 }", "3:24 a record needs parentheses here: (Task { a = 1 }). If it belongs to Just, write (Just (Task { a = 1 }))"},
		{"[a | b :: c]", list + "[a, b | c], not with '::'"},
		{"[a, b | c :: d :: e]", list + "[a, b, c, d | e], not with '::'"},
		{"[a | b :: []]", list + "[a, b], not with '::'"},
		{"Just - 1", "a negative number has no space after the '-': -1"},
		{"(- 1.5, x)", "a negative number has no space after the '-': -1.5"},
		{"-x", "3:14 in a pattern, '-' can only stand directly before a number, such as -1"},
		{"-(1)", "in a pattern, '-' can only stand directly before a number"},
		{"--1", "there should be a '->' after this"}, // a comment
		{"-Just", "in a pattern, '-' can only stand directly before a number"},
		{"x - 1", "expected '->', got '-'"},
		{"1 -1", "expected '->', got '-'"},

		{"h :: t", "3:16 " + list + "[h | t], not with '::'"},
		{"first :: _", list + "[first | _]"},
		{"a :: b :: rest", list + "[a, b | rest]"},
		{"a :: b :: []", list + "[a, b]"},
		{"a :: [b, c]", list + "[a, b, c]"},
		{"a :: [b | c]", list + "[a, b | c]"},
		{"1 :: -2 :: t", list + "[1, -2 | t]"},
		{"Just x :: t", list + "[(Just x) | t]"},
		{"(a, b) :: t", list + "[(a, b) | t]"},
		{"Task { done = true } :: t", list + "[(Task { done = true }) | t]"},
		{"Just (h :: t)", list + "[h | t]"},
		{"(h :: t, x)", list + "[h | t]"},
		{"T { a = h :: t }", list + "[h | t]"},
		{"[h :: t]", list + "[h | t]"},
		{"h ::", list + "[first | rest], not with '::'"},
		{"Task { name = firstName, address = Address { city = thatCity } } :: more", list + "[first | rest]"},

		{"Just Task { done = true }", "3:19 a record needs parentheses here: Just (Task { done = true })"},
		{"Both Task { a = 1 } B.Task { a = -1 }", "a record needs parentheses here: Both (Task { a = 1 }) (B.Task { a = -1 })"},
		{"Both x Task { a = 1 } y", "a record needs parentheses here: Both x (Task { a = 1 }) y"},
		{"Just Task { done = }", "a record needs parentheses here: Just (Task { ... })"},
		{"(Just Task { done = true }, x)", "a record needs parentheses here: Just (Task { done = true })"},
		{"Just Task { name = aLongName, address = Address { city = thatCity } }", "a record needs parentheses here: Just (Task { ... })"},
		{"[Task { done = true } | rest]", "3:15 in a list, a record needs parentheses: (Task { done = true })"},
		{"[x, Just n | rest]", "3:18 in a list, a pattern with arguments needs parentheses: (Just n)"},
		{"[x | Just n]", "3:14 in a list, '|' stands before the rest of it. Alternatives need parentheses there"},
		{"[(Just n) | Ok n]", "Alternatives need parentheses there: [(Just n | Ok n)]"},
		{"[a, Red | Green | Blue]", "Alternatives need parentheses there: [a, (Red | Green | Blue)]"},
		{"[1 | 2, 3]", "3:14 in a list, '|' stands before the rest of it. Alternatives need parentheses there"},
		{"Red || Green", "3:18 alternatives have one '|' between them: Red | Green"},
		{"Red | Green || Blue", "alternatives have one '|' between them: Red | Green | Blue"},
		{"Red || ", "alternatives have one '|' between them"},
		{"1, 2, 3", "3:15 alternatives have '|' between them: 1 | 2 | 3. A pattern for a tuple needs parentheses"},
		{"Red |", "->"},
	} {
		_, err := patternOf(tt.code)
		if e := (*ParseError)(nil); !errors.As(err, &e) {
			t.Errorf("%s: %v", tt.code, err)
		} else if got := fmt.Sprintf("%d:%d %s", e.Line, e.Col+1, e.Msg); !strings.Contains(got, tt.want) {
			t.Errorf("%s\ngives %s\nwant  %s", tt.code, got, tt.want)
		}
	}
	// Only a pattern can have the smallest Int, which has no positive counterpart
	for _, code := range []string{"x = -9223372036854775808", "x = 9223372036854775808", "x = 5 -9223372036854775808"} {
		if _, err := Parse(code); err == nil || !strings.Contains(err.Error(), "invalid integer literal: 9223372036854775808") {
			t.Errorf("%s: %v", code, err)
		}
	}
	if _, err := patternOf("- 9223372036854775808"); err == nil {
		t.Error("no error for a space before the smallest Int")
	}
}

// Errors inside of "${...}" stand where the mistake is, and not where the braces begin.
func TestPlacesOfErrorsInStrings(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"f x = \"abc ${1 + -9223372036854775808}\"", "1:19 invalid integer literal: 9223372036854775808"},
		{"f x = \"abc ${(x }\"", "there should be a ')' after this"},
		{"f x = \"abc ${x )}\"", "1:16 unexpected ')': \"${...}\" takes a single expression"},
		{"f x = \"abc ${g [x )}\"", "1:19 expected ']', got ')'"},
		{"f x = \"\"\"\n  abc ${g [x )}\"\"\"", "2:14 expected ']', got ')'"},
	} {
		_, err := Parse(tt.code)
		var wrong *ParseError
		if !errors.As(err, &wrong) {
			t.Errorf("%s: %v", tt.code, err)
			continue
		}
		if got := fmt.Sprintf("%d:%d %s", wrong.Line, wrong.Col+1, wrong.Msg); !strings.Contains(got, tt.want) {
			t.Errorf("%s\ngives %s\nwant  %s", tt.code, got, tt.want)
		}
	}
}
