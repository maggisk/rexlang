package typechecker

import (
	"slices"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/types"
)

// signatureImports are the first lines of all programs here.
const signatureImports = `import Std:List (map, foldl)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (Pid, spawn, receive, send)
import Std:IO (println)

`

// TestLocalSignatures has programs with signatures in a let, and the type that f has then. checkWith compares the whole tree
// with the rules.
func TestLocalSignatures(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"a function", "f x =\n    let\n        double : Int -> Int\n        double n = n * 2\n    in double x", "Int -> Int"},
		{"a constant", "f _ =\n    let\n        names : [String]\n        names = []\n    in names", "a -> [String]"},
		{"it decides a type", "f x =\n    let\n        same : Int -> Int\n        same y = y\n    in same x", "Int -> Int"},
		{"it is less general than it could be", "f x =\n    let\n        pair : a -> a -> (a, a)\n        pair y z = (y, z)\n    in pair x x", "a -> (a, a)"},
		{"it is as general as it can be", "f _ =\n    let\n        pair : a -> b -> (a, b)\n        pair y z = (y, z)\n    in (pair 1 \"\", pair \"\" true)", "a -> ((Int, String), (String, Bool))"},
		{"a general constant", "f _ =\n    let\n        none : [a]\n        none = []\n    in (1 :: none, \"\" :: none)", "a -> ([Int], [String])"},
		{"a constraint", "f _ =\n    let\n        text : Show a => a -> String\n        text x = show x\n    in text 1 ++ text true", "a -> String"},
		{"a constraint that nothing needs", "f _ =\n    let\n        text : Show a => a -> String\n        text x = \"\"\n    in text 1 ++ text true", "a -> String"},
		{"a constant with a constraint", "f _ =\n    let\n        text : Show a => a -> String\n        text = show\n    in text 1 ++ text true", "a -> String"},
		{"a constant with a constraint that does something", "f _ =\n    let\n        text : Show a => a -> String\n        text =\n            let println \"\"\n            in show\n    in text 1 ++ text true", "a -> String"},
		{"lines around it", "f x =\n    let\n        println \"a\"\n        double : Int -> Int\n        double n = n * 2\n        println \"b\"\n    in double x", "Int -> Int"},
		{"an alias, and a type of the module", "type alias Name = String\n\ntype Color = Red | Green\n\nf _ =\n    let\n        name : Name -> Color\n        name _ = Red\n    in name \"\"", "a -> Color"},
		{"a type of a module", "import Std:Map as M\n\nf _ =\n    let\n        m : M.Map String [Int]\n        m = M.empty\n    in m", "a -> Map String [Int]"},

		// --- let rec ---
		{"let rec", "f x =\n    let rec\n        go : Int -> Int\n        go n = if n > 9 then n else go (n + 1)\n    in go x", "Int -> Int"},
		{"let rec with a general type", "f x =\n    let rec\n        size : [a] -> Int\n        size xs =\n            match xs\n                when [] -> 0\n                when [_|rest] -> 1 + size rest\n    in size [x] + size [\"\"]", "a -> Int"},
		{"let rec with another type in its own body", "type Nested a = Flat a | Nest (Nested [a])\n\nf x =\n    let rec\n        depth : Nested a -> Int\n        depth n =\n            match n\n                when Flat _ -> 0\n                when Nest inner -> 1 + depth inner\n    in depth x", "Nested a -> Int"},
		{"let rec with another type and a constraint", "f _ =\n    let rec\n        nest : Show a => Int -> a -> String\n        nest n x = if n == 0 then show x else nest (n - 1) [x]\n    in nest 2 1 ++ nest 1 \"\"", "a -> String"},
		{"and, both with a signature", "f x =\n    let rec\n        even : Int -> Bool\n        even n = if n == 0 then true else odd (n - 1)\n    and\n        odd : Int -> Bool\n        odd n = if n == 0 then false else even (n - 1)\n    in even x", "Int -> Bool"},
		{"and, only the first with one", "f x =\n    let rec\n        a : Show b => b -> Int -> String\n        a y n = if n == 0 then show y else c y (n - 1)\n    and c y n = a y n\n    in a x 1 ++ c true 2", "Show a => a -> String"},
		{"and, only the second with one", "f x =\n    let rec c y n = a y n\n    and\n        a : Show b => b -> Int -> String\n        a y n = if n == 0 then show y else c [y] (n - 1)\n    in a x 1 ++ c true 2", "Show a => a -> String"},
		{"and, with one that nothing uses", "f x =\n    let rec\n        a : Int -> Int\n        a n = b n\n    and b n = n + 1\n    and\n        c : a -> a\n        c y = y\n    in a x", "Int -> Int"},
		{"and, with a constant", "f x =\n    let rec\n        a : Int -> Int\n        a n = n + size\n    and\n        size : Int\n        size = 3\n    in a x", "Int -> Int"},

		// --- Type variables of a signature around it ---
		{"one shared and one that both have", "f : a -> [b] -> [(a, b)]\nf x ys =\n    let\n        with : b -> (a, b)\n        with y = (x, y)\n    in map with ys", "a -> [b] -> [(a, b)]"},
		{"one shared and one of its own", "f : a -> (a, (a, Int))\nf x =\n    let\n        with : b -> (a, b)\n        with y = (x, y)\n    in with (with 1)", "a -> (a, (a, Int))"},
		{"a shared constant", "f : a -> a\nf x =\n    let\n        y : a\n        y = x\n    in y", "a -> a"},
		{"two levels up", "f : a -> a\nf x =\n    let\n        g : b -> a\n        g y =\n            let\n                h : (a, b)\n                h = (x, y)\n            in (\\(z, _) -> z) h\n    in g 1", "a -> a"},
		{"two levels up, without a signature between", "f : a -> a\nf x =\n    let\n        g y =\n            let\n                h : a -> a\n                h z = x\n            in h x\n    in g 1", "a -> a"},
		{"each has one of its own", "f _ =\n    let\n        g : a -> a\n        g x = x\n        h : a -> a\n        h x = x\n    in (g 1, h \"\")", "a -> (Int, String)"},
		{"no signature around it", "f x =\n    let\n        g : a -> a\n        g y = y\n    in (g 1, g x)", "a -> (Int, a)"},
		{"in a function without a signature", "f x =\n    let\n        g y =\n            let\n                h : a -> (a, a)\n                h z = (z, z)\n            in (h y, h 1)\n    in (g x, g \"\")", "a -> (((a, a), (Int, Int)), ((String, String), (Int, Int)))"},
		{"in a lambda", "f : [a] -> [(a, a)]\nf = map \\x ->\n    let\n        twice : (a, a)\n        twice = (x, x)\n    in twice", "[a] -> [(a, a)]"},
		{"a constraint of the outer one", "f : Show a => a -> String\nf x =\n    let\n        g : b -> String\n        g _ = show x\n        h : a -> String\n        h y = show y\n    in g 1 ++ g true ++ h x", "Show a => a -> String"},
		{"a constraint that both have", "f : Show a => a -> String\nf x =\n    let\n        g : (Show a, Show b) => b -> a -> String\n        g y z = show y ++ show z\n    in g 1 x ++ g true x", "Show a => a -> String"},
		{"let rec with a shared one", "f : a -> [b] -> [(a, b)]\nf x ys =\n    let rec\n        go : [b] -> [(a, b)]\n        go zs =\n            match zs\n                when [] -> []\n                when [z|rest] -> (x, z) :: go rest\n    in go ys", "a -> [b] -> [(a, b)]"},

		// --- Impls and tests ---
		{"in an impl", "type Box a = Box a\n\nimpl Show (Box a) where\n    show (Box x) =\n        let\n            one : a -> String\n            one y = show y ++ show x\n            two : Show b => b -> String\n            two = show\n        in one x ++ two 1\n\nf x = show (Box x)", "Show a => a -> String"},
		{"a variable of the method in the trait is not shared", "trait Fill t where\n    fill : t -> a -> [a]\n\ntype One = One\n\nimpl Fill One where\n    fill _ x =\n        let\n            twice : a -> [a]\n            twice y = [y, y]\n            _ = twice 1\n        in twice x\n\nf x = fill One x", "a -> [a]"},
		{"in a test", "f = 1\n\ntest \"t\" =\n    let\n        g : a -> [a]\n        g x = [x]\n    in assert (g 1 == [1] && g \"\" == [\"\"])\n    let rec\n        go : Int -> Int\n        go n = if n == 0 then n else go (n - 1)\n    assert go 3 == 0", "Int"},
		{"let rec at the top level", "let rec\n    f : Int -> Int\n    f n = g n\nand\n    g : Int -> Int\n    g n = f n\n", "Int -> Int"},

		// --- Actors ---
		{"an actor", "f _ =\n    let\n        cell : Pid Int\n        cell = spawn \\me -> let _ = receive me in ()\n    in send cell 1", "a -> ()"},
		{"an actor for the type around it", "f : a -> ()\nf x =\n    let\n        cell : Pid a\n        cell = spawn \\me -> let _ = receive me in ()\n    in send cell x", "a -> ()"},
		{"a function that starts actors", "f _ =\n    let\n        cell : () -> Pid a\n        cell _ = spawn \\me -> let _ = receive me in ()\n        send (cell ()) 1\n    in send (cell ()) \"\"", "a -> ()"},
	} {
		p, err := checkWith(nil, signatureImports+tt.code)
		if err != nil {
			t.Errorf("%s: %v\n%s", tt.name, err, tt.code)
			continue
		}
		if got := (types.Printer{}).Scheme(p.typeOf(t, "f")); tt.want != "" && got != tt.want {
			t.Errorf("%s: f is %s, want %s", tt.name, got, tt.want)
		}
	}
}

// The errors of signatures in a let. Lines are counted from the start of code.
func TestMistakesInLocalSignatures(t *testing.T) {
	const letsAny = ".\nThe signature lets a be any type, but "
	for _, tt := range []struct {
		name, code string
		line       int
		want       string
	}{
		{"another type", "f _ =\n    let\n        g : Int -> String\n        g n = n\n    in 1", 4,
			"type annotation mismatch for 'g': declared Int -> String, so this must be String, but it is Int"},
		{"another type of a constant", "f _ =\n    let\n        g : Int\n        g = \"\"\n    in 1", 4,
			"type annotation mismatch for 'g': declared Int but inferred String"},
		{"another use", "f _ =\n    let\n        g : Int -> Int\n        g n = n\n    in g \"\"", 5,
			"argument 1 of 'g' must be Int, but this is String"},
		{"more general than the definition", "f _ =\n    let\n        g : a -> a\n        g n = 1\n    in 1", 4,
			"type annotation mismatch for 'g': declared a -> a, so this must be a, but it is Int" + letsAny + "the code only works if it is Int"},
		{"two variables that have to be one", "f _ =\n    let\n        g : a -> b\n        g n = n\n    in 1", 4,
			"type annotation mismatch for 'g': declared a -> b, so this must be b, but it is a.\nThe signature lets a and b be different types, but the code only works if they are the same type"},
		{"the type of a parameter outside", "f x =\n    let\n        g : a -> a\n        g y = x\n    in g 1", 4,
			"type annotation mismatch for 'g': declared a -> a, so this must be a, but it is b" + letsAny + "this is also used elsewhere with one particular type"},
		{"a shared variable for what may have any type", "f x =\n    let\n        g : a -> Int\n        g y =\n            let\n                h : a -> Int\n                h z = 1\n            in h x\n    in g x", 8,
			"argument 1 of 'h' must be a, but this is b.\nThe signature of 'h' has the type variable a of a signature around it, so it means the same type there. With another name, it stands for any type"},
		{"a shared variable where a function is an argument", "import Std:List (map)\n\nf : a -> [Int]\nf x =\n    let\n        g : a -> Int\n        g y = 1\n    in map g [1]", 8,
			"list elements must all have the same type: expected a, got Int.\nThe signature of 'f' lets a be any type, but the code only works if it is Int"},
		{"a variable of its own in a signature inside of another", "f : a -> Int\nf x =\n    let\n        g : b -> b\n        g y = 1\n    in 1", 5,
			"type annotation mismatch for 'g': declared b -> b, so this must be b, but it is Int.\nThe signature of 'g' lets b be any type, but the code only works if it is Int"},
		{"variables of two signatures", "f : a -> Int\nf x =\n    let\n        g : b -> b\n        g y = x\n    in 1", 5,
			"type annotation mismatch for 'g': declared b -> b, so this must be b, but it is a.\nThe signatures let a and b be different types, but the code only works if they are the same type"},
		{"a missing constraint", "f _ =\n    let\n        g : a -> String\n        g y = show y\n    in g 1", 3,
			"the body of 'g' needs Show a, but its signature does not say so. Change the signature to:\n\n    g : Show a => a -> String"},
		{"a missing constraint in a recursive one", "f _ =\n    let rec\n        g : a -> String\n        g y = if true then show y else g y\n    in g 1", 3,
			"the body of 'g' needs Show a, but its signature does not say so. Change the signature to:\n\n    g : Show a => a -> String"},
		{"a missing constraint through one without a signature", "f _ =\n    let rec\n        g : a -> String\n        g y = h y\n    and h y = if true then show y else g y\n    in g 1", 3,
			"the body of 'g' needs Show a, but its signature does not say so. Change the signature to:\n\n    g : Show a => a -> String"},
		{"a missing constraint in a test", "test \"t\" =\n    let\n        g : a -> String\n        g y = show y\n    in assert g 1 == \"1\"", 3,
			"the body of 'g' needs Show a, but its signature does not say so. Change the signature to:\n\n    g : Show a => a -> String"},
		{"a missing constraint next to a shared variable", "f : a -> Int\nf x =\n    let\n        g : a -> b -> String\n        g _ y = show y\n    in 1", 4,
			"the body of 'g' needs Show b, but its signature does not say so. Change the signature to:\n\n    g : Show b => a -> b -> String"},
		{"a missing constraint of the shared variable", "f : a -> String\nf x =\n    let\n        g : a -> String\n        g y = show y\n    in g x", 1,
			"the body of 'f' needs Show a, but its signature does not say so. Change the signature to:\n\n    f : Show a => a -> String"},
		{"a constraint that the outer one does not have", "f : a -> String\nf x =\n    let\n        g : Show a => a -> String\n        g y = show y\n    in g x", 4,
			"the signature asks for Show a, but a is the same type as in the signature of 'f', which does not say so. Change the signature to:\n\n    f : Show a => a -> String"},
		{"several constraints that the outer one does not have", "f : Eq a => a -> b -> String\nf x _ =\n    let\n        g : (Show a, Eq a, Ord a, Show c) => a -> c -> String\n        g y _ = show y\n    in g x 1", 4,
			"the signature asks for Show a and Ord a, but a is the same type as in the signature of 'f', which does not say so. Change the signature to:\n\n    f : (Eq a, Ord a, Show a) => a -> b -> String"},
		{"a constraint of the next one around it", "f : a -> String\nf x =\n    let\n        g : a -> b -> String\n        g _ z =\n            let\n                h : Show b => b -> String\n                h y = show y\n            in h z\n    in g x 1", 7,
			"the signature asks for Show b, but b is the same type as in the signature of 'g', which does not say so. Change the signature to:\n\n    g : Show b => a -> b -> String"},
		{"a constraint of the variable of an impl", "type Box a = Box a\n\nimpl Show (Box a) where\n    show (Box x) =\n        let\n            g : Show a => a -> String\n            g y = show y\n        in g x", 6,
			"the signature asks for Show a, but a is a type variable of impl Show (Box a), where nothing says that: what a needs follows from the methods. Leave Show a out"},
		{"a constraint of nothing", "f : a -> Int\nf x =\n    let\n        g : Show a => Int\n        g = 1\n    in g", 4,
			"the signature asks for Show a, but there is no a in the type Int"},
		{"a shared variable at another type", "f : a -> Int\nf x =\n    let\n        g : a -> a\n        g y = y\n    in g 1", 6,
			"argument 1 of 'g' must be a, but this is Int.\nThe signature of 'g' has the type variable a of a signature around it, so it means the same type there. With another name, it stands for any type"},
		{"an unknown type", "f _ =\n    let\n        g : Colour\n        g = 1\n    in 1", 3, "unknown type 'Colour'"},
		{"an unknown trait", "f _ =\n    let\n        g : Shiny a => a -> a\n        g y = y\n    in 1", 3, "unknown trait 'Shiny'"},
		{"a type without its arguments", "f _ =\n    let\n        g : Maybe\n        g = Nothing\n    in 1", 3,
			"Maybe takes 1 type argument, but has none here. Write for example: Maybe a"},
		{"an actor for every type", "f _ =\n    let\n        cell : Pid a\n        cell = spawn \\me -> let _ = receive me in ()\n    in send cell 1", 3,
			"the signature of 'cell' says that a can be any type, but 'cell' is one actor, or something that uses one, and an actor works with one type. Write that type instead of a. If 'cell' is a function that starts actors, write out its parameters"},
		{"an actor for each use", "f _ =\n    let\n        cell : Show a => Pid a\n        cell = spawn \\me -> println (receive me)\n    in send cell 1", 3,
			"the signature of 'cell' says that a can be any type, but 'cell' is one actor, or something that uses one, and an actor works with one type. Write that type instead of a. If 'cell' is a function that starts actors, write out its parameters"},
		{"a constant through itself", "f _ =\n    let rec\n        g : Int\n        g = h 1\n    and\n        h : Int -> Int\n        h n = g\n    in g", 4,
			"the constant g is defined through itself: g -> h -> g. A constant cannot mention itself, not even inside a function. Give it a parameter: g _ = ..., and write g () where you use it"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := typecheck(signatureImports + tt.code)
			checkError(t, err, tt.line+5, tt.want)
		})
	}
}

// An actor that two local functions start in turns must not go to users with different types, although their signatures
// promise that nothing depends on the order in which they are checked.
func TestActorsOfLocalSignatures(t *testing.T) {
	const code = signatureImports + `f _ =
    let rec
        user : Int -> Int
        user n =
            let
                cell = make n
                send cell 1
                send cell ""
            in n
    and
        make : Int -> Pid a
        make n = if n > 9 then make (user n) else spawn \me -> let _ = receive me in ()
    in user 1
`
	checkError(t, typecheck(code), 13, "argument 2 of 'send' must be Int, but this is String")
}

// The tree says what a signature says: which type parameters there are, and which constraints.
func TestTreeOfLocalSignatures(t *testing.T) {
	p, err := checkWith(nil, signatureImports+`f : Show a => a -> [b] -> String
f x ys =
    let
        g : (Eq c, Show a) => c -> [b] -> a -> String
        g y z w = show w
        h : b -> b
        h y = y
    in g 1 (map h ys) x
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	core.Walk(p.binding(t, "f").Body, func(e core.Expr) bool {
		if let, ok := e.(*core.Let); ok {
			for _, b := range let.Group.Bindings {
				got = append(got, b.Sym.Name+" : "+types.SchemeToString(b.Scheme))
			}
		}
		return true
	})
	if want := []string{"g : Eq c => c -> [b] -> a -> String", "h : b -> b"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
