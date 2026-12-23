package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/types"
)

// The first lines of all programs here.
const paramsStart = `import Std:List (map, foldl)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (Pid, spawn, send, receive)

type Card = { title : String, size : Size }
type Size = { width : Int, height : Int }
type Shape = Circle Float | Box Int Int

`

// TestErrorsOfParameters checks the whole text of errors about patterns as parameters. Lines are counted from the start of code.
func TestErrorsOfParameters(t *testing.T) {
	notEvery := func(param, example string) string {
		return "the parameter " + param + " does not match every value, for example not " + example + ". Give it a name, and use 'match' in the function to say what happens then"
	}
	for _, tt := range []struct {
		name, code string
		line       int
		want       string
	}{
		{"a constructor of several", "f (Just x) = x", 1, notEvery("(Just x)", "Nothing")},
		{"a constructor of several in a lambda", "f xs =\n    xs |> map (\\(Circle r) -> r)", 2, notEvery("(Circle r)", "Box _ _")},
		{"deep in a pattern", "f x ((Box a _, b), c) = a", 1, notEvery("((Box a _, b), c)", "((Circle _, _), _)")},
		{"in a record", "type Post = { card : Maybe Card }\n\nf (Post { card = Just (Card { title = t }) }) = t", 3, notEvery("(Post { card = Just (Card { title = t }) })", "Post { card = Nothing }")},
		{"a literal in a pattern", "f (x, 1) = x", 1, notEvery("(x, 1)", "(_, 0)")},
		{"a literal in parentheses", "f (1) = 2", 1, notEvery("(1)", "0")},
		{"a list in parentheses", "f ([x|rest]) = x", 1, notEvery("([x|rest])", "[]")},
		{"the empty list in a pattern", "f ([], a) = a", 1, notEvery("([], a)", "([h|t], _)")},
		{"a pattern over several lines", "f x (Card {\n    title = \"a\"\n}) = x", 1, notEvery("(Card { title = \"a\" })", "Card { title = \"\" }")},
		{"the second of a long lambda", "f = \\(a, b)\n        (Just c) -> a", 2, notEvery("(Just c)", "Nothing")},
		{"in a let", "f x =\n    let\n        g x (Just y) = y\n    in g x x", 3, notEvery("(Just y)", "Nothing")},
		{"in a let rec", "f x =\n    let rec g a = h a\n    and h (Nothing) = 1\n    in g x", 3, notEvery("(Nothing)", "Just _")},
		{"in a test", "test \"t\" =\n    let f (Just y) = y\n    assert true", 2, notEvery("(Just y)", "Nothing")},
		{"in an impl", "impl Show Shape where\n    show (Circle r) = \"\"", 2, notEvery("(Circle r)", "Box _ _")},

		{"another type than in the signature", "f : Int -> Int\nf (a, b) = a", 2, "in the parameter (a, b): pattern type mismatch: the value is Int, but the pattern matches (a, b)"},
		{"a tuple of another size", "f : Int -> (Int, String) -> Int\nf x (a, _, _) = a", 2, "in the parameter (a, _, _): pattern type mismatch: the value is (Int, String), but the pattern matches (a, b, c)"},
		{"another type deep in the pattern", "f : (Int, Card) -> Int\nf (a, Size { width = w }) = a", 2, "in the parameter (a, Size { width = w }): pattern type mismatch: the value is Card, but the pattern matches Size"},
		{"() for something else", "f : Int -> Int\nf () = 1", 2, "in the parameter (): pattern type mismatch: the value is Int, but the pattern matches ()"},
		{"missing arguments", "f (Box w) = w", 1, "in the parameter (Box w): the constructor Box has 2 arguments, but the pattern has 1"},
		{"no such field", "f (Card { titel = t }) = t", 1, "in the parameter (Card { titel = t }): record 'Card' has no field 'titel'. Did you mean 'title'?"},
		{"a field twice", "f (Card { title = t, title = u }) = t", 1, "in the parameter (Card { title = t, title = u }): the pattern has the field 'title' twice"},
		{"a record without braces", "f (Size w h) = w", 1, "in the parameter (Size w h): Size is a record, so match it with braces: Size { width = width, height = height }"},
		{"an unknown constructor", "f x\n  = \\(a,\n    b) (Boks c d) -> c", 3, "unknown constructor: Boks"},

		{"a pair for a name", "f (a, b) = a\n\ng = f 1", 3, "argument 1 of 'f' must be (a, b), but this is Int"},
		{"two arguments for a pair", "f : (Int, Int) -> Int\nf (a, b) = a\n\ng = f 1 2", 4, "argument 1 of 'f' must be (Int, Int), but this is Int"},
		{"a variable with one type", "f (g, x) = (g 1, g \"a\")", 1, "argument 1 of 'g' must be Int, but this is String"},
		{"a constraint that the signature lacks", "f : (a, a) -> Bool\nf (x, y) = x == y", 1, "the body of 'f' needs Eq a, but its signature does not say so. Change the signature to:\n\n    f : Eq a => (a, a) -> Bool"},
		{"the result of a signature", "f : (Int, String) -> Int\nf (a, b) = b", 2, "type annotation mismatch for 'f': declared (Int, String) -> Int, so this must be Int, but it is String"},
		{"a name that is not there", "f (a, b) = c", 1, "unbound variable: c"},
		{"a constant that is one actor", "cell : Pid a\ncell = spawn \\me -> let _ = receive me in ()", 1, "the signature of 'cell' says that a can be any type, but 'cell' is one actor, or something that uses one, and an actor works with one type. Write that type instead of a. If 'cell' is a function that starts actors, write out its parameters"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkWith(nil, paramsStart+tt.code+"\n")
			checkError(t, err, strings.Count(paramsStart, "\n")+tt.line, tt.want)
		})
	}
}

func TestTypesOfPatternsAsParameters(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"a pair", "f (a, b) = a", "(a, b) -> a"},
		{"nested", "f ((a, _), b) c = [a, b, c]", "((a, b), a) -> a -> [a]"},
		{"a lambda", "f = \\(a, b) -> b", "(a, b) -> b"},
		{"a unit", "f () = 1", "() -> Int"},
		{"a record", "f (Card { size = Size { width = w } }) = w + 1", "Card -> Int"},
		{"constraints", "f (a, b) c = a == b && c < c", "(Eq a, Ord b) => (a, a) -> b -> Bool"},
		{"some of the arguments", "f = g 1\n\ng a (b, c) = [a, b]", "(Int, a) -> [Int]"},
		{"names are not general", "f (g, x) = (g x, g x)", "(a -> b, a) -> (b, b)"},
		{"a shadowed name", "f (a, b) = \\(b, a) -> a", "(a, b) -> (c, d) -> d"},
		{"a shadowed parameter", "f a = \\(a, _) -> a", "a -> (b, c) -> b"},
		{"a function for each use", "f () = spawn \\me -> let _ = receive me in ()", "() -> Pid a"},
		{"a local function is general", "f x =\n    let swap (a, b) = (b, a)\n    in (swap (1, x), swap (x, \"a\"))", "a -> ((a, Int), (String, a))"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := checkWith(nil, paramsStart+tt.code+"\n")
			if err != nil {
				t.Fatal(err)
			}
			if got := types.SchemeToString(p.typeOf(t, "f")); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// The matches are in the innermost function, so a definition has as many parameters as in the source.
func TestTreeOfParameters(t *testing.T) {
	p, err := checkWith(nil, paramsStart+`
f (a, b) c () (Size { width = w }) = [a, b, c, w]

g = \(a, _) -> \a -> a
`)
	if err != nil {
		t.Fatal(err)
	}
	got := treeText(p.Program.Entries[0])
	for _, want := range []string{`
let f : (Int, Int) -> Int -> () -> Size -> [Int] =
    \argument -> \c -> \argument -> \argument -> match argument
        when (a, b) -> match argument
            when () -> match argument
                when { width = w } -> [a, b, c, w]
`, `
let g [a, b, c] : (a, b) -> c -> c =
    \argument -> \a -> match argument
        when (a, _) -> a
`} {
		if !strings.Contains("\n"+got, want) {
			t.Errorf("there is no%sin\n%s", want, got)
		}
	}
}

func TestOpaqueTypeAsParameter(t *testing.T) {
	library := map[string]string{"Email": "export opaque type Email = Email String\n\nexport\nmake (a, b) = Email (a ++ b)\n\nexport\ntext (Email s) = s\n"}
	if _, err := checkWith(library, "import Email (make, text)\n\nx = text (make (\"a\", \"b\"))\n"); err != nil {
		t.Error(err)
	}
	for _, code := range []string{"import Email as E\n\nf (E.Email s) = s\n", "import Email (Email)\n\nf = \\(Email s) -> s\n"} {
		_, err := checkWith(library, code)
		_, inMatch := checkWith(library, strings.NewReplacer("f (E.Email s) = s", "f e = match e when E.Email s -> s", "\\(Email s) -> s", "\\e -> match e when Email s -> s").Replace(code))
		if err == nil || inMatch == nil || err.Error() != inMatch.Error() || !strings.Contains(err.Error(), "opaque") {
			t.Errorf("got  %v\nwant %v", err, inMatch)
		}
	}
}
