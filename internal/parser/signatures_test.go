package parser

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// signaturesIn returns the names of the local definitions in code that have a signature, with the line of it, in the order of
// the source.
func signaturesIn(t *testing.T, code string) []string {
	t.Helper()
	decls, err := Parse(code)
	if err != nil {
		t.Fatalf("%v\n%s", err, code)
	}
	source := strings.Split(code, "\n")
	var found []string
	add := func(name string, line int, s *ast.TypeAnnotation) {
		if s == nil {
			return
		}
		if s.Name != name || s.Line >= line {
			t.Errorf("the signature of %s is that of %s in line %d, and the definition is in line %d\n%s", name, s.Name, s.Line, line, code)
		}
		found = append(found, strings.TrimSpace(source[s.Line-1]))
	}
	for _, d := range decls {
		ast.Walk(d, func(e ast.Expr) bool {
			switch e := e.(type) {
			case ast.Let:
				add(e.Name, int(e.NameAt.Line), e.Signature)
			case ast.LetRec:
				for _, b := range e.Bindings {
					add(b.Name, int(b.NameAt.Line), b.Signature)
				}
			}
			return true
		})
	}
	return found
}

// checkError compares an error with a line and a text.
func checkError(t *testing.T, name, code string, err error, line int, want string) {
	t.Helper()
	var at *ParseError
	if !errors.As(err, &at) {
		t.Errorf("%s: got %v\n%s", name, err, code)
	} else if at.Line != line || at.Msg != want {
		t.Errorf("%s:\ngot  line %d: %s\nwant line %d: %s", name, at.Line, at.Msg, line, want)
	}
}

func TestLocalSignatures(t *testing.T) {
	for _, tt := range []struct {
		name, code string
		want       []string
	}{
		{"function and constant", "f =\n    let\n        double : Int -> Int\n        double n = n * 2\n        names : [String]\n        names = []\n    in 1",
			[]string{"double : Int -> Int", "names : [String]"}},
		{"with other lines around it", "f =\n    let\n        g 1\n        x : Int\n        x = 1\n        g 2\n        y <- h\n        z = 1\n    in 1", []string{"x : Int"}},
		{"a comment and an empty line in between", "f =\n    let\n        x : Int\n        -- one\n\n        x = 1\n    in 1", []string{"x : Int"}},
		{"without spaces", "f =\n    let\n        x:Int\n        x=1\n    in 1", []string{"x:Int"}},
		{"a value below its name", "f =\n    let\n        x : Int\n        x =\n            1\n    in 1", []string{"x : Int"}},
		{"with a constraint", "f =\n    let\n        g : Show a => a -> String\n        g = show\n    in 1", []string{"g : Show a => a -> String"}},
		{"with several constraints", "f =\n    let\n        g : (Show a, Eq b) => a -> b -> String\n        g x _ = show x\n    in 1", []string{"g : (Show a, Eq b) => a -> b -> String"}},
		{"a type that takes no arguments before a definition", "f =\n    let\n        x : Color\n        x = Red\n    in 1", []string{"x : Color"}},
		{"in a let in a line of a let", "f =\n    let\n        x : Int\n        x =\n            let\n                y : Int\n                y = 1\n            in y\n    in x",
			[]string{"x : Int", "y : Int"}},
		{"let rec", "f =\n    let rec\n        go : Int -> Int\n        go n = go n\n    in 1", []string{"go : Int -> Int"}},
		{"rec below let", "f =\n    let\n        rec\n            go : Int -> Int\n            go n = go n\n    in 1", []string{"go : Int -> Int"}},
		{"and", "f =\n    let rec\n        a : Int -> Int\n        a n = b n\n    and\n        b : Int -> Int\n        b n = a n\n    in 1", []string{"a : Int -> Int", "b : Int -> Int"}},
		{"and in the column of the definitions", "f =\n    let rec\n        a : Int -> Int\n        a n = b n\n        and\n        b : Int -> Int\n        b n = a n\n    in 1",
			[]string{"a : Int -> Int", "b : Int -> Int"}},
		{"and without a signature", "f =\n    let rec\n        a : Int -> Int\n        a n = b n\n    and b n = a n\n    in 1", []string{"a : Int -> Int"}},
		{"only after and", "f =\n    let rec a n = b n\n    and\n        b : Int -> Int\n        b n = a n\n    in 1", []string{"b : Int -> Int"}},
		{"only after and, with another definition below", "f =\n    let rec a y = c y 1\n    and\n        b : Int -> Int\n        b y = y\n    and c y z = g\n        (b y)\n        z\n    in 1", []string{"b : Int -> Int"}},
		{"only after and, with a negative number below", "f =\n    let rec a y = c y 1\n    and\n        b : Int -> Int\n        b y = y\n    and c y z = y\n        -1\n    in 1", []string{"b : Int -> Int"}},
		{"let rec in a test", "test \"t\" =\n    let rec\n        go : Int -> Int\n        go n = go n\n    assert go 1 == 1", []string{"go : Int -> Int"}},
		{"a let in a test", "test \"t\" =\n    let\n        x : Int\n        x = 1\n    in assert x == 1", []string{"x : Int"}},
		{"let rec at the top level", "let rec\n    go : Int -> Int\n    go n = go n\n", []string{"go : Int -> Int"}},
		{"the same column as let", "f = let\n     x : Int\n     x = 1\n    in x", []string{"x : Int"}},
		{"in a lambda", "f = map \\x ->\n    let\n        y : Int\n        y = x\n    in y", []string{"y : Int"}},
	} {
		if got := signaturesIn(t, tt.code); !slices.Equal(got, tt.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

func TestMistakesInLocalSignatures(t *testing.T) {
	const (
		onlyNames = "only a name can have a signature"
		both      = "a signature has a line of its own, right above the definition: both go below the "
		equals    = "a signature has a line of its own: write 'x : ...', and 'x = ...' in the next line, in the same column"
		noDef     = "there is a signature for 'x', but no definition right below it"
		right     = "the lines of a let have to be further to the right than the 'let'"
		empty     = "this let is empty: write a definition after it, or something to do"
		inTest    = "a signature in a test stands in a let that has an 'in', below the 'let' and right above the definition"
	)
	defines := func(what string) string {
		return "there is a signature for 'x', but the next line " + what + ". A signature stands right above the definition of its name"
	}
	lines := func(lines ...string) string {
		return "f =\n    let\n        " + strings.Join(lines, "\n        ") + "\n    in 1"
	}
	for _, tt := range []struct {
		name, code string
		line       int
		want       string
	}{
		{"nothing below", lines("a = 1", "x : Int"), 4, noDef},
		{"nothing at all", "f =\n    let\n        x : Int\n", 3, noDef},
		{"only a call below", lines("x : Int", "g 1"), 3, noDef},
		{"a call of the name below", lines("x : Int", "x 1"), 3, noDef},
		{"a definition further below", lines("x : Int", "g 1", "x = 1"), 3, noDef},
		{"an inner let below", lines("x : Int", "let x = 1 in g x"), 3, noDef},
		{"another name", lines("x : Int", "y = 1"), 3, defines("defines 'y'")},
		{"another function", lines("x : Int", "y a b = 1"), 3, defines("defines 'y'")},
		{"the signature of another name", lines("x : Int", "y : Int", "x = 1", "y = 2"), 3, defines("is the signature of 'y'")},
		{"twice", lines("x : Int", "x : Int", "x = 1"), 4, "'x' has two signatures"},
		{"a pattern below", lines("x : Int", "(x, y) = g"), 3, onlyNames + ", not a pattern"},
		{"a record below", lines("x : Int", "Task { x = x } = g"), 3, onlyNames + ", not a pattern"},
		{"an arrow below", lines("x : Int", "x <- g"), 3, "only a definition with '=' can have a signature, not a line with '<-'"},
		{"an arrow with a pattern below", lines("x : Int", "(x, y) <- g"), 3, "only a definition with '=' can have a signature, not a line with '<-'"},
		{"for a pattern", lines("(x, y) : (Int, Int)", "(x, y) = g"), 3, onlyNames + ", not a pattern"},
		{"for a list", lines("[x] : [Int]", "(x, y) = g"), 3, onlyNames + ", not a pattern"},
		{"for a record", lines("Task { x = x } : Task", "Task { x = x } = g"), 3, onlyNames + ", not a pattern"},
		{"for a constructor", lines("X : Int", "x = 1"), 3, onlyNames + ", not a pattern"},
		{"for a number", lines("1 : Int", "x = 1"), 3, onlyNames + ", not a pattern"},
		{"for nothing", lines("_ : Int", "_ = 1"), 3, onlyNames + ", and _ is none"},
		{"with parameters", lines("x a : Int -> Int", "x a = 1"), 3, onlyNames + ". Its parameters come in the definition below: write 'x : ...'"},
		{"with a value", lines("x : Int = 1"), 3, equals},
		{"with a value in the next line", lines("x : Int", "    = 1"), 4, equals},
		{"with parameters and a value", lines("x a : Int = 1"), 3, onlyNames + ". Its parameters come in the definition below: write 'x : ...'"},
		{"with an arrow", lines("x : Int <- g"), 3, "only a definition with '=' can have a signature, not a line with '<-'"},
		{"with more", lines("x : Int )"), 3, "this does not belong to the type in the signature of 'x'"},
		{"further to the right", lines("x : Int", "  x = 1"), 4, "the definition of 'x' has to start in the same column as its signature"},
		{"without a type", lines("x :", "x = 1"), 3, "the type in the signature of 'x' ends too early: what belongs to it is further to the right than the 'x'"},
		{"without a type at the end", "f =\n    let\n        x :\n    in x", 3, "the type in the signature of 'x' ends too early: what belongs to it is further to the right than the 'x'"},
		{"with half a type", lines("x : Int ->", "x = 1"), 3, "the type in the signature of 'x' ends too early: what belongs to it is further to the right than the 'x'"},
		{"not as far to the right", "f =\n    let\n        x : Int\n      x = 1\n    in x", 4, "the definition of 'x' has to start in the same column as its signature"},
		{"in the line of the let", "f = let x : Int = 1 in x", 1, both + "'let'"},
		{"in the line of the let, with a definition below", "f =\n    let x : Int\n        x = 1\n    in x", 2, both + "'let'"},
		{"in the line of the let, with one line below", "f =\n    let x : Int\n    x = 1\n    in x", 2, both + "'let'"},
		{"in the line of the let, for a pattern", "f = let (x, y) : (Int, Int) = 1 in x", 1, onlyNames + ", not a pattern"},
		{"in the line of rec", "f =\n    let rec x : Int -> Int\n        x n = 1\n    in x", 2, both + "'let rec'"},
		{"in the line of rec, with a value", "f = let rec x : Int = 1 in x", 1, both + "'let rec'"},
		{"in the line of and", "f =\n    let rec\n        y n = 1\n    and x : Int -> Int\n        x n = 1\n    in x", 4, both + "'and'"},
		{"let rec with another name", "f =\n    let rec\n        x : Int\n        y n = 1\n    in x", 3, defines("defines 'y'")},
		{"let rec without a definition", "f =\n    let rec\n        x : Int\n    in x", 3, noDef},
		{"let rec with a pattern", "f =\n    let rec\n        x : Int\n        (x, y) = 1\n    in x", 3, onlyNames + ", not a pattern"},
		{"let rec twice", "f =\n    let rec\n        x : Int\n        x : Int\n        x n = 1\n    in x", 4, "'x' has two signatures"},
		{"let rec without and below and", "f =\n    let rec a y = 1\n    and\n        x : Int -> Int\n        x n = 1\n        z n = 1\n    in x", 6,
			"after 'let rec', there can only be definitions with 'and' between them. This line goes into a let of its own, after 'in'"},
		{"below the let, in its column", "f x =\n    let\n    g : Int -> Int\n    g y = y\n    in g x", 3, right},
		{"below the let, left of it", "f = let\n    g : Int -> Int\n    g y = y\n    in g x", 2, right},
		{"at the top level, below a let that has nothing", "f x =\n    let\n\ng : Int -> Int\ng y = y\n", 2, empty},
		{"in a let, below another one that has nothing", "f x =\n    let\n        a =\n            let\n        g : Int -> Int\n        g y = y\n    in 1", 4, empty},
		{"a declaration for each target", lines("platform x : Int", "x = 1"), 3, "'platform' can only stand at the top level of a module"},
		{"let rec without and", "f =\n    let rec\n        y : Int -> Int\n        y n = 1\n        x : Int -> Int\n        x n = 1\n    in x", 5,
			"after 'let rec', there can only be definitions with 'and' between them. This line goes into a let of its own, after 'in'"},
		{"in a test", "test \"t\" =\n    x : Int\n    let x = 1\n    assert x == 1", 2, inTest},
		{"in a test, for a let", "test \"t\" =\n    let x : Int\n    let x = 1\n    assert x == 1", 2, both + "'let'"},
	} {
		_, err := Parse(tt.code)
		checkError(t, tt.name, tt.code, err, tt.line, tt.want)
	}
}

// What has a colon in another place is no signature.
func TestColonsInALet(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"f = let Card:show x in 1", "do Card:show x; in 1"},
		{"f =\n    let\n        g Card:show x\n        g 1\n    in 1", "do g Card:show x; do g 1; in 1"},
		{"f =\n    let\n        x = Card:show y\n    in 1", "x = Card:show y; in 1"},
	} {
		if got := strings.Join(linesOf(t, tt.code), "; "); got != tt.want {
			t.Errorf("%s\ngot  %s\nwant %s", tt.code, got, tt.want)
		}
	}
}
