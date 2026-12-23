package parser

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// linesOf returns what the lines of the outermost let in f are, and what comes after them.
func linesOf(t *testing.T, code string) []string {
	t.Helper()
	decls, err := Parse(code)
	if err != nil {
		t.Fatalf("%v\n%s", err, code)
	}
	text := func(e ast.Expr) string { return strings.Join(strings.Fields(textAt(code, spanOf(e))), " ") }
	var lines []string
	e := decls[0].(ast.Let).Body
	for {
		if fn, ok := e.(ast.Fun); ok && lines == nil {
			e = fn.Body
			continue
		}
		var line string
		switch let := e.(type) {
		case ast.Let:
			line, e = let.Name+" = "+text(let.Body), let.InExpr
		case ast.LetPat:
			line, e = fmt.Sprintf("%v = %s", ast.PatternNames(let.Pat), text(let.Body)), let.InExpr
		case ast.Do:
			line, e = "do "+text(let.Body), let.InExpr
		case ast.Bind:
			if arrow := textAt(code, let.ArrowAt); arrow != "<-" {
				t.Errorf("the arrow is at %q", arrow)
			}
			line, e = fmt.Sprintf("%v <- %s", ast.PatternNames(let.Pat), text(let.Body)), let.InExpr
		case ast.LetRec:
			line, e = "rec", let.InExpr
		default:
			return append(lines, "in "+text(e))
		}
		lines = append(lines, line)
	}
}

func TestLinesOfLet(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"f = let g x in 1", "do g x; in 1"},
		{"f = let x <- g y in x", "[x] <- g y; in x"},
		{"f = let _ <- g y in x", "[] <- g y; in x"},
		{"f = let (a, b) <- g y in x", "[a b] <- g y; in x"},
		{"f = let (Task { name = n }) <- g y in x", "[n] <- g y; in x"},
		{"f = let Task { name = n } = task in n", "[n] = task; in n"},
		{"f = let Task { name = n } <- g y in n", "[n] <- g y; in n"},
		{"f = let A.Task { name = n, owner = A.Person { name = m } } = task in n", "[n m] = task; in n"},
		{"f = let Task { } = task in n", "[] = task; in n"},
		{"f =\n    let\n        g Task { a = 1 }\n        Task {\n            name = n,\n        size = Size { width = w }\n        } = task\n            |> g\n        Task { name = m } <- task\n        Task { name = 1 } == n\n        Task { name = 1 } |> g\n        Task { name = 1 } < -1\n    in n",
			"do g Task { a = 1 }; [n w] = task |> g; [m] <- task; do Task { name = 1 } == n; do Task { name = 1 } |> g; do Task { name = 1 } < -1; in n"},
		{"f =\n    let\n        Task { a = 1 }\n        b = 1\n    in n", "do Task { a = 1 }; b = 1; in n"},
		{"f =\n    let\n        a = 1\n        -2 |> g\n        b = a\n            -1\n        c = a\n        - 1\n    in b", "a = 1; do -2 |> g; b = a -1; c = a - 1; in b"},
		{"f =\n    let\n        a = g (b\n        -1) [b\n        -1] (b,\n        -1)\n        g { r | a = b\n        -1 }\n        g (let\n            b\n            -1\n            in 2)\n        -1\n    in b",
			"a = g (b -1) [b -1] (b, -1); do g { r | a = b -1 }; do g (let b -1 in 2); do -1; in b"},
		{"f =\n    (let\n        b\n        -1\n    in 2)", "do b; do -1; in 2"},
		{"f =\n    let rec go n =\n            n\n        and stop n = n\n    in\n    let\n        rec a n = n\n        and b n = n\n    in a", "rec; rec; in a"},
		{"f = let x<-1 in x", "[x] <- 1; in x"},
		{"f = let\n    g x\nin 1", "do g x; in 1"},
		{`
f y =
    let
        g y
        IO.run 1
        a = 1
        -- a comment
        "text" |> g

        b <- h
            1
            2
        (c, d) = b
          -- another one
        (h y)
        (g x) y
        [1, 2]
            |> map g
            |> h
        if y<-1 then
            g 1
        else
            g 2
        match y
            when 1 ->
                g 1
            when _ ->
                g 2
        match y
        when _ -> g 2
        -1
        \x -> x
        _ = 1
        _ <- 2
        x < -1
        let
            g 1
        in g 2
        let z = 1 in g z
        g \x ->
            x
        last a b = a
    in
    f 1
`, "do g y; do IO.run 1; a = 1; do \"text\" |> g; [b] <- h 1 2; [c d] = b; do h y; do (g x) y; do [1, 2] |> map g |> h; " +
			"do if y<-1 then g 1 else g 2; do match y when 1 -> g 1 when _ -> g 2; do match y when _ -> g 2; do -1; do \\x -> x; _ = 1; [] <- 2; " +
			"do x < -1; do g 1 in g 2; do let z = 1 in g z; do g \\x -> x; last = a b = a; in f 1"},
	} {
		if got := strings.Join(linesOf(t, tt.code), "; "); got != tt.want {
			t.Errorf("%s\ngot  %s\nwant %s", tt.code, got, tt.want)
		}
	}
}

// x<-1 is a comparison everywhere but at the start of a line.
func TestComparisonsWithNegativeNumbers(t *testing.T) {
	for _, code := range []string{
		"f x = x<-1", "f x = x < -1", "f x = (x)<-1", "f x = (x<-1)", "f x = g x<-1", "f x =\n    x<-1",
		"f x = let y = x<-1 in y", "f x = let g (x<-1) in y", "f x = let\n        y =\n            x<-1\n    in y",
		"f x = if x<-1 then 1 else 2", "f x = [x<-1]", "f x = \"${x<-1}\"", "test \"t\" =\n    assert x<-1", "test \"t\" =\n    let y = x<-1",
	} {
		decls, err := Parse(code)
		if err != nil {
			t.Errorf("%s: %v", code, err)
			continue
		}
		compares := false
		for _, d := range decls {
			ast.Walk(d, func(e ast.Expr) bool {
				b, ok := e.(ast.Binop)
				compares = compares || ok && b.Op == "Lt"
				if _, ok := e.(ast.Bind); ok {
					t.Errorf("%s has an arrow", code)
				}
				return true
			})
		}
		if !compares {
			t.Errorf("%s does not compare", code)
		}
	}
}

func TestMistakesInLet(t *testing.T) {
	const (
		belowRec      = "after 'let rec', there can only be definitions with 'and' between them. This line goes into a let of its own, after 'in'"
		noIn          = "this let has no 'in': write 'in' below its lines, and then what the let gives"
		inOrLine      = "there should be an 'in' before this, or it is a line of the let above and has to start in the same column as the others"
		leftSides     = "only a name, a name with parameters, a record or a pattern in parentheses can stand on the left side here"
		parentheses   = "a pattern in a let has to be in parentheses: (...) = ..."
		noArrowInTest = "'<-' cannot be used in a test without a let that has an 'in': there is nothing that an Err or Nothing could end. Use 'match' to say what happens then. (To compare with a negative number, write x < -1)"
		noArrowOnTop  = "'<-' cannot be used at the top level without a let that has an 'in': there is nothing that an Err or Nothing could end. Use 'match' to say what happens then. (To compare with a negative number, write x < -1)"
		noParameters  = "'g <- ...' takes the value out of a Result or a Maybe, so it has no parameters. For a function, write '=' in place of '<-'"
	)
	noValue := func(what, sign string) string {
		return fmt.Sprintf("%s has no value here: write it after '%s', on the same line or further to the right than the start of this one", what, sign)
	}
	for _, tt := range []struct {
		name, code string
		line       int
		want       string
	}{
		{"no in, and then the result", "f =\n    let\n        g 1\n        a = 1\n    a + 1", 5, inOrLine},
		{"no in, with the result as the last line", "f =\n    let\n        g 1\n        Ok 1\n\nh = 1", 2, noIn},
		{"no in at the end of the file", "f =\n    let\n        g 1\n", 2, noIn},
		{"no in before another arm", "f x =\n    match x\n        when 1 ->\n            let\n                g 1\n        when _ ->\n            2", 4, noIn},
		{"no in before else", "f x =\n    if x then\n        let\n            g 1\n    else\n        2", 3, noIn},
		{"no in, in parentheses", "f x =\n    (let\n        g 1)", 3, "expected 'in', got ')' at line 3, col 12"},
		{"too far to the left", "f =\n    let\n        a = 1\n      b = 2\n    in a", 4, inOrLine},
		{"too far to the left, and does something", "f =\n    let\n        a = 1\n      g 2\n    in a", 4, inOrLine},
		{"too far to the right", "f =\n    let\n        a = 1\n          b = 2\n    in a", 4, tooFarRight},
		{"too far to the right after a call", "f =\n    let\n        g 1\n          b = 2\n    in b", 4, tooFarRight},
		{"too far to the right after a name", "f =\n    let\n        g\n          b = 2\n    in 1", 4, tooFarRight + parametersInOneLine},
		{"too far to the right, with an arrow", "f =\n    let\n        g 1\n          b <- h\n    in b", 4, tooFarRight},
		{"too far to the right, with a match", "f =\n    let\n        g 1\n          match 1\n            when _ -> 1\n    in b", 4, tooFarRight},
		{"several lines next to let", "f =\n    let a = 1\n        b = 2\n    in b", 3, linesNextToLet},
		{"several lines next to let, that do something", "f =\n    let g 1\n        b = 2\n    in b", 3, linesNextToLet},
		{"parameters in the next line", "f x =\n    let\n        add a\n            b = a + b\n    in add x 2", 4, tooFarRight + parametersInOneLine},
		{"parameters in the next line, next to let", "f x =\n    let add a\n            b = a + b\n    in add x 2", 3, linesNextToLet + parametersInOneLine},
		{"a definition below a call with a name", "f x =\n    let\n        g x\n          b = 2\n    in b", 4, tooFarRight + parametersInOneLine},
		{"a line below rec", "f =\n    let\n        rec go n = n\n        g 1\n    in 0", 4, belowRec},
		{"a definition below rec", "f =\n    let\n        rec go n = n\n        a = 1\n    in 0", 4, belowRec},
		{"a line below let rec", "f =\n    let rec\n        go n = n\n        and stop n = n\n        g 1\n    in 0", 5, belowRec},
		{"left of the let", "f = let\n    a = 1\n    b = 2\nin a", 2, "the lines of a let have to be further to the right than the 'let'"},
		{"an empty let", "f =\n    let\n    in 1", 2, "this let is empty: write a definition after it, or something to do"},
		{"no value", "f =\n    let\n        a =\n        b = 1\n    in a", 3, noValue("'a'", "=")},
		{"no value before something to do", "f =\n    let\n        a =\n        match 1\n            when _ -> 1\n    in a", 3, noValue("'a'", "=")},
		{"no value for a pattern", "f =\n    let\n        g 1\n        (a, b) =\n    in a", 4, noValue("this pattern", "=")},
		{"no value after an arrow", "f =\n    let\n        g 1\n        a <-\n        b = 1\n    in a", 4, noValue("'a'", "<-")},
		{"no value in one line", "f =\n    let a = in a", 2, noValue("'a'", "=")},
		{"parameters before an arrow", "f =\n    let g x <- h in 1", 2, noParameters},
		{"parameters before an arrow, below a let", "f =\n    let\n        a = 1\n        g x y <- h\n    in 1", 4, noParameters},
		{"a constructor", "f task =\n    let Just n = task in n", 2, parentheses},
		{"a constructor without arguments", "f task =\n    let\n        g task\n        Nothing = task\n    in n", 4, parentheses},
		{"a record in a constructor", "f task =\n    let Just Task { name = n } = task in n", 2, parentheses},
		{"a record and more", "f task =\n    let Task { name = n } m = task in n", 2, leftSides},
		{"a record and a list", "f task =\n    let Task { name = n } :: m = task in n", 2, strayEquals},
		{"a record without a value", "f task =\n    let\n        Task { name = n } =\n        a = 1\n    in n", 3, noValue("this pattern", "=")},
		{"an update", "f task =\n    let { task | name = n } = task in n", 2, leftSides},
		{"half a record", "f task =\n    let Task { name } = task in n", 2, "expected '=', got '}' at line 2, col 21"},
		{"a constructor before an arrow", "f task =\n    let\n        Just n <- task\n    in n", 3, "a pattern in a let has to be in parentheses: (...) <- ..."},
		{"a list pattern", "f task =\n    let\n        [n] = task\n    in n", 3, parentheses},
		{"a field", "f task =\n    let\n        task.name = 1\n    in n", 3, leftSides},
		{"an expression before =", "f task =\n    let\n        1 + 1 = 2\n    in n", 3, strayEquals},
		{"an arrow at the top level", "x <- f", 1, noArrowOnTop},
		{"an arrow in a let at the top level", "g = 1\n\nlet (x, y) <- f", 3, noArrowOnTop},
		{"an arrow in a test", "test \"t\" =\n    assert true\n    x <- f\n    assert x", 3, noArrowInTest},
		{"a comparison at the start of a line in a test", "test \"t\" =\n    x<-1", 2, noArrowInTest},
		{"an arrow in a let in a test", "test \"t\" =\n    let x <- f\n    assert x", 2, noArrowInTest},
		{"something to do after let in a test", "test \"t\" =\n    let g 1\n    assert x", 2, "this let defines nothing. A line of a test that only does something stands there without 'let'"},
		{"a definition without let in a test", "test \"t\" =\n    x = 1\n    assert x", 2, "a definition in a test starts with 'let', such as: let x = ..."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.code)
			var at *ParseError
			if !errors.As(err, &at) {
				t.Fatalf("got %v", err)
			}
			if at.Line != tt.line || at.Msg != tt.want {
				t.Errorf("got line %d: %s\nwant line %d: %s", at.Line, at.Msg, tt.line, tt.want)
			}
		})
	}
}
