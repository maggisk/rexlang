package typechecker

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/types"
)

// TestInferredTypes checks programs that are right, and the types of some of
// their names.
func TestInferredTypes(t *testing.T) {
	tests := []struct {
		name string
		code string
		want map[string]string
	}{
		// --- Signatures -----------------------------------------------------
		{
			name: "signature types reach the body",
			code: `
type User = { name : String }
type Pet = { name : String }

viaParameter : User -> String
viaParameter u = u.name

viaIf : Bool -> User -> String
viaIf b = if b then (\u -> u.name) else (\u -> u.name)

viaMatch : Int -> User -> String
viaMatch n =
    match n
        when 0 ->
            \u -> u.name
        when _ ->
            \_ -> ""

viaLet : Int -> User -> String
viaLet n =
    let m = n + 1
    in \u -> u.name

viaList : [User -> String]
viaList = [\u -> u.name]

viaTuple : (Int, User -> String)
viaTuple = (1, \u -> u.name)

type Box a = Box a

viaConstructor : Box (User -> String)
viaConstructor = Box (\u -> u.name)

type Handlers = { run : User -> String }

viaField = Handlers { run = \u -> u.name }
`,
			want: map[string]string{"viaParameter": "User -> String"},
		},
		{
			name: "recursion uses the signature",
			code: `
type Nested a = Flat a | Nest (Nested [a])

depth : Nested a -> Int
depth n =
    match n
        when Flat _ ->
            0
        when Nest m ->
            1 + depth m
`,
			want: map[string]string{"depth": "Nested a -> Int"},
		},
		{
			name: "a signature can be narrower, and keeps its names",
			code: `
narrow : Int -> Int
narrow x = x

pair : k -> v -> (k, v)
pair k v = (k, v)
`,
			want: map[string]string{"narrow": "Int -> Int", "pair": "k -> v -> (k, v)"},
		},
		{
			name: "members of a recursive group with a signature are polymorphic in the group",
			code: `
twice : (a -> a) -> a -> a
twice f x = if even 0 then f (f x) else x

even n = if n == 0 then true else odd (twice (\x -> x - 1) (n + 1))

odd n = if n == 0 then false else twice not (even (n - 1))
`,
			want: map[string]string{"twice": "(a -> a) -> a -> a", "even": "Int -> Bool"},
		},

		// --- Order ----------------------------------------------------------
		{
			name: "declarations in any order",
			code: `
shown = show (wrap 1)

wrap x = Box (Other x)

impl Show (Box a) where
    show b = helper b

helper b =
    match b
        when Box x ->
            show x

type alias Alias a = Box a

impl Show (Other a) where
    show o =
        match o
            when Other x ->
                show x

type Box a = Box a

type Other a = Other a
`,
			want: map[string]string{"wrap": "a -> Box (Other a)", "helper": "Show a => Box a -> String", "shown": "String"},
		},
		{
			name: "only what really is recursive is inferred together",
			code: `
user f = (apply f 1, apply f 2)

apply f x = if even 1 then f x else f x

even n = if n == 0 then true else odd (n - 1)

odd n = if n == 0 then false else even (n - 1)

strings = apply (\s -> s ++ "") "x"
`,
			want: map[string]string{"apply": "(a -> b) -> a -> b", "strings": "String"},
		},
		{
			name: "local recursive groups",
			code: `
f x =
    let rec same y = y
        and even n = if n == 0 then same true else odd (n - 1)
        and odd n = if n == 0 then same false else even (same (n - 1))
    in (same "a", even x)
`,
			want: map[string]string{"f": "Int -> (String, Bool)"},
		},

		// --- Numbers --------------------------------------------------------
		{
			name: "arithmetic works on any number",
			code: `
add a b = a + b
half x = x / 2.0
next x = x + 1
negate x = -x
modulo a b = a % b
compareTwice x = x + x < x
`,
			want: map[string]string{
				"add":          "Num a => a -> a -> a",
				"half":         "Float -> Float",
				"next":         "Int -> Int",
				"negate":       "Num a => a -> a",
				"modulo":       "Int -> Int -> Int",
				"compareTwice": "(Num a, Ord a) => a -> Bool",
			},
		},
		{
			name: "what the use decides",
			code: `
import Std:List (foldl, map)

total xs = foldl (\a b -> a + b) 0.0 xs

scale : Float -> [Float] -> [Float]
scale by xs = xs |> map (\x -> x * by)

local x =
    let twice y = y + y
    in (twice 1, twice 1.5, twice x)
`,
			want: map[string]string{"total": "[Float] -> Float", "local": "Num a => a -> (Int, Float, a)"},
		},
		{
			name: "what nothing decides is an Int",
			code: `
shown = show (error "" + error "")

f _ =
    let ignored = error "" + error ""
    in "x"
`,
			want: map[string]string{"shown": "String", "f": "a -> String"},
		},
		{
			name: "the numbers of a local definition can belong to the outer one",
			code: `
f x =
    let g y = x + y
    in (g x, g)
`,
			want: map[string]string{"f": "Num a => a -> (a, a -> a)"},
		},

		// --- Traits ---------------------------------------------------------
		{
			name: "a local definition can need a trait of an outer variable",
			code: `
f x y =
    let g z = show x ++ show z
    in g y ++ g 1 ++ g "a"

h : Show a => a -> String
h x =
    let g _ = show x
    in g () ++ g 1
`,
			want: map[string]string{"f": "(Show a, Show b) => a -> b -> String"},
		},
		{
			name: "a trait method can need other traits",
			code: `
trait Pretty a where
    pretty : Show b => a -> b -> String

impl Pretty Int where
    pretty n b = show n ++ show b

f x = pretty 1 x
`,
			want: map[string]string{"f": "Show a => a -> String"},
		},

		{
			name: "what impls and their helpers need of each other",
			code: `
type Tree a = Leaf | Node (Forest a) a

type Forest a = Forest [Tree a]

impl Show (Tree a) where
    show t = treeText t

treeText t =
    match t
        when Leaf ->
            ""
        when Node f _ ->
            show f

impl Show (Forest a) where
    show f = forestText f

forestText f =
    match f
        when Forest [t] ->
            show t
        when _ ->
            ""

functions = show (Forest [Node (Forest []) (\x -> x)])
`,
			want: map[string]string{"treeText": "Tree a -> String", "forestText": "Forest a -> String"},
		},
		{
			name: "a helper needs what the impl it uses needs",
			code: `
type Two a b = Two a b

impl Ord (Two a b) where
    compare x y = order x y

impl Eq (Two a b) where
    eq x y = compare x y == EQ

order x y =
    match (x, y)
        when (Two a _, Two b _) ->
            compare a b

local xs ys =
    let same x y = eq (Two x 1) (Two y 2)
    in same xs ys && same 1 2
`,
			want: map[string]string{"order": "Ord a => Two a b -> Two a c -> Ordering", "local": "Ord a => a -> a -> Bool"},
		},

		{
			name: "impls that only a test imports",
			code: `
type Box a = Box a

impl Show (Box a) where
    show b = match b when Box x -> show x

test "t" =
    import Std:Maybe (Just)
    assert (show (Box (Just 1)) == "Just 1")

boxed x = show (Box x)
`,
			want: map[string]string{"boxed": "Show a => a -> String"},
		},

		// --- main -----------------------------------------------------------
		{
			name: "main can take any argument that fits",
			code: `
main args = if show args == "" then 0 else 1
`,
			want: map[string]string{"main": "Show a => a -> Int"},
		},

		// --- Types ----------------------------------------------------------
		{
			name: "aliases in any order",
			code: `
f : Pairs Int -> Names
f ps =
    match ps
        when [(_, name)] ->
            [name]
        when _ ->
            []

type alias Names = [Name]

type alias Pairs a = [Pair a Name]

type alias Pair a b = (a, b)

type alias Name = String
`,
			want: map[string]string{"f": "[(Int, String)] -> [String]"},
		},
		{
			name: "external types",
			code: `
external type Handle

external type Ref a

external make : a -> Ref a

external read : Ref a -> a

f x = read (make x) + 1
`,
			want: map[string]string{"make": "a -> Ref a", "f": "Int -> Int"},
		},
		{
			name: "imported types",
			code: `
import Std:Maybe as M
import Std:Map (Map, insert, empty)

f : M.Maybe Int -> Map String (M.Maybe Int)
f x = insert "x" x empty
`,
			want: map[string]string{"f": "Maybe Int -> Map String (Maybe Int)"},
		},

		// --- Records --------------------------------------------------------
		{
			name: "the record of a shared field can become known later",
			code: `
import Std:List (map)

type User = { name : String, age : Int }
type Pet = { name : String, kind : String }

names : [User] -> [String]
names us = us |> map (\u -> u.name)

byOtherField x = x.name ++ x.kind

local u =
    let name = u.name
    in (name, u.age)

rename x = { x | name = "", age = 1 }

renameLater x =
    let y = { x | name = "" }
    in y.kind
`,
			want: map[string]string{
				"byOtherField": "Pet -> String",
				"local":        "User -> (String, Int)",
				"rename":       "User -> User",
				"renameLater":  "Pet -> String",
			},
		},
		{
			name: "records with type parameters",
			code: `
type Pair a b = { fst : a, snd : b }

swap p = Pair { fst = p.snd, snd = p.fst }
update p = { p | fst = p.snd }
first : Pair a b -> a
first p =
    match p
        when Pair { fst = x } ->
            x
`,
			want: map[string]string{"swap": "Pair a b -> Pair b a", "update": "Pair a a -> Pair a a"},
		},

		// --- Comparing ------------------------------------------------------
		{
			name: "what can be compared",
			code: `
import Std:Process (Pid)

type Tag a = Tag Int
type Task = { run : Int, size : Float }

same x y = x == y

tags : Tag (Int -> Int) -> Bool
tags t = t == t

tasks : [Task] -> Bool
tasks ts = ts == ts && ts <= ts

smaller x y = [x] < [y]

impl Eq (Pid2 a) where
    eq _ _ = true

external type Pid2 a

pids : Pid2 (Int -> Int) -> Bool
pids p = p == p

-- The type of a local name is general too
elem x xs =
    let rec go ys =
        match ys
            when [y|rest] ->
                y == x || go rest
            when [] ->
                false
    in go xs

remove key pairs =
    match pairs
        when [(k, v)|rest] ->
            if k != key then (k, v) :: remove key rest else rest
        when [] ->
            []

both x y = x == y && x < y
`,
			want: map[string]string{
				"same":    "Eq a => a -> a -> Bool",
				"smaller": "Ord a => a -> a -> Bool",
				"elem":    "Eq a => a -> [a] -> Bool",
				"remove":  "Eq a => a -> [(a, b)] -> [(a, b)]",
				"both":    "(Eq a, Ord a) => a -> a -> Bool",
			},
		},

		// --- Actors ---------------------------------------------------------
		{
			name: "an actor takes one type of message, which its uses decide",
			code: `
import Std:Process (spawn, send, receive)

sink = spawn \me ->
    let _ = receive me
    in ()

first = send sink 1
`,
			want: map[string]string{"sink": "Pid Int"},
		},
		{
			name: "a function that creates actors works for any type",
			code: `
import Std:Process (spawn, send, receive)

start _ = spawn \me ->
    let _ = receive me
    in ()

a = send (start ()) 1
b = send (start ()) "x"
`,
			want: map[string]string{"start": "a -> Pid b"},
		},
		{
			name: "values that only hand out stay general, even if an actor made them",
			code: `
import Std:Process (spawn)

type Html msg = Text String | Button msg [Html msg] | Input (String -> msg)

component _ =
    let _ = spawn \_ -> ()
    in Text "x"

view = component ()

ints : Html Int
ints = view

strings : Html String
strings = view
`,
			want: map[string]string{"view": "Html a"},
		},
		{
			name: "methods that only return what they got stay general",
			code: `
import Std:List (map, sortWith)

shown = map show
sorted = sortWith compare
smaller = \x y -> if compare x y == LT then x else y
least = map (smaller 1)
`,
			want: map[string]string{"shown": "Show a => [a] -> [String]", "sorted": "Ord a => [a] -> [a]"},
		},
		{
			name: "functions that start actors and values that only hand something out stay general",
			code: `
import Std:Parallel (pmap)
import Std:Process (spawn)

log : String -> ()
log _ =
    let _ = spawn \_ -> ()
    in ()

pairs = pmap (\x -> (x, x))

describe x =
    let _ = log "x"
    in x

nothing =
    let _ = log "x"
    in []

a = (describe 1, describe "x")
b = (1 :: nothing, "x" :: nothing)
c = pairs [1]
`,
			want: map[string]string{"describe": "a -> a", "nothing": "[a]", "pairs": "[Int] -> [(Int, Int)]"},
		},
		{
			name: "trait methods with a type variable of their own are ordinary functions",
			code: `
trait Fold t where
    fold : (Int -> b -> b) -> b -> t -> b

trait Pretty a where
    pretty : Show b => a -> b -> String

trait Convert a where
    convert : a -> b -> (a, b)

impl Fold Int where
    fold f start n = f n start

impl Pretty Int where
    pretty _ x = show x

impl Convert Int where
    convert n =
        let both = \x -> (n, x)
        in both

count : Fold t => t -> Int
count = fold (\_ n -> n + 1) 0

total = fold (\x y -> x + y) 0

describe = pretty 1

pairUp = convert 1

a = (describe 1, describe "x", pairUp 1, pairUp "x")
`,
			want: map[string]string{"total": "Fold a => a -> Int", "describe": "Show a => a -> String", "pairUp": "a -> (Int, a)"},
		},
		{
			name: "what a trait and its impls are for is not what an actor is shared for",
			code: `
import Std:Process (Pid, spawn, send)

type Setter a = Setter (a -> ())
type Box a = Box a

trait Store t where
    setter : t -> Setter t

trait Next t where
    next : t -> t -> ()

start : () -> Pid a
start _ = spawn \_ -> ()

impl Next (Box a) where
    next _ =
        let p = start ()
        in \b -> match b when Box v -> send p v

apply f = \x -> f x

wrap : Store t => t -> Setter t
wrap = apply setter
`,
			want: map[string]string{"wrap": "Store t => t -> Setter t"},
		},
		{
			name: "applying functions without actors stays general",
			code: `
import Std:List (foldr, append)

flatten = foldr append []
a = flatten [[1]]
b = flatten [["x"]]
`,
			want: map[string]string{"flatten": "[[a]] -> [a]"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for name, want := range tt.want {
				if got := types.SchemeToString(getScheme(t, tt.code, name)); got != want {
					t.Errorf("%s : %s\nwant %s", name, got, want)
				}
			}
		})
	}
}

// A module can have its own types and traits with the names of built-in ones and
// those of the Prelude. They hide the others in this module, and are not the same.
func TestOwnNamesHideBuiltInOnes(t *testing.T) {
	for name, tt := range map[string]struct {
		code string
		want map[string]string
	}{
		"List": {`
type List a = Nil | Cons a (List a)

own = Cons 1 Nil

builtIn = [1]

both = (own, builtIn)
`, map[string]string{"own": "List Int", "builtIn": "[Int]", "both": "(Main.List Int, [Int])"}},
		"Int": {`
type Int = Int String

f : Int -> int
f _ = 1
`, map[string]string{"f": "Main.Int -> Int"}},
		"Tuple and Fun": {`
type Tuple a b = Tuple a b

type Fun = Fun

f t =
    match t
        when Tuple a b ->
            (a, b, Fun)
`, map[string]string{"f": "Tuple a b -> (a, b, Fun)"}},
		"Ordering": {`
type Ordering = Ascending | Descending

x = Ascending

y = compare 1 2
`, map[string]string{"x": "Ordering", "y": "Ordering"}},
		"Show": {`
trait Show a where
    show : a -> Int

impl Show Int where
    show n = n

size = show 1

text = "${1}"

f x = show x

member = Int:show
`, map[string]string{"size": "Int", "text": "String", "f": "Show a => a -> Int", "member": "Int -> Int"}},
		"Num": {`
trait Num a where
    zero : a -> a

impl Num String where
    zero _ = ""

f x = zero x

g x = x + x
`, map[string]string{"f": "Num a => a -> a", "g": "Num a => a -> a"}},
	} {
		t.Run(name, func(t *testing.T) {
			for definition, want := range tt.want {
				if got := types.SchemeToString(getScheme(t, tt.code, definition)); got != want {
					t.Errorf("%s : %s, want %s", definition, got, want)
				}
			}
		})
	}
}

// TestUnreachableArms checks the warnings for arms that never get a value.
func TestUnreachableArms(t *testing.T) {
	code := `
type P = { active : Bool, size : Int }

a x =
    match x
        when true -> 1
        when false -> 2
        when _ -> 3

b x =
    match x
        when [] -> 1
        when [1, _] -> 2
        when [1, 2] -> 3
        when [_|_] -> 4

c x =
    match x
        when P { active = true } -> 1
        when P { active = true, size = 3 } -> 2
        when P { size = 3 } -> 3
        when P { active = false } -> 4

d x =
    match x
        when ("a", _) -> 1
        when (_, 1) -> 2
        when ("b", 1) -> 3
        when _ -> 4
`
	var lines []int
	for _, w := range warningsOf(t, code) {
		if w.Todo || !strings.Contains(w.Msg, "unreachable") {
			t.Errorf("unexpected warning %+v", w)
		}
		lines = append(lines, w.Line)
	}
	if want := []int{8, 14, 20, 28}; !slices.Equal(lines, want) {
		t.Errorf("got warnings on lines %v, want %v", lines, want)
	}
}

func TestTodoWarning(t *testing.T) {
	ws := warningsOf(t, "f x = todo \"later\"\n\ng todo = todo\n\ntest \"t\" =\n    assert (todo \"x\")\n")
	if len(ws) != 2 || !ws[0].Todo || ws[0].Line != 1 || !ws[1].Todo || ws[1].Line != 6 {
		t.Errorf("got %+v", ws)
	}
}

// The types of a module do not depend on its tests. What nothing in the module
// decides stays undecided in a test.
func TestTestsDecideNoTypes(t *testing.T) {
	const code = `
import Std:Process (spawn, send, receive)

%ssink = spawn \_ -> ()

counter = spawn \me -> show (receive me + receive me)

type Box a = Box a

trait Size a where
    size : a -> Int

-- That this needs a number is only known after the definitions
impl Size (Box a) where
    size b =
        match b
            when Box x ->
                if x + x == x then 0 else 1

impl Show (Box a) where
    show b =
        match b
            when Box x ->
                show x

sizes = spawn \me -> size (Box (receive me))

texts = spawn \me -> show (Box (receive me))

total x = shown (x + 1)

shown x = show x

test "one" =
    import Std:List (map)
    let _ = [] |> map (send sink)
    let _ = send counter 2
    assert true

test "two" =
    import Other (twice)
    assert twice 2 == 4 && total 1 == "2"
`
	library := map[string]string{"Other": "import Main (double)\n\nexport\ntwice n = double n\n"}
	double := "\nexport\ndouble n = n * 2\n"
	p, err := checkWith(library, fmt.Sprintf(code, "")+double)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"sink": "Pid _", "counter": "Pid Int", "sizes": "Pid Int", "texts": "Pid _"} {
		if got := types.SchemeToString(p.typeOf(t, name)); got != want {
			t.Errorf("%s : %s, want %s", name, got, want)
		}
	}
	if _, err := checkWith(library, fmt.Sprintf(code, "export\n")+double); err == nil || !strings.Contains(err.Error(), "'sink' is not fully known") {
		t.Errorf("exported: got %v", err)
	}
	for _, use := range []string{`send sink "text"`, "send counter 1.5"} {
		_, err := checkWith(library, fmt.Sprintf(code, "")+double+"\ntest \"three\" =\n    let _ = "+use+"\n    assert true\n")
		if err == nil || diag.Of(err).Line != 48 {
			t.Errorf("%s: got %v", use, err)
		}
	}
}

// A module with a main has the same types whether the program starts with it, is
// tested or only looked at, and also if another module imports it.
func TestMainDecidesTheSameForAll(t *testing.T) {
	const start = `
import Std:Process (spawn, send, receive)

sink = spawn \me -> show (Box (receive me))

type Box a = Box a

impl Show (Box a) where
    show b =
        match b
            when Box x ->
                show x

type Secret = Secret

`
	for _, tt := range []struct {
		name, main, test string
		sink             string // its type, or "" if main cannot start a program
		starts           string // the error if a program starts there, or ""
	}{
		{"it passes its arguments on", "main args = let _ = send sink args in 0", "assert (main [\"a\"] == 0)", "Pid [String]", ""},
		{"it is exported", "export\nmain args = let _ = send sink args in 0", "assert true", "Pid [String]", ""},
		{"it needs a trait of its argument", "main args = let _ = (show args, send sink 1) in 0", "assert (main Nothing2 == 0)\n\ntype Nothing2 = Nothing2\n\nimpl Show Nothing2 where\n    show _ = \"\"", "Pid Int", ""},
		{"it is another function", "main n = let _ = send sink n in n + 1", "assert (main 1 == 2)", "Pid Int", "main must have type List String -> Int, got Int -> Int"},
		{"it does not fit, and nothing else decides", "main x = let _ = send sink x in \"\"", "assert true", "Pid _", "main must have type List String -> Int, got"},
		{"it is no function", "main = 1", "assert (main == 1)", "Pid _", "main has to be a function"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code := start + tt.main + "\n\ntest \"t\" =\n    " + tt.test + "\n"
			for _, starts := range []bool{false, true} {
				p, err := resolved(nil, code)
				if err != nil {
					t.Fatal(err)
				}
				result, err := Check(p, func(*resolve.Module) bool { return starts })
				if starts && tt.starts != "" {
					if err == nil || !strings.Contains(err.Error(), tt.starts) {
						t.Errorf("got %v", err)
					}
					continue
				}
				if err != nil {
					t.Fatalf("starts: %v: %v", starts, err)
				}
				checked := &checkedProgram{result, p.Entries[0]}
				if got := types.SchemeToString(checked.typeOf(t, "sink")); got != tt.sink {
					t.Errorf("starts: %v: sink : %s, want %s", starts, got, tt.sink)
				}
			}
		})
	}
	// The argument of this main has no impl of Show that it needs. Only a program
	// that starts with it would be wrong
	const needs = "trait Only a where\n    only : a -> Int\n\nimpl Only (Maybe2 a) where\n    only _ = 1\n\ntype Maybe2 a = No\n\nmain x = only x\n"
	p, err := resolved(nil, needs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Check(p, nil); err != nil {
		t.Error(err)
	}
	if _, err := Check(p, func(*resolve.Module) bool { return true }); err == nil || !strings.Contains(err.Error(), "main must have type List String -> Int, got Only a => a -> Int") {
		t.Errorf("got %v", err)
	}
	// A main that could start a program, if [String] had an impl that only shows late.
	// It is no reason to reject a library, whatever the function is called
	const late = `
import Std:Process (spawn, send, receive)

trait Size a where
    size : a -> Int

impl Size Int where
    size n = n

type Box a = Box a

impl Size (Box a) where
    size b =
        match b
            when Box x ->
                size x

sink = spawn \me -> size (Box (receive me))

NAME x = let _ = send sink x in 0

test "t" =
    assert true
`
	for _, name := range []string{"main", "go"} {
		for _, starts := range []bool{false, true} {
			p, err := resolved(nil, strings.Replace(late, "NAME", name, 1))
			if err != nil {
				t.Fatal(err)
			}
			result, err := Check(p, func(*resolve.Module) bool { return starts })
			if starts && name == "main" {
				if err == nil || !strings.Contains(err.Error(), "no Size instance for type [String]") {
					t.Errorf("it starts with main: got %v", err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			if got := types.SchemeToString((&checkedProgram{result, p.Entries[0]}).typeOf(t, "sink")); got != "Pid _" {
				t.Errorf("%s: sink : %s", name, got)
			}
		}
	}
	// Then another error is not about main either
	p, err = resolved(nil, strings.Replace(late, "NAME", "main", 1)+"\nexport\nother = spawn \\_ -> ()\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Check(p, nil); err == nil || !strings.Contains(err.Error(), "the type of 'other' is not fully known") {
		t.Errorf("got %v", err)
	}
	// Imported
	library := map[string]string{"Lib": "import Std:Process (spawn, send)\n\nexport\nsink = spawn \\_ -> ()\n\nmain args = let _ = send sink args in 0\n"}
	if _, err := checkWith(library, "import Lib (sink)\n\nimport Std:Process (send)\n\na = send sink [\"x\"]\n"); err != nil {
		t.Error(err)
	}
}
