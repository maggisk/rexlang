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

// --- Return-position rule ---

func TestReturnPositionBareCallRejected(t *testing.T) {
	code := `
trait Default a where
    def : a

impl Default Int where
    def = 0

x = def
`
	expectTypeMemberError(t, "bare return-position method", code,
		"cannot infer which impl of `def`", "return position", "Type:def")
}

func TestReturnPositionBareCallWithFunctionTypeRejected(t *testing.T) {
	// Trait var appears only in the return type of a function — still no
	// argument to dispatch on.
	code := `
trait Parse a where
    parse : String -> a

impl Parse Int where
    parse s = 0

x = parse "42"
`
	expectTypeMemberError(t, "bare parse", code,
		"cannot infer which impl of `parse`", "return position", "Type:parse")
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
