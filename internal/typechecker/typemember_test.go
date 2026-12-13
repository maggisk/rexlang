package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/types"
)

// expectTypeMemberError asserts that code fails and the error mentions all substrings.
func expectTypeMemberError(t *testing.T, name, code string, substrs ...string) {
	t.Helper()
	err := typecheck(code)
	if err == nil {
		t.Fatalf("%s: expected type error, got nil", name)
	}
	msg := err.Error()
	for _, s := range substrs {
		if !strings.Contains(msg, s) {
			t.Fatalf("%s: expected error to mention %q, got: %v", name, s, msg)
		}
	}
}

// --- Resolution ---

func TestTypeMemberResolvesPreludeImpl(t *testing.T) {
	// Int:show resolves to the Prelude's impl Show Int
	s := getScheme(t, "f = Int:show\n", "f")
	str := types.SchemeToString(s)
	if !strings.Contains(str, "Int -> String") {
		t.Fatalf("expected Int:show : Int -> String, got: %s", str)
	}
}

func TestTypeMemberResolvesHandWrittenImpl(t *testing.T) {
	code := `
type Card = { id : Int }

impl Show Card where
    show c = "card"

f = Card:show
g = Card:show (Card { id = 1 })
`
	s := getScheme(t, code, "f")
	str := types.SchemeToString(s)
	if !strings.Contains(str, "Card -> String") {
		t.Fatalf("expected Card:show : Card -> String, got: %s", str)
	}
	sg := getScheme(t, code, "g")
	if types.SchemeToString(sg) != "String" {
		t.Fatalf("expected applied Card:show to give String, got: %s", types.SchemeToString(sg))
	}
}

func TestTypeMemberResolvesCustomTrait(t *testing.T) {
	code := `
trait Default a where
    def : a

impl Default Int where
    def = 0

x = Int:def
y = Int:def + 1
`
	s := getScheme(t, code, "x")
	if types.SchemeToString(s) != "Int" {
		t.Fatalf("expected Int:def : Int, got: %s", types.SchemeToString(s))
	}
}

func TestTypeMemberFirstClassValue(t *testing.T) {
	// T:m passed to a higher-order function
	code := `
import Std:List (map)

f xs = map Int:show xs
`
	s := getScheme(t, code, "f")
	str := types.SchemeToString(s)
	if !strings.Contains(str, "[Int] -> [String]") {
		t.Fatalf("expected [Int] -> [String], got: %s", str)
	}
}

func TestTypeMemberParametricImplConstraints(t *testing.T) {
	// List:show resolves to impl Show (List a) and requires Show on the
	// element type (recorded instance requirement).
	code := `
f = List:show [1, 2, 3]
`
	expectOK(t, "list show ints", code)
}

func TestTypeMemberParametricImplRejectsIneligibleElem(t *testing.T) {
	// Show (List a) requires Show a — functions have no Show instance.
	code := `
f = List:show [(\x -> x)]
`
	expectTypeMemberError(t, "list show functions", code, "no Show instance")
}

func TestTypeMemberInsideImplBody(t *testing.T) {
	// T:m is resolvable inside the very impl that defines it (the instance
	// is registered before method bodies are checked) — needed for
	// recursive decoders.
	code := `
type Tree = | Leaf | Node Tree Tree

trait Depth a where
    depth : a -> Int

impl Depth Tree where
    depth t =
        match t
            when Leaf ->
                0
            when Node l _ ->
                1 + Tree:depth l

f = Tree:depth (Node Leaf Leaf)
`
	expectOK(t, "self-referential impl", code)
}

// --- Error cases ---

func TestTypeMemberUnknownType(t *testing.T) {
	expectTypeMemberError(t, "unknown type",
		"f = Bogus:show\n",
		"unknown type 'Bogus'", "Bogus:show")
}

func TestTypeMemberUnknownMember(t *testing.T) {
	expectTypeMemberError(t, "unknown member",
		"f = Int:frobnicate\n",
		"no trait in scope defines a method 'frobnicate'")
}

func TestTypeMemberNoImpl(t *testing.T) {
	code := `
type Card = { id : Int }

trait Pretty a where
    pretty : a -> String

f = Card:pretty
`
	expectTypeMemberError(t, "no impl", code,
		"no impl provides 'Card:pretty'", "Pretty")
}

func TestTypeMemberAmbiguous(t *testing.T) {
	// One module cannot have two methods with one name
	library := map[string]string{"Printing": `
export trait Printable a where
    render : a -> String

impl Printable Int where
    render x = "p"
`}
	code := `
import Printing as P

trait Renderable a where
    render : a -> String

impl Renderable Int where
    render x = "r"

f = Int:render
`
	_, err := checkWith(library, code)
	for _, want := range []string{"ambiguous", "Printable", "Renderable"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected error to mention %q, got: %v", want, err)
		}
	}
}

// Traits that the module does not name cannot make one that it names ambiguous.
func TestTypeMemberPrefersNamedTraits(t *testing.T) {
	library := map[string]string{
		"Card": "export type Card = Card\n",
		"A":    "import Card (Card)\nexport trait A a where\n    draw : a -> Int\nimpl A Card where\n    draw _ = 1\n",
		"B":    "import Card (Card)\nexport trait B a where\n    draw : a -> String\nimpl B Card where\n    draw _ = \"b\"\nexport\nother = 1\n",
	}
	for code, want := range map[string]string{
		"import A (A)\nimport B (other)\n":                      "Card -> Int",
		"import A as X\nimport B (other)\n":                     "Card -> Int",
		"import B (B)\nimport A as X\n":                         "", // both have a name
		"import Uses (both)\n":                                  "", // none has one
		"import Uses (both)\nimport B as B\n":                   "Card -> String",
		"import Uses (both)\ntrait A a where\n    y : a -> a\n": "Card -> String", // A is another one here
	} {
		library["Uses"] = "import A as A\nimport B as B\nexport\nboth = 1\n"
		p, err := checkWith(library, "import Card (Card)\n"+code+"\nf = Card:draw\n")
		if want == "" {
			if err == nil || !strings.Contains(err.Error(), "ambiguous") {
				t.Errorf("%s: got %v", code, err)
			}
		} else if err != nil || types.SchemeToString(p.typeOf(t, "f")) != want {
			t.Errorf("%s: want %s, got %v", code, want, err)
		}
	}
}

// --- Methods that only return the type ---

// Which impl a method uses follows from its type, wherever the type of the impl
// occurs in that.
func TestImplFromTheResult(t *testing.T) {
	const traits = `
trait Default a where
    def : a

impl Default Int where
    def = 0

impl Default String where
    def = ""

type Box a = Box a

impl Default (Box a) where
    def = Box def

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1

impl Parse Bool where
    parse _ = true

impl Parse [a] where
    parse s = [parse s]

unbox b =
    match b
        when Box x ->
            x
`
	for code, want := range map[string]string{
		// Decided by what is around it
		"x = def + 1":                                     "Int",
		"x = def ++ \"\"":                                 "String",
		"x = if parse \"\" then 1 else 2":                 "Int",
		"x : [[Int]]\nx = parse \"1\"":                    "[[Int]]",
		"x = unbox def + 1":                               "Int",
		"x =\n    let y = def\n    in (y + 1, y + 2)":     "(Int, Int)",
		"x =\n    let y = def\n    in (y + 1, y ++ \"\")": "error: (++) requires String, got Int",
		"x = y + 1\n\ny = def":                            "Int",
		// Decided by everyone who uses it
		"x : Default a => a\nx = def":                                "Default a => a",
		"x : Parse a => [a]\nx = [parse \"42\"]":                     "Parse a => [a]",
		"x s = [parse s, parse \"\"]":                                "Parse a => String -> [a]",
		"x _ = Box:def":                                              "Default b => a -> Box b",
		"x s = if parse s then Box def else def":                     "Default a => String -> Box a",
		"x : Default a => a\nx = y\n\ny : Default a => a\ny = def":   "Default a => a",
		"x s =\n    let y = parse s\n    in y + y":                   "(Parse a, Num a) => String -> a",
		"x s =\n    let y = parse s\n    in show y ++ z\n\nz = \"\"": "error: which impl of Parse 'parse' needs here: its type is String -> _",
		// Decided by nothing
		"x = def":            "error: which impl of Default 'def' needs here: its type is _, and nothing says what _ is. Say it in a signature of 'x', or write Type:def, such as Int:def",
		"x = parse \"42\"":   "error: which impl of Parse 'parse' needs here: its type is String -> _, and nothing says what _ is. Say it in a signature of 'x', or write Type:parse, such as Bool:parse",
		"x = [y]\n\ny = def": "error: nothing says what _ is. Say it in a signature of 'y', or write Type:def",
		// A signature of x would not help
		"x =\n    let y = def\n    in []":                         "error: nothing says what _ is. Write Type:def, such as Int:def",
		"x _ =\n    let y = def\n    in 1":                        "error: nothing says what _ is. Write Type:def, such as Int:def",
		"let (x, y) = (def, 1)":                                   "error: nothing says what _ is. Write Type:def, such as Int:def",
		"x = show def":                                            "error: which impl of Default 'def' needs here: its type is _, and nothing says what _ is",
		"x = show (parse \"1\")":                                  "error: which impl of Parse 'parse' needs here",
		"x = show (unbox def)":                                    "error: which impl of Default 'def' needs here: its type is Box _",
		"x = show (y \"\")\n\ny s = [parse s]":                    "error: which impl of Parse 'y' needs here: its type is String -> [_]",
		"x _ = y 1 def\n\ny n z = if n == 0 then show z else x n": "error: which impl of Default 'def' needs here",
		// Numbers are Ints, but then there has to be an impl for Int
		"x = show (parse \"1\" + parse \"2\")": "String",
		"x = show (first (Box (def + def)))\n\ntrait First a where\n    first : a -> a\n\nimpl First (Box a) where\n    first b = b\n\nimpl Show (Box a) where\n    show b = show (unbox b + unbox b)": "String",
	} {
		p, err := checkWith(nil, traits+"\n"+code+"\n")
		got := ""
		if err != nil {
			got = "error: " + err.Error()
		} else {
			got = types.SchemeToString(p.typeOf(t, "x"))
		}
		if problem, isError := strings.CutPrefix(want, "error: "); isError && (err == nil || !strings.Contains(got, problem)) || !isError && got != want {
			t.Errorf("%s\ngot %s\nwant %s", code, got, want)
		}
	}
}

func TestReturnPositionQualifiedFormAllowed(t *testing.T) {
	code := `
trait Default a where
    def : a

impl Default Int where
    def = 0

x = Int:def
`
	expectOK(t, "qualified def", code)
}

func TestReturnPositionArgDispatchStillAllowed(t *testing.T) {
	// Methods with the trait var in argument position keep working bare.
	code := `
f = show 42
g x = show x
`
	expectOK(t, "bare show", code)
}

func TestReturnPositionLocalShadowUnaffected(t *testing.T) {
	// A local binding shadowing a return-position method name is fine.
	code := `
trait Default a where
    def : a

f =
    let def = 5
    in def + 1
`
	expectOK(t, "shadowed def", code)
}
