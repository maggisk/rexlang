package parser

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
)

// marked returns the message of a mistake and the text that it is about, both only as far as one line.
func marked(t *testing.T, source string, err error) (msg, text string) {
	t.Helper()
	d := diag.Diagnostic{}
	var parseErr *ParseError
	var lexErr *lexer.LexError
	switch {
	case errors.As(err, &parseErr):
		d.Msg, d.Line, d.At = parseErr.Msg, parseErr.Line, parseErr.At
	case errors.As(err, &lexErr):
		d.Msg, d.Line = lexErr.Msg, lexErr.Line
		d.At = diag.Span{Line: int32(d.Line), Col: int32(lexErr.Col), EndLine: int32(d.Line), EndCol: int32(lexErr.Col) + 1}
	default:
		t.Fatalf("%q gives %v", source, err)
	}
	d.Source = strings.Split(source, "\n")[d.Line-1]
	from, to := d.Marked()
	return d.Msg, string([]rune(d.Source)[from:to])
}

// What is missing at the end of a definition is reported there, and not in the next definition.
func TestMessages(t *testing.T) {
	const next = "\n\ng = 1\n"
	for _, tt := range []struct{ source, marks, msg string }{
		{"f = [1, 2" + next, "2", "there should be a ']' after this"},
		{"f = [1, 2", "2", "there should be a ']' after this"},
		{"f = (1, 2" + next, "2", "there should be a ')' after this"},
		{"f x =\n    if x then 1" + next, "1", "there should be an 'else' after this"},
		{"f x =\n    let y = x + 1\n    in" + next, "in", "something is missing after this"},
		{"f x = x +" + next, "+", "something is missing after this"},
		{"f x = x." + next, ".", "there should be a name after this"},
		{"f x = \\y x" + next, "x", "there should be a '->' after this"},
		{"f x = match x" + next, "x", "there should be a 'when' after this"},
		{"f : Int ->\nf x = x\n", "->", "there should be a type after this"},
		{"f : Int ->\n\nexport\ng = 1\n", "->", "there should be a type after this"},
		{"import Std:List" + next, "List", "write which names to import, as in 'import Std:List (map, filter)', or a name for the module: 'import Std:List as List'"},
		{"import Lib.Text" + next, "Text", "write which names to import, as in 'import Lib.Text (someName)', or a name for the module: 'import Lib.Text as Text'"},
		{"import Std:List map" + next, "map", "the names to import stand in parentheses: 'import Std:List (map)'"},

		{"f x = x = 1" + next, "=", "unexpected '='. To compare two values, write '=='"},
		{"f x = = 1" + next, "=", "unexpected '='"},
		{"f x = )" + next, ")", "unexpected ')'"},
		{"f x = x)" + next, ")", "unexpected ')'"},
		{"f x = (x]" + next, "]", "expected ')', got ']'"},
		{"f x = (x y = 1)" + next, "=", "expected ')', got '='"},
		{"f x = \"a\" \"b\" = 2" + next, "=", "unexpected '='. To compare two values, write '=='"},
		{"f x = x // the same" + next, "/", "unexpected '/'. A comment starts with '--'"},
		{"f x = x /* the same */" + next, "*", "unexpected '*'"},
		{"f x = x;" + next, ";", "unexpected ';'. A line needs nothing at its end"},
		{"f x = !x" + next, "!", "unexpected '!'. The opposite of a Bool is 'not x', and '!=' compares"},
		{"f x = x & x" + next, "&", "unexpected '&'. Two conditions are joined with '&&'"},
		{"f x = 'a'" + next, "'", "unexpected '''. Text stands in double quotes: \"...\""},
		{"f x = x ? 1 : 2" + next, "?", "unexpected '?'"},
		{"f x = 0x" + next, "x", "no digits after 0x prefix"},

		{"f x =\n    match x\n        1 -> 2" + next, "->", "expected 'when', got '->'. Every arm of a match starts with it: when ... -> ..."},
		{"f x =\n    case x of\n        1 -> 2" + next, "->", "unexpected '->'. An arm starts with 'when', in a 'match', and a function with '\\'"},
		{"f x =\n    match x\n        when 1 =>\n            2" + next, "=>", "expected '->', got '=>'"},
		{"f x = if x == 1 { 2 } else { 3 }" + next, "}", "expected '|', got '}'. Braces are for records, as in { person | name = \"Ann\" }"},
		{"f x = { a = 1 }" + next, "=", "expected '|', got '='. A new record starts with the name of its type: Name { a = ... }"},
		{"f x = Choose { q | x = 1 }" + next, "|", "expected '=', got '|'. A changed record needs parentheses to be an argument: Choose ({ q | ... })"},

		{"F x = 1" + next, "F", "the name of a value starts with a lowercase letter, got 'F'"},
		{"type T = a | B" + next, "a", "a constructor starts with an uppercase letter, got 'a'"},
		{"type T = A | b Int" + next, "b", "a constructor starts with an uppercase letter, got 'b'"},
		{"type T = { x : Int, y }" + next, "}", "expected ':', got '}'"},
		{"type T = { x : Int, X : Int }" + next, "X", "a field starts with a lowercase letter, got 'X'"},
		{"x = 1 y = 2" + next, "=", "unexpected '='. To compare two values, write '=='"},
		{"import Std:List as L type T = A" + next, "type", "'type' starts something new, so it has to be the first thing in its line"},
	} {
		_, err := Parse(tt.source)
		if err == nil {
			t.Errorf("%q: no error", tt.source)
			continue
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			t.Errorf("%q: several errors: %v", tt.source, joined.Unwrap())
			continue
		}
		if msg, text := marked(t, tt.source, err); msg != tt.msg || text != tt.marks {
			t.Errorf("%q\n     marks %q, %s\nwant marks %q, %s", tt.source, text, msg, tt.marks, tt.msg)
		}
	}
}

// What stands in braces can start in the first column, like a declaration.
func TestBracesInTheFirstColumn(t *testing.T) {
	for _, source := range []string{
		"type P = {\nx : Int\ny : Int\n}\n\nf : P -> Int\nf p = p.x\n",
		"p = P {\nx = 1,\ny = Q {\nz = 2\n}\n}\n\ng = 1\n",
	} {
		if exprs, err := Parse(source); err != nil || len(exprs) < 2 {
			t.Errorf("%q: %d declarations, %v", source, len(exprs), err)
		}
	}
	_, err := Parse("p = P {\nx = 1,\ny = )\n}\n\ng = )\n")
	if joined, ok := err.(interface{ Unwrap() []error }); !ok || len(joined.Unwrap()) < 2 {
		t.Errorf("got %v", err)
	}
}

// Every declaration with a mistake is reported, and what is between them is not.
func TestSeveralMistakes(t *testing.T) {
	_, err := Parse("a = [1\n\nb = 2\n\nc : Int -> \nc x = )\n\ntype T = t\n\nexport\nd = (1\n")
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		t.Fatal(err)
	}
	var lines []int
	for _, e := range joined.Unwrap() {
		lines = append(lines, e.(*ParseError).Line)
	}
	if !slices.Equal(lines, []int{1, 5, 6, 8, 11}) {
		t.Errorf("got %v: %v", lines, joined.Unwrap())
	}
}
