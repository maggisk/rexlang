package parser

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// written returns an expression with its functions in brackets, and with each parameter the way that messages
// call it. Everything else is as in the source.
func written(code string, e ast.Expr) string {
	text := func(e ast.Expr) string { return strings.Join(strings.Fields(textAt(code, spanOf(e))), " ") }
	switch e := e.(type) {
	case ast.Fun:
		return fmt.Sprintf("[%s -> %s]", e.ParamText(), written(code, e.Body))
	case ast.App:
		return written(code, e.Func) + " " + written(code, e.Arg)
	case ast.Let:
		if e.InExpr == nil {
			return e.Name + " = " + written(code, e.Body)
		}
		return "let " + e.Name + " = " + written(code, e.Body) + " in " + written(code, e.InExpr)
	case ast.LetRec:
		out := "let rec"
		for _, b := range e.Bindings {
			out += " " + b.Name + " = " + written(code, b.Body)
		}
		if e.InExpr == nil {
			return out
		}
		return out + " in " + written(code, e.InExpr)
	case ast.LetPat:
		return fmt.Sprintf("let %v = %s in %s", ast.PatternNames(e.Pat), written(code, e.Body), written(code, e.InExpr))
	case ast.Do:
		return "do " + written(code, e.Body) + " in " + written(code, e.InExpr)
	case ast.ImplDecl:
		out := "impl"
		for _, m := range e.Methods {
			out += " " + m.Name + " = " + written(code, m.Body)
		}
		return out
	case ast.TestDecl:
		var steps []string
		for _, step := range e.Body {
			steps = append(steps, written(code, step))
		}
		return "test " + strings.Join(steps, "; ")
	}
	return text(e)
}

func TestPatternsAsParameters(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{`f = \(a, b) -> a`, "f = [(a, b) -> a]"},
		{`f = \(a, b) (c, d) e -> a`, "f = [(a, b) -> [(c, d) -> [e -> a]]]"},
		{`f = \(a, b) -> \(c, d) -> a`, "f = [(a, b) -> [(c, d) -> a]]"},
		{`f = \() -> 1`, "f = [() -> 1]"},
		{`f = \(x) (_) _ -> x`, "f = [x -> [_ -> [_ -> x]]]"},
		{`f = g (\(a, b) -> a) x`, "f = g [(a, b) -> a] x"},
		{"f = g \\(a, b) ->\n    a\n\nh = 1", "f = g [(a, b) -> a]; h = 1"},
		{"f = \\(a,\n b)\n (c, d) -> a", "f = [(a, b) -> [(c, d) -> a]]"},
		{"f (a, b) = a", "f = [(a, b) -> a]"},
		{"f (a, b) c (Card { title = t }) = a", "f = [(a, b) -> [c -> [(Card { title = t }) -> a]]]"},
		{"f () = 1", "f = [() -> 1]"},
		{"f (x) = x", "f = [x -> x]"},
		{"f (_) = 1", "f = [_ -> 1]"},
		{"f ((a, b)) = a", "f = [(a, b) -> a]"},
		{"f (((a, b), _)) = a", "f = [((a, b), _) -> a]"},
		{"f (Card { title = Just t, size = A.Size { w = _ } }) = t", "f = [(Card { title = Just t, size = A.Size { w = _ } }) -> t]"},
		{"f (Pair (Just x) [y, (Just z)|rest]) = x", "f = [(Pair (Just x) [y, (Just z)|rest]) -> x]"},
		{"f ([], [a], [(), \"a\\\"\", 1, 2.0, true], Nothing, A.None) = a", "f = [([], [a], [(), \"a\\\"\", 1, 2.0, true], Nothing, A.None) -> a]"},
		{"f (Card {\n    title = t,\n    size = s\n}) = t", "f = [(Card { title = t, size = s }) -> t]"},
		{"f x (Card {\ntitle = t\n})\n    = t\ng = 1", "f = [x -> [(Card { title = t }) -> t]]; g = 1"},
		{"export f (a, b) = a", "f = [(a, b) -> a]"},
		{"export\nf (a, b) = a", "f = [(a, b) -> a]"},
		{"x = g\nf (a, b) = a", "x = g; f = [(a, b) -> a]"},
		{"f x =\n    let g (a, b) = a in g x", "f = [x -> let g = [(a, b) -> a] in g x]"},
		{"f x =\n    let\n        g (a, b) = a\n        g (a, b)\n        (c, d) = x\n        h (Card {\n            title = t\n        }) = t\n    in g x",
			"f = [x -> let g = [(a, b) -> a] in do g (a, b) in let [c d] = x in let h = [(Card { title = t }) -> t] in g x]"},
		{"f x =\n    let rec go (a, b) = stop (a, b)\n    and stop (a, _) = a\n    in go x", "f = [x -> let rec go = [(a, b) -> stop (a, b)] stop = [(a, _) -> a] in go x]"},
		{"impl Show Card where\n    show (Card { title = t }) = t\n    other () = 1", "impl show = [(Card { title = t }) -> t] other = [() -> 1]"},
		{"test \"t\" =\n    let f (a, b) = a\n    f (1, 2)\n    let g = 1", "test f = [(a, b) -> a]; f (1, 2); g = 1"},
		// A name can be used again in a function inside
		{"f (a, b) = \\(b, a) -> a", "f = [(a, b) -> [(b, a) -> a]]"},
		{"f x = \\x -> x", "f = [x -> [x -> x]]"},
		{"f _ _ (_, _) = 1", "f = [_ -> [_ -> [(_, _) -> 1]]]"},
		// As before: names of these functions can go on in the next line
		{"f x =\n    let rec go a\n            b = a\n    in go x", "f = [x -> let go = [a -> [b -> a]] in go x]"},
		{"impl T Card where\n    go a\n        b = a", "impl go = [a -> [b -> a]]"},
	} {
		decls, err := Parse(tt.code)
		if err != nil {
			t.Errorf("%s\n%v", tt.code, err)
			continue
		}
		var got []string
		for _, d := range decls {
			if ex, ok := d.(ast.Export); !ok || ex.Names != nil {
				got = append(got, written(tt.code, d))
			}
		}
		if got := strings.Join(got, "; "); got != tt.want {
			t.Errorf("%s\ngot  %s\nwant %s", tt.code, got, tt.want)
		}
	}
}

// TestPlacesOfParameters checks that a parameter is all of what stands in its place.
func TestPlacesOfParameters(t *testing.T) {
	const code = "f x ( (a, b) ) () (Card {\n title = t }) = \\(c) (_, d) -> 1"
	decls, err := Parse(code)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	ast.Walk(decls[0], func(e ast.Expr) bool {
		if f, ok := e.(ast.Fun); ok {
			got = append(got, textAt(code, f.ParamAt))
			if at := spanOf(f); before(at, f.ParamAt) && textAt(code, at)[0] != '\\' {
				t.Errorf("%s starts at %v", f.ParamText(), at)
			}
		}
		return true
	})
	want := []string{"x", "( (a, b) )", "()", "(Card {\n title = t })", "c", "(_, d)"}
	if strings.Join(got, ";") != strings.Join(want, ";") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMistakesInParameters(t *testing.T) {
	parentheses := func(want string) string { return "a pattern needs parentheses to be a parameter: " + want }
	notEvery := func(what string) string {
		return "a parameter has to match every value, and " + what + " does not. Give the parameter a name, and use 'match' in the function"
	}
	twice := func(name, of string) string {
		return fmt.Sprintf("'%s' stands twice in the parameters of %s. Give each its own name, or write _ for what is not needed", name, of)
	}
	oneLine := func(name string) string {
		return fmt.Sprintf("all parameters of '%s' have to start in the line of its name", name)
	}
	const (
		thisFunction  = "this function"
		noParameters  = "'f <- ...' takes the value out of a Result or a Maybe, so it has no parameters. For a function, write '=' in place of '<-'"
		noArrowInTest = "'<-' cannot be used in a test without a let that has an 'in': there is nothing that an Err or Nothing could end. Use 'match' to say what happens then. (To compare with a negative number, write x < -1)"
		noArrowOnTop  = "'<-' cannot be used at the top level without a let that has an 'in': there is nothing that an Err or Nothing could end. Use 'match' to say what happens then. (To compare with a negative number, write x < -1)"
	)
	for _, tt := range []struct {
		name, code string
		line       int
		want       string
	}{
		{"a record", "f = \\Card { title = t } -> t", 1, parentheses("(Card { title = t })")},
		{"a record in a definition", "x = 1\nf y Card { title = Just t, n = _ } = t", 2, parentheses("(Card { title = Just t, n = _ })")},
		{"a constructor", "f Nothing = 1", 1, parentheses("(Nothing)")},
		{"a constructor of a module", "f A.Nothing = 1", 1, parentheses("(A.Nothing)")},
		{"a constructor with arguments", "f = \\Just x -> x", 1, parentheses("(Just ...)")},
		{"a constructor in a let", "f x =\n    let\n        g x\n        g Nothing = 1\n    in 1", 4, parentheses("(Nothing)")},
		{"a constructor in a let rec", "f x =\n    let rec go Nothing = 1\n    in 1", 2, parentheses("(Nothing)")},
		{"a constructor in a second definition", "f x =\n    let rec go x = 1\n        and stop Nothing = 1\n    in 1", 3, parentheses("(Nothing)")},
		{"a constructor in an impl", "impl Show A where\n    show Nothing = 1", 2, parentheses("(Nothing)")},
		{"a constructor in a test", "test \"t\" =\n    let f Nothing = 1\n    assert true", 2, parentheses("(Nothing)")},
		{"a list", "f = \\[x] -> x", 1, notEvery("[x]")},
		{"a list with a rest", "f x [a,  b | rest] = x", 1, notEvery("[a, b|rest]")},
		{"the empty list", "f [] = 1", 1, notEvery("[]")},
		{"a number", "f 0 = 1", 1, notEvery("0")},
		{"a Float", "f 1.0 = 1", 1, notEvery("1.0")},
		{"a text", "f = \\\"a\" -> 1", 1, notEvery("\"a\"")},
		{"a Bool", "f x true = 1", 1, notEvery("true")},
		{"something else in a list", "f = \\[x + 1] -> x", 1, "expected ']', got '+' at line 1, col 9"},

		{"a name twice", "f x x = x", 1, twice("x", "'f'")},
		{"a name twice in a lambda", "f = \\x y x -> x", 1, twice("x", thisFunction)},
		{"a name twice in a pattern", "f (a, a) = a", 1, twice("a", "'f'")},
		{"a name twice deep in a pattern", "f = \\(a, (Card { title = Just a })) -> a", 1, twice("a", thisFunction)},
		{"a name in two patterns", "f = \\(a, b) (c, b) -> a", 1, twice("b", thisFunction)},
		{"a name and a pattern", "f a (b,\n    a) = a", 2, twice("a", "'f'")},
		{"a name twice in a let", "f x =\n    let\n        g a a = 1\n    in 1", 3, twice("a", "'g'")},
		{"a name twice in a let rec", "f x =\n    let rec g a (a) = 1\n    in 1", 2, twice("a", "'g'")},
		{"a name twice in an impl", "impl Eq A where\n    eq a a = true", 2, twice("a", "'eq'")},

		{"parameters in the next line", "f a\n    (b, c) = a", 2, oneLine("f")},
		{"parameters in the line after an export", "export f\n    (a, b) = a", 2, oneLine("f")},
		{"names in the next line", "f a\n    b = a", 2, oneLine("f")},
		{"a parameter behind a long one", "f (Card {\n    title = t\n}) x = t", 3, oneLine("f")},
		{"a parameter behind a long one in a let", "f x =\n    let g (a,\n        b) c = a\n    in 1", 3, oneLine("g")},
		{"a pattern in the next line of a let rec", "f x =\n    let rec go a\n            (b, c) = a\n    in go x", 3, oneLine("go")},
		{"a pattern in the next line of a method", "impl T Card where\n    go a\n        (b, c) = a", 3, oneLine("go")},
		{"a pattern in the next line of a let", "f x =\n    let\n        g a\n            (b, c) = a\n    in 1", 4, tooFarRight + parametersInOneLine},
		{"a definition with a pattern below a call", "f x =\n    let\n        g \"a\"\n            h (b, c) = a\n    in 1", 4, tooFarRight},

		{"before an arrow", "h =\n    let f (a, b) <- 1 in 1", 2, noParameters},
		{"in parentheses before an arrow", "h x =\n    let f (x)<-1 in 1", 2, noParameters},
		{"an expression before an arrow", "h x =\n    let\n        f (x + 1)<-1\n    in 1", 3, noParameters},
		{"a constructor before an arrow", "h x =\n    let f Nothing <- 1 in 1", 2, noParameters},
		{"before an arrow in a test", "test \"t\" =\n    f (x)<-1", 2, noArrowInTest},
		{"before an arrow at the top level", "f (a, b) <- e", 1, noArrowOnTop},
		{"without let in a test", "test \"t\" =\n    f (a, b) = a", 2, "a definition in a test starts with 'let', such as: let x = ..."},
		{"an expression in parentheses", "f (a + 1) = a", 1, "expected ')', got '+' at line 1, col 6"},
		{"another word for type", "data Color = Red | Blue", 1, "a type is defined with 'type': type Color = ..."},
		{"another word for type after export", "x = 1\n\nexport newtype Id a = Id a", 3, "a type is defined with 'type': type Id = ..."},
		{"a negative number", "f = \\-1 -> 2", 1, notEvery("-1")},
		{"a negative number after a name", "f = \\x -1.5 -> 2", 1, notEvery("-1.5")},
		{"a minus", "f = \\-x -> 2", 1, "in a pattern, '-' can only stand directly before a number, such as -1"},
		{"no parameters", "f = \\ -> 1", 1, "fn requires at least one parameter at line 1, col 7"},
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
