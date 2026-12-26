package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
)

// TestEvidence compares typed trees with what they should be. The text of a tree
// has [types] and {evidence} after every name that needs them, see core.Binding.
func TestEvidence(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		// Both have constraints on the same two types, but in another order, and the
		// arguments swap places
		{"two constraints in a recursive group", `
ping n x y = if n == 0 then show x else pong (n - 1) y x

pong n a b = if n == 0 then (if compare a a == EQ then "e" else "n") else ping (n - 1) b a
`, `
let rec ping [a, b] (Show a, Ord b) : Int -> a -> b -> String =
    \n -> \x -> \y -> if n =={Eq Int} 0 then (show[a]{Show a} x) else (pong[b, a]{Ord b, Show a} (n -{Num Int} 1) y x)
and pong [a, b] (Ord a, Show b) : Int -> a -> b -> String =
    \n -> \a -> \b -> if n =={Eq Int} 0 then (if (compare[a]{Ord a} a a) =={Eq Ordering} EQ then "e" else "n") else (ping[b, a]{Show b, Ord a} (n -{Num Int} 1) b a)
`},
		{"two constraints on one type and one on another, three members", `
a n x y = if n == 0 then show x else b (n - 1) y x

b n x y = if n == 0 then show (compare y y == EQ) ++ show x else c (n - 1) x y

impl Show Bool2 where
    show _ = ""

type Bool2 = Yes

c n x y = if x == x then a n y (pick x) else ""

pick x = if compare x x == EQ then x else x
`, `
impl Show Bool2
    show : Bool2 -> String =
        \_ -> ""
let pick [a] (Ord a) : a -> a =
    \x -> if (compare[a]{Ord a} x x) =={Eq Ordering} EQ then x else x
let rec a [a, b] (Ord a, Show a, Eq b, Ord b, Show b) : Int -> a -> b -> String =
    \n -> \x -> \y -> if n =={Eq Int} 0 then (show[a]{Show a} x) else (b[b, a]{Eq b, Ord b, Show b, Ord a, Show a} (n -{Num Int} 1) y x)
and b [a, b] (Eq a, Ord a, Show a, Ord b, Show b) : Int -> a -> b -> String =
    \n -> \x -> \y -> if n =={Eq Int} 0 then ((show[Bool]{Show Bool} ((compare[b]{Ord b} y y) =={Eq Ordering} EQ)) ++ (show[a]{Show a} x)) else (c[a, b]{Eq a, Ord a, Show a, Ord b, Show b} (n -{Num Int} 1) x y)
and c [a, b] (Eq a, Ord a, Show a, Ord b, Show b) : Int -> a -> b -> String =
    \n -> \x -> \y -> if x =={Eq a} x then (a[b, a]{Ord b, Show b, Eq a, Ord a, Show a} n y (pick[a]{Ord a} x)) else ""
`},
		{"a type that only one member has", `
f n = g n []

g n xs = if n == 0 then show xs else f (n - 1)
`, `
let rec f : Int -> String =
    \n -> g[_]{Show _} n []
and g [a] (Show a) : Int -> [a] -> String =
    \n -> \xs -> if n =={Eq Int} 0 then (show[[a]]{Show List[a]{Show a}} xs) else (f (n -{Num Int} 1))
`},
		{"a number that only one member has", `
f n = g n (error "")

g n x = if n == 0 then x - x == x else f (n - 1)
`, `
let rec f : Int -> Bool =
    \n -> g[Int]{Eq Int, Num Int} n (error[Int] "")
and g [a] (Eq a, Num a) : Int -> a -> Bool =
    \n -> \x -> if n =={Eq Int} 0 then ((x -{Num a} x) =={Eq a} x) else (f (n -{Num Int} 1))
`},
		{"constraints that are known late", `
title x = label x

label x = show (Box x)

type Box a = Box a

impl Show (Box a) where
    show b = match b when Box x -> show x
`, `
impl Show Box [a] (Show a)
    show : Box a -> String =
        \b -> match b
            when (Box x) -> show[a]{Show a} x
let label [a] (Show a) : a -> String =
    \x -> show[Box a]{Show Box[a]{Show a}} (Box[a] x)
let title [a] (Show a) : a -> String =
    \x -> label[a]{Show a} x
`},
		{"a signature with another order, and recursion at another type", `
nested : (Show b, Ord a) => Int -> a -> b -> String
nested n x y = if compare x x == EQ then show y else nested (n - 1) [x] (y, y)
`, `
let rec nested [a, b] (Show b, Ord a) : Int -> a -> b -> String =
    \n -> \x -> \y -> if (compare[a]{Ord a} x x) =={Eq Ordering} EQ then (show[b]{Show b} y) else (nested[[a], (b, b)]{Show Tuple2[b, b]{Show b, Show b}, Ord List[a]{Ord a}} (n -{Num Int} 1) [x] (y, y))
`},
		{"local definitions", `
f x =
    let g z = show x ++ show z
    in g x ++ g 1
`, `
let f [a] (Show a) : a -> String =
    \x -> let g [b] (Show b) : b -> String =
        \z -> (show[a]{Show a} x) ++ (show[b]{Show b} z)
    in (g[a]{Show a} x) ++ (g[Int]{Show Int} 1)
`},
		{"local definitions that use each other, with a type from outside", `
f x =
    let rec
        even n y = if n == 0 then show y ++ show x else odd (n - 1) y 0
        and odd n y z = if n == z then "" else even (n - 1) y
    in even 3 "a" ++ odd 3 x 0
`, `
let f [a] (Show a) : a -> String =
    \x -> let rec even [b] (Show b) : Int -> b -> String =
        \n -> \y -> if n =={Eq Int} 0 then ((show[b]{Show b} y) ++ (show[a]{Show a} x)) else (odd[b]{Show b} (n -{Num Int} 1) y 0)
    and odd [c] (Show c) : Int -> c -> Int -> String =
        \n -> \y -> \z -> if n =={Eq Int} z then "" else (even[c]{Show c} (n -{Num Int} 1) y)
    in (even[String]{Show String} 3 "a") ++ (odd[a]{Show a} 3 x 0)
`},
		{"parts of let rec that do not use each other", `
f _ =
    let rec
        g n = if n == 0 then one else g (n - one)
        and one = 1
    in g 1
`, `
let f [a] : a -> Int =
    \_ -> let one : Int =
        1
    in let rec g : Int -> Int =
        \n -> if n =={Eq Int} 0 then one else (g (n -{Num Int} one))
    in g 1
`},
		{"constants that keep a constraint", `
least : Ord a => [a]
least = order []

order : Ord a => [a] -> [a]
order xs = if compare xs [] == EQ then xs else []

describe = pretty 1

trait Pretty a where
    pretty : Show b => a -> b -> String

impl Pretty Int where
    pretty n b = show n ++ show b

same = show 1
`, `
impl Pretty Int
    pretty [b] (Show b) : Int -> b -> String =
        \n -> \b -> (show[Int]{Show Int} n) ++ (show[b]{Show b} b)
let order [a] (Ord a) : [a] -> [a] =
    \xs -> if (compare[[a]]{Ord List[a]{Ord a}} xs []) =={Eq Ordering} EQ then xs else []
let least [a] (Ord a) : [a] = per use
    order[a]{Ord a} []
let describe [a] (Show a) : a -> String = per use
    pretty[Int, a]{Pretty Int, Show a} 1
let same : String =
    show[Int]{Show Int} 1
`},
		{"the type of a method's result", `
trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1

impl Parse [a] where
    parse s = [parse s, if Int:parse s == 1 then parse s else List:parse s |> first]

first xs =
    match xs
        when [x|_] ->
            x
        when _ ->
            error ""

type Pair a b = { one : a, two : b }

both s = Pair { one = parse s, two = [parse s + 1] }

total : String -> [[Int]]
total s =
    let pair = both s
    in if pair.one then [pair.two, parse s, [sum (parse s)]] else []

sum p = p.one + p.two

impl Parse (Pair a b) where
    parse s = Pair { one = parse s, two = parse s }

impl Parse Bool where
    parse _ = true
`, `
impl Parse Int
    parse : String -> Int =
        \_ -> 1
let first [a] : [a] -> a =
    \xs -> match xs
        when [x|_] -> x
        when _ -> error[a] ""
impl Parse List [a] (Parse a)
    parse : String -> [a] =
        \s -> [parse[a]{Parse a} s, if (parse[Int]{Parse Int} s) =={Eq Int} 1 then (parse[a]{Parse a} s) else ((parse[[a]]{Parse List[a]{Parse a}} s) |> first[a])]
impl Parse Pair [a, b] (Parse a, Parse b)
    parse : String -> Pair a b =
        \s -> Pair a b { one = parse[a]{Parse a} s, two = parse[b]{Parse b} s }
impl Parse Bool
    parse : String -> Bool =
        \_ -> true
let both [a] (Parse a) : String -> Pair a [Int] =
    \s -> Pair a [Int] { one = parse[a]{Parse a} s, two = [(parse[Int]{Parse Int} s) +{Num Int} 1] }
let sum [a] (Num a) : Pair a a -> a =
    \p -> p.one +{Num a} p.two
let total : String -> [[Int]] =
    \s -> let pair : Pair Bool [Int] =
        both[Bool]{Parse Bool} s
    in if pair.one then [pair.two, parse[[Int]]{Parse List[Int]{Parse Int}} s, [sum[Int]{Num Int} (parse[Pair Int Int]{Parse Pair[Int, Int]{Parse Int, Parse Int}} s)]] else []
`},
		{"a method that asks for another trait of its own type", `
trait Both a where
    both : (Show a, Ord b) => a -> b -> (a, b)

impl Both Int where
    both a b = (a, b)

impl Both [a] where
    both a b = (a, if show a == "" && compare b b == EQ then b else b)

f x = both [x] 1
`, `
impl Both Int
    both [b] (Ord b) : Int -> b -> (Int, b) =
        \a -> \b -> (a, b)
impl Both List [a] (Show a)
    both [b] (Ord b) : [a] -> b -> ([a], b) =
        \a -> \b -> (a, if if (show[[a]]{Show List[a]{Show a}} a) =={Eq String} "" then ((compare[b]{Ord b} b b) =={Eq Ordering} EQ) else false then b else b)
let f [a] (Show a) : a -> ([a], Int) =
    \x -> both[[a], Int]{Both List[a]{Show a}, Ord Int} [x] 1
`},
		{"numbers", `
half x = -x / 2.0

double x = x + x

f n = (double n, double 1.5, show (double (error "")))
`, `
let half : Float -> Float =
    \x -> (-{Num Float}x) /{Num Float} 2:Float
let double [a] (Num a) : a -> a =
    \x -> x +{Num a} x
let f [a] (Num a) : a -> (a, Float, String) =
    \n -> (double[a]{Num a} n, double[Float]{Num Float} 1.5:Float, show[Int]{Show Int} (double[Int]{Num Int} (error[Int] "")))
`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := checkWith(nil, tt.code)
			if err != nil {
				t.Fatal(err)
			}
			if got := treeText(p.Program.Entries[0]); strings.TrimSpace(got) != strings.TrimSpace(tt.want) {
				t.Errorf("got\n%s\nwant%s", got, tt.want)
			}
		})
	}
}

// treeText returns the definitions and impls of a module as text.
func treeText(m *core.Module) string {
	var b strings.Builder
	for _, step := range m.Steps {
		if step.Impl != nil {
			b.WriteString(step.Impl.String() + "\n")
			continue
		}
		b.WriteString(step.Group.String() + "\n")
	}
	for _, test := range m.Tests {
		b.WriteString("test " + test.Name + "\n    " + strings.ReplaceAll(test.String(), "\n", "\n    ") + "\n")
	}
	return b.String()
}

func TestEvidenceInTests(t *testing.T) {
	library := map[string]string{
		"Boxes": "export type Box a = Box a\n\nimpl Show (Box a) where\n    show b = match b when Box x -> show x\n",
	}
	p, err := checkWith(library, `
import Std:Process (spawn)

twice x = x + x

worker = spawn \_ -> ()

test "t" =
    import Boxes (Box)
    let f x = show (Box x)
    let (a, b) = (twice 1, twice 1.5)
    let _ = f a
    let g x = x
    assert f [b] == ""
    let _ = worker
    let last x = f x
`)
	if err != nil {
		t.Fatal(err)
	}
	const want = `
let twice [a] (Num a) : a -> a =
    \x -> x +{Num a} x
let worker : Pid _ =
    spawn[_, ()] (\_ -> ())
test t
    let f [a] (Show a) : a -> String =
        \x -> show[Box a]{Show Box[a]{Show a}} (Box[a] x)
    in match (twice[Int]{Num Int} 1, twice[Float]{Num Float} 1.5:Float)
        when (a, b) -> let _ : String =
            f[Int]{Show Int} a
        in let g [b] : b -> b =
            \x -> x
        in let _ : () =
            assert ((f[[Float]]{Show List[Float]{Show Float}} [b]) =={Eq String} "") {Show String}
        in let _ : Pid _ =
            worker
        in let last [c] (Show c) : c -> String =
            \x -> f[c]{Show c} x
        in ()
`
	if got := treeText(p.Program.Entries[0]); strings.TrimSpace(got) != strings.TrimSpace(want) {
		t.Errorf("got\n%s", got)
	}
}

// Evidence for a type in a type in a type can need the same thing again and again.
func TestEvidenceIsShared(t *testing.T) {
	library := map[string]string{"Box": `
export type Box a = Box a

impl Show (Box a) where
    show b = match b when Box x -> (if compare x x == EQ then show x else "")

impl Ord (Box a) where
    compare p q = match (p, q) when (Box x, Box y) -> (if show x == "" then compare x y else EQ)
`}
	const depth = 60 // written out, this would be 2^60 pieces
	code := "import Box (Box)\n\nx = show " + strings.Repeat("(Box ", depth) + "1" + strings.Repeat(")", depth) + "\n"
	if _, err := checkWith(library, code); err != nil {
		t.Fatal(err)
	}
}

// A trait can be one that only a test knows.
func TestTraitsOfTests(t *testing.T) {
	library := map[string]string{"Sized": "export trait Size a where\n    size : a -> Int\n\nimpl Size [a] where\n    size xs = match xs when [x|_] -> size x when _ -> 0\n"}
	library["Sized"] = strings.Replace(library["Sized"], "match xs when [x|_] -> size x when _ -> 0", "\n        match xs\n            when [x|_] ->\n                size x\n            when _ ->\n                0", 1)
	p, err := checkWith(library, "test \"t\" =\n    import Sized (size)\n    assert size [] == 0\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := treeText(p.Program.Entries[0]); !strings.Contains(got, "size[[_]]{Size List[_]{Size _}} []") {
		t.Errorf("got %s", got)
	}
}

// The program starts with main at the type of its arguments.
func TestEvidenceForMain(t *testing.T) {
	p, err := checkWith(nil, "main args = if show args == \"\" then 0 else 1\n")
	if err != nil {
		t.Fatal(err)
	}
	b := &core.Binding{Sym: p.Program.Start.Sym, Body: p.Program.Start}
	b.Scheme.Ty = p.Program.Start.Ty
	if got := b.String(); !strings.Contains(got, "main[[String]]{Show List[String]{Show String}}") {
		t.Errorf("got %s", got)
	}
}

// TestConstantsThatNeedImpls covers what a constant without a parameter can be. If
// its type keeps a constraint, it is worked out for each use.
func TestConstantsThatNeedImpls(t *testing.T) {
	const start = `
import Std:Process (Pid, spawn, send)

trait Make a where
    make : () -> a

impl Make Int where
    make _ = 1

impl Make String where
    make _ = ""

type Box a = Box a

impl Make (Box a) where
    make _ = Box (make ())

unbox b =
    match b
        when Box x ->
            x

log : String -> ()
log _ =
    let _ = spawn \_ -> ()
    in ()

`
	const first = 28
	for _, tt := range []struct {
		name, code string
		perUse     bool   // of x
		line       int    // of the error, or 0 if it is right
		want       string // in the error
	}{
		{"a function that happens to be a constant", "x = \\_ -> make ()", false, 0, ""},
		{"a partial application", "apply f _ = f ()\n\nx = apply make\n\ny = (x 1 + 1, x 1 ++ \"\")", true, 0, ""},
		{"a method as it is", "x = make\n\ny = (x () + 1, x () ++ \"\")", true, 0, ""},
		{"a value that has functions in it", "type Two a = { new : () -> a, text : a -> String }\n\nx = Two { new = make, text = show }\n\ny = (x.new () + 1, x.new () ++ \"\")", true, 0, ""},
		{"a constructor around such a value", "type F a = F (() -> a)\n\nx = F (\\_ -> make ())\n\ny = (f x + 1, f x ++ \"\")\n\nf v = match v when F g -> g ()", true, 0, ""},
		{"with a signature", "x : Make a => [a]\nx = [make ()]\n\ny = (x == [1], x == [\"\"])", true, 0, ""},
		{"without one it has one type", "x = [make ()]\n\ny = (x == [1], x == [\"\"])", false, 2, "left side is [Int] and the right side is [String]"},
		{"which its uses decide", "x = [make ()]\n\ny = x == [1]", false, 0, ""},
		{"or nothing", "x = [make ()]", false, 0, "which impl of Make 'make' needs"},
		{"a local one", "y n =\n    let x = make ()\n    in x + x + n", false, 0, ""},
		{"a local one with two types", "y _ =\n    let x = make ()\n    in (x + 1, x ++ \"\")", false, 2, "(++) requires String, got Int"},
		{"a constraint that only the impl shows", "x = unbox (make ())\n\ny = (x + 1, x ++ \"\")", false, 2, "(++) requires String, got Int"},
		{"the same with a parameter", "x _ = unbox (make ())\n\ny = (x () + 1, x () ++ \"\")", false, 0, ""},
		{"the same with a signature", "x : Make a => a\nx = unbox (make ())\n\ny = (x + 1, x ++ \"\")", true, 0, ""},

		// Those that can create actors
		{"an actor, and a function", "x =\n    let _ = log \"\"\n    in \\_ -> make ()\n\ny = (x () + 1, x () ++ \"\")", false, 4, "(++) requires String, got Int"},
		{"an actor, and the uses agree", "x =\n    let _ = log \"\"\n    in \\_ -> make ()\n\ny = x () + 1", false, 0, ""},
		{"an actor, and nothing that needs an impl", "x =\n    let _ = log \"\"\n    in []\n\ny = (x == [1], x == [\"\"])", false, 0, ""},
		{"an actor, and a signature", "x : Make a => [a]\nx =\n    let _ = log \"\"\n    in [make ()]", false, 0, "the signature of 'x' says that a can be any type with Make. Then 'x' is worked out again for each use, and each starts an actor of its own"},
		{"an actor, and a constraint that only the impl shows", "x =\n    let _ = log \"\"\n    in \\_ -> unbox (make ())\n\ny = (x () + 1, x () ++ \"\")", false, 4, "(++) requires String, got Int"},
		{"an actor of an impl", "trait Cell a where\n    cell : Pid a\n\nimpl Cell Int where\n    cell = spawn1\n\nimpl Cell String where\n    cell = spawn2\n\nspawn1 = spawn \\_ -> ()\n\nspawn2 = spawn \\_ -> ()\n\nx = cell\n\ny = (send x 1, send x \"\")", false, 15, "argument 2 of 'send' must be Int, but this is String"},
		{"an actor of an impl for each use", "trait Cell a where\n    cell : Pid a\n\nimpl Cell Int where\n    cell = spawn1\n\nimpl Cell String where\n    cell = spawn2\n\nspawn1 = spawn \\_ -> ()\n\nspawn2 = spawn \\_ -> ()\n\nx = 1\n\ny = (send cell 1, send cell \"\")", false, 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := checkWith(nil, start+tt.code+"\n")
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				for _, step := range p.Program.Entries[0].Steps {
					if step.Group == nil {
						continue
					}
					for _, b := range step.Group.Bindings {
						if b.Sym.Name == "x" && b.PerUse != tt.perUse {
							t.Errorf("per use: %v", b.PerUse)
						}
					}
				}
				return
			}
			if err == nil {
				t.Fatal("accepted")
			}
			if line := diag.Of(err).Line - first; line != tt.line && tt.line != 0 || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("on line %d of it, want %d: %v", line, tt.line, err)
			}
		})
	}
}
