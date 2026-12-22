package typechecker

import (
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/types"
)

// TestDerivedImpls compares derived impls with what they should be.
func TestDerivedImpls(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"a record", `
type Card a = { id : Int, title : String, extra : a }

x = show (Card 1 "" true)
`, `
impl Show Card [a] (Show a)
    show : Card a -> String =
        \x -> match x
            when { id = a1, title = a2, extra = a3 } -> interp("Card { id = ", a1 {Show Int}, ", title = ", a2, ", extra = ", a3 {Show a}, " }")
`},
		{"only what is needed", `
type Box a = Box (Tag a)

type Tag a = Tag Int

x = show (Box (Tag 1)) ++ show (compare 1 2)
`, `
impl Show Tag [a]
    show : Tag a -> String =
        \x -> match x
            when (Tag a1) -> interp("Tag ", a1 {Show Int})
impl Show Box [a]
    show : Box a -> String =
        \x -> match x
            when (Box a1) -> interp("Box ", a1 {Show Tag[a]})
`},
		{"one that contains itself", `
type T a = Leaf | Node (T a) a (T a)

x = show (Node Leaf "" Leaf)
`, `
impl Show T [a] (Show a)
    show : T a -> String =
        \x -> let rec texts : [String] -> T a -> [String] =
            \done -> \v -> match v
                when Leaf -> "Leaf" :: done
                when (Node a1 a2 a3) -> let before : [String] =
                    texts ("Node " :: done) a1
                in texts (interp(" ", a2 {Show a}, " ") :: before) a3
        in joinReversed "" (texts [] x)
`},
		// What has the type itself comes last, also if it stands first
		{"equality", `
type T a = Leaf | Node (T a) a (List a)

x = eq (Node Leaf 1 []) Leaf
`, `
impl Eq T [a] (Eq a)
    eq : T a -> T a -> Bool =
        \x -> \y -> match x
            when Leaf -> match y
                when Leaf -> true
                when _ -> false
            when (Node a1 a2 a3) -> match y
                when (Node b1 b2 b3) -> if a2 =={Eq a} b2 then (if a3 =={Eq List[a]{Eq a}} b3 then (a1 =={Eq T[a]{Eq a}} b1) else false) else false
                when _ -> false
`},
		{"order of two constructors", `
type T = A Int Float | B

x = compare B B
`, `
impl Ord T
    compare : T -> T -> Ordering =
        \x -> \y -> match x
            when (A a1 a2) -> match y
                when (A b1 b2) -> match compare[Int]{Ord Int} a1 b1
                    when EQ -> compare[Float]{Ord Float} a2 b2
                    when order -> order
                when _ -> LT
            when B -> match y
                when B -> EQ
                when _ -> GT
`},
		{"order of constructors without arguments", `
type T = A | B | C

x = compare A C
`, `
impl Ord T
    compare : T -> T -> Ordering =
        \x -> \y -> let i : Int =
            position(x)
        in let j : Int =
            position(y)
        in compare[Int]{Ord Int} i j
`},
		{"equality of many constructors", `
type T = A | B Int | C | D Int String

x = eq A C
`, `
impl Eq T
    eq : T -> T -> Bool =
        \x -> \y -> if sameCtor(x, y) then (match x
            when (B a1) -> match y
                when (B b1) -> a1 =={Eq Int} b1
                when _ -> true
            when (D a1 a2) -> match y
                when (D b1 b2) -> if a1 =={Eq Int} b1 then (a2 =={Eq String} b2) else false
                when _ -> true
            when _ -> true) else false
`},
		{"order of many constructors", `
type T = A | B Int | C | D

x = compare A D
`, `
impl Ord T
    compare : T -> T -> Ordering =
        \x -> \y -> if sameCtor(x, y) then (match x
            when (B a1) -> match y
                when (B b1) -> compare[Int]{Ord Int} a1 b1
                when _ -> EQ
            when _ -> EQ) else (let i : Int =
            position(x)
        in let j : Int =
            position(y)
        in compare[Int]{Ord Int} i j)
`},
		// A written impl of the same module needs Ord for a Show, which is only known at the end
		{"what a written impl needs", `
type Outer a = Outer (Box a) (Pair a)

type Box a = Box a

type Pair a = { one : a }

impl Show (Box a) where
    show box =
        match box
            when Box x ->
                if compare x x == EQ then "" else ""

x = show (Outer (Box 1) (Pair 1))
`, `
impl Show Pair [a] (Show a)
    show : Pair a -> String =
        \x -> match x
            when { one = a1 } -> interp("Pair { one = ", a1 {Show a}, " }")
impl Show Outer [a] (Ord a, Show a)
    show : Outer a -> String =
        \x -> match x
            when (Outer a1 a2) -> interp("Outer ", a1 {Show Box[a]{Ord a}}, " ", a2 {Show Pair[a]{Show a}})
`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := checkWith(nil, tt.code)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, step := range p.Program.Entries[0].Steps {
				if step.Impl != nil && step.Impl.Derived {
					got += "\n" + step.Impl.String()
				}
			}
			if want := strings.TrimRight(tt.want, "\n"); got != want {
				t.Errorf("got%s\n\nwant%s", got, want)
			}
		})
	}
}

// TestDerivedImplsComeInTheirModule makes sure that an impl which a module has no use for is made
// once, in that module, and that every other one uses it.
func TestDerivedImplsComeInTheirModule(t *testing.T) {
	p, err := checkWith(map[string]string{
		"Types": "export type Box a = Box a\n\nexport type Pair = Pair (Box Int) (Box String)\n",
		"A":     "import Types (Box)\n\nexport\na = show (Box 1) ++ show (1, 2, 3)\n",
		"B":     "import Types (Pair, Box)\n\nexport\nb = show (Pair (Box 1) (Box \"\"))\n",
	}, "import A (a)\nimport B (b)\nimport Types (Pair, Box)\n\nc = eq (Pair (Box 1) (Box \"\")) (Pair (Box 1) (Box \"\"))\n\nd = a ++ b ++ show (1, 2, 3) ++ show (true, 1, \"\")\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range p.Program.Modules {
		for _, step := range m.Steps {
			if step.Impl != nil && step.Impl.Derived {
				got = append(got, m.ID.Path+": "+step.Impl.Trait.Name+" "+types.TypeToString(step.Impl.Scheme.Ty))
			}
		}
	}
	want := "Prelude: Show (a, b, c)\nTypes: Show Box a\nTypes: Show Pair\nTypes: Eq Pair\nTypes: Eq Box a"
	if strings.Join(got, "\n") != want {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
	if err := core.Verify(p.Program); err != nil {
		t.Error(err)
	}
}

// TestNoImpl checks what the errors say about types that cannot have an impl.
func TestNoImpl(t *testing.T) {
	const start = "type Config = { name : String, onClick : Int -> Int }\n\ntype Box a = Box a\n\nconfig = Config \"\" (\\x -> x)\n\nnext : Int -> Int\nnext n = n + 1\n\n"
	library := map[string]string{
		"Pages/Home": "export type Model = { click : Int -> Int }\n\nexport\nmodel = Model (\\x -> x)\n",
		"Secret": "import Std:Process (Pid)\n\nexport opaque type Handler = Hidden (Int -> Int) | Other\n\nexport opaque type Conf = { secret : Inner }\n\ntype Inner = { hook : [Pid Int] }\n\nexport type Open = Open Conf Int\n\n" +
			"export\nhandler = Other\n\nexport\nsame : Conf -> Bool\nsame _ = true\n",
		"A": "export type Pair = { x : Int, f : Int -> Int }\n",
		"B": "import A as A\n\nexport type Pair = { x : A.Pair, y : Int }\n",
	}
	for _, tt := range []struct {
		name, code, want string
		line             int // after start
	}{
		{"a field", "x = eq config config", "Config has no Eq, because its field onClick is a function. Write an impl of Eq for Config, or compare something else", 1},
		{"in a list", "x = eq [config] []", "Config has no Eq, because its field onClick is a function. Write an impl of Eq for Config, or compare something else", 1},
		{"Type:method", "x = Config:compare", "Config has no Ord, because its field onClick is a function. Write an impl of Ord for Config, or compare something else", 1},
		{"through another type", "type App = { n : Int, config : [Config] }\n\nx = eq (App 1 []) (App 1 [])",
			"App has no Eq, because its field config contains a function: App -> Config -> onClick. Write an impl of Eq for Config, or compare something else", 3},
		{"the shortest of two ways", "type A = { short : Short, long : Long }\n\ntype Long = Long Longer\n\ntype Longer = Longer Config\n\ntype Short = Short Config\n\nx a = eq a (A (Short config) (Long (Longer config)))",
			"A has no Eq, because its field short contains a function: A -> Short -> Config -> onClick. Write an impl of Eq for Config, or compare something else", 9},
		{"types in a circle", "type A = A B\n\ntype B = B C | None\n\ntype C = C A | Run (Int -> Int)\n\nx = eq (A None) (A None)",
			"A has no Eq, because the argument of its constructor A contains a function: A -> B -> C -> Run. Write an impl of Eq for C, or compare something else", 7},
		{"one of several arguments", "type Msg a = Click a | Run Int (a -> a)\n\nx = compare (Click 1) (Click 2)",
			"Msg Int has no Ord, because argument 2 of its constructor Run is a function. Write an impl of Ord for Msg, or compare something else", 3},
		{"through a type with an argument", "type App a = { config : Conf a, more : a }\n\ntype Conf a = Conf a (Run a)\n\ntype Run a = { run : Int -> a }\n\nx a = eq (App a 1) (App a 1)",
			"App Int has no Eq, because its field config contains a function: App -> Conf -> Run -> run. Write an impl of Eq for Run, or compare something else", 7},
		{"as the argument of a type", "type Holder = { box : Box (Int -> Int) }\n\nx h = eq (Holder h) (Holder h)",
			"Holder has no Eq, because its field box contains a function. Write an impl of Eq for Holder, or compare something else", 3},
		{"an external type", "import Std:Process (Pid)\n\ntype Room = { owner : Pid Int }\n\nx o = eq (Room o) (Room o)",
			"Room has no Eq, because its field owner is a value of the external type Pid. Write an impl of Eq for Room, or compare something else", 5},
		{"an external type alone", "import Std:Process (Pid)\n\nx : Pid a -> Bool\nx p = eq p p",
			"no Eq instance for type Pid a, because its values come from the host language and cannot be compared", 4},
		{"a type of the standard library", "import Std:Stream as S\n\nx = eq (S.fromList [1]) S.Empty",
			"Stream Int has no Eq, because argument 2 of its constructor Cons is a function. Compare something else", 3},
		{"a type of another module", "import Pages.Home (model)\n\nx = eq model model",
			"Model has no Eq, because its field click is a function. Write an impl of Eq for Model in Pages.Home, or compare something else", 3},
		// What is used first is checked first, but the first place in the source counts
		{"two places", "external type Handle\n\ntype A = A (Own Handle)\n\ntype B = B (Own Handle)\n\ntype Own a = Own a\n\nimpl Eq (Own a) where\n    eq x y = match (x, y) when (Own a, Own b) -> a == b\n\nx h = eq (B h) (B h) && y h\n\ny h = eq (A h) (A h) && z h\n\nz h = eq h (Own (handle h))\n\nhandle : Own Handle -> Handle\nhandle h = match h when Own x -> x",
			"B has no Eq, because the argument of its constructor B contains a value of the external type Handle. Write an impl of Eq for B, or compare something else", 12},
		// What is in an opaque type is nobody else's business
		{"an opaque type", "import Secret (handler)\n\nx = handler == handler", "Handler has no Eq, because it contains a function. Write an impl of Eq for Handler in Secret, or compare something else", 3},
		{"an opaque record deeper inside", "import Secret (Open)\n\ntype Holder = { open : Open }\n\nx : Holder -> Bool\nx h = h < h",
			"Holder has no Ord, because its field open contains a value of the external type Pid: Holder -> Open -> Conf. Write an impl of Ord for Conf in Secret, or compare something else", 6},
		{"an opaque type of this module", "opaque2 = eq (Hidden2 next) (Hidden2 next)\n\nexport opaque type Opaque2 = Hidden2 (Int -> Int)", "Opaque2 has no Eq, because the argument of its constructor Hidden2 is a function. Write an impl of Eq for Opaque2, or compare something else", 1},

		// Only what comes from the host language is of an external type
		{"a type without another trait", "trait Pretty a where\n    pretty : a -> String\n\ntype Color = Red\n\ntype W a = W a\n\nimpl Show (W a) where\n    show w = match w when W x -> pretty x\n\ntype T = T (W Color)\n\nx = show (T (W Red))",
			"T has no Show, because the argument of its constructor T contains a value of type Color, which has no Pretty. Write an impl of Pretty for Color, or show something else", 13},
		{"lists without another trait", "trait Pretty a where\n    pretty : a -> String\n\ntype W a = W a\n\nimpl Show (W a) where\n    show w = match w when W x -> pretty x\n\ntype T = { all : W [Int] }\n\nx = show (T (W []))",
			"T has no Show, because its field all contains a value of type [Int], which has no Pretty. Write an impl of Pretty for [a], or show something else", 11},
		{"an external type without another trait", "import Std:Process (Pid)\n\ntrait Pretty a where\n    pretty : a -> String\n\ntype W a = W a\n\nimpl Show (W a) where\n    show w = match w when W x -> pretty x\n\ntype T = { all : W (Pid Int) }\n\nx t = show (T t)",
			"T has no Show, because its field all contains a value of the external type Pid, which has no Pretty. Write an impl of Pretty for Pid a, or show something else", 13},

		{"types with one name", "import B as B\n\ntype Pair = { a : Int, b : B.Pair }\n\nx : Pair -> Bool\nx p = p == p",
			"Main.Pair has no Eq, because its field b contains a function: Main.Pair -> B.Pair -> A.Pair -> f. Write an impl of Eq for A.Pair in A, or compare something else", 6},
		{"a function", "x = eq next next", "no Eq instance for type Int -> Int, because functions cannot be compared", 1},
		{"a function as the argument of a type", "x = show (Box next)", "no Show instance for type Int -> Int, because functions cannot be shown", 1},
		// Inside of H, the function would be shown. But the impl for Box asks for more
		{"what a written impl needs", "type Odd a = Odd a\n\nimpl Show (Odd a) where\n    show b = match b when Odd x -> if compare x x == EQ then \"\" else \"\"\n\ntype H = H (Odd (Int -> Int))\n\nx = show (H (Odd next))",
			"H has no Show, because the argument of its constructor H contains a function, which has no Ord. Write an impl of Show for H, or show something else", 8},
		// The type is only known once the variables of the call are
		{"a function through a call", "text x = show (Box x)\n\nx = text [next]", "no Show instance for type Int -> Int, because functions cannot be shown", 3},
		{"an external type through a call", "import Std:Process (Pid)\n\nsame x = Box x == Box x\n\nisPid : Pid a -> Bool\nisPid _ = true\n\nx p = same [p] && isPid p",
			"no Eq instance for type Pid a, because its values come from the host language and cannot be compared", 8},
		{"a type that is no number", "type Color = Red\n\ntype W a = W a\n\nimpl Show (W a) where\n    show w = match w when W x -> let _ = x + x in \"w\"\n\ntype T = T (W Color)\n\nx = show (T (W Red))",
			"T has no Show, because the argument of its constructor T contains a value of type Color, which has no Num. Write an impl of Show for T, or show something else", 10},
		{"a signature", "same : Box a -> Box a -> Bool\nsame x y = eq x y", "the body of 'same' needs Eq a, but its signature does not say so. Change the signature to:\n\n    same : Eq a => Box a -> Box a -> Bool", 1},
		{"a method whose trait does not promise it", "trait Same a where\n    same : a -> b -> b -> Bool\n\nimpl Same Int where\n    same _ x y = x == y",
			"in impl Same Int, method 'same' needs Eq b, but the trait Same does not promise that. Change its type there to:\n\n    same : Eq b => a -> b -> b -> Bool", 5},
		{"an impl in the wrong module", "import Pages.Home (Model)\n\nimpl Show Model where\n    show _ = \"\"",
			"an impl of Show for Model can only be in Pages.Home, the module of the type. The derived impl could already be in use there, and a program must not show a type in two ways", 3},
		{"an impl for an external type in the wrong module", "import Std:Process (Pid)\n\nimpl Eq (Pid a) where\n    eq _ _ = true",
			"an impl of Eq for Pid a can only be in Std:Process, the module of the type: a program must not compare a type in two ways. To compare it in another way, put it into a type of your own", 3},
		{"an impl for an alias of a type of the standard library", "import Std:Maybe (Maybe)\n\ntype alias Name = Maybe Int\n\nimpl Show Name where\n    show _ = \"\"",
			"Name is a type alias for Maybe Int. An impl of Show for Maybe a can only be in Std:Maybe, the module of the type. The derived impl could already be in use there, and a program must not show a type in two ways. To show it in another way, put it into a type of your own", 5},
		{"an impl for an alias of a built-in type", "type alias Name = [Int]\n\nimpl Show Name where\n    show _ = \"\"", "Name is a type alias for [Int]. [a] already has an impl of Show, as all built-in types do, so there cannot be another one", 3},
		{"an impl for an alias of a type of this module", "type alias Name = Box Int\n\nimpl Show Name where\n    show _ = \"\"", "impl Show Name: Name is a type alias. Write the impl for the type it stands for: impl Show (Box a)", 3},
		{"an impl for a type of the standard library", "import Std:Maybe (Maybe)\n\nimpl Eq (Maybe a) where\n    eq _ _ = true",
			"an impl of Eq for Maybe a can only be in Std:Maybe, the module of the type. The derived impl could already be in use there, and a program must not compare a type in two ways. To compare it in another way, put it into a type of your own", 3},
		{"an impl for a built-in type", "impl Show Int where\n    show _ = \"\"", "Int already has an impl of Show, as all built-in types do, so there cannot be another one", 1},
		// These worked as long as == and ${...} looked at what is in a value
		{"order with an own Eq", "type T = T Int\n\nimpl Eq T where\n    eq _ _ = true\n\nx = T 1 < T 2",
			"T has no Ord, because it has an impl of Eq of its own, which a derived order could contradict. Write an impl of Ord for T, or compare something else", 6},
		{"order with an own Eq in a value", "type T = T Int\n\ntype Crate = { part : T }\n\nimpl Eq T where\n    eq _ _ = true\n\nx = compare (Crate { part = T 1 }) (Crate { part = T 2 })",
			"Crate has no Ord, because its field part is a value of type T, which has an impl of Eq of its own. Write an impl of Ord for T, or compare something else", 8},
		{"order with an own Eq that comes later", "type T a = T a\n\nx = compare [T 1] [T 2]\n\nimpl Eq (T a) where\n    eq _ _ = true",
			"T Int has no Ord, because it has an impl of Eq of its own, which a derived order could contradict. Write an impl of Ord for T, or compare something else", 3},
		{"an impl that is ==", "type T = T Int\n\nimpl Eq T where\n    eq a b = a == b",
			"in impl Eq T, 'eq' uses (==) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 4},
		{"an impl that starts with <", "type T = T Int\n\nimpl Ord T where\n    compare a b = if not (b < a) then LT else GT",
			"in impl Ord T, 'compare' uses (<) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 4},
		{"an impl that is a string", "type T a = T a\n\nimpl Show (T a) where\n    show x =\n        let y = \"<${x}>\"\n        in y",
			"in impl Show T, 'show' uses ${...} for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 4},
		{"== as the last way out", "type T = A Int | B\n\nimpl Eq T where\n    eq a b =\n        match (a, b)\n            when (A x, A y) ->\n                x == y + 1\n            when _ ->\n                a == b",
			"in impl Eq T, 'eq' uses (==) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 4},
		{"< in a branch", "type T = A Int | B\n\nimpl Ord T where\n    compare a b =\n        if a == b then\n            EQ\n        else if a <= b then\n            LT\n        else\n            GT",
			"in impl Ord T, 'compare' uses (<=) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 4},
		{"toString in show", "import Std:String (toString)\n\ntype T = A Int | B\n\nimpl Show T where\n    show x =\n        match x\n            when A n -> \"${n}\"\n            when _ -> \"a \" ++ toString x",
			"in impl Show T, 'show' uses 'toString' for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 6},
		{"println in show", "import Std:IO as IO\n\ntype T = A Int | B\n\nimpl Show T where\n    show x =\n        let _ = x |> IO.println\n        in \"\"",
			"in impl Show T, 'show' uses 'println' for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 6},
		{"the method itself", "type T = A Int | B\n\nimpl Eq T where\n    eq a b = if 1 == 2 then false else eq a b",
			"in impl Eq T, 'eq' uses 'eq' for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 4},
		{"== after &&", "type T = A Int | B\n\nimpl Eq T where\n    eq a b = 1 < 2 && a == b",
			"in impl Eq T, 'eq' uses (==) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 4},
		{"toString in a record", "import Std:String (toString)\n\ntype T = A Int | B\n\ntype Named = { name : String, short : Bool }\n\nimpl Show T where\n    show x =\n        let named = Named { name = toString x, short = true }\n        in named.name",
			"in impl Show T, 'show' uses 'toString' for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 8},
		{"toString in an update", "import Std:String (toString)\n\ntype T = A Int | B\n\ntype Named = { name : String, short : Bool }\n\nnone = Named \"\" true\n\nimpl Show T where\n    show x =\n        let named = { none | name = toString x }\n        in named.name",
			"in impl Show T, 'show' uses 'toString' for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: then T gets one that does that", 10},
		// Without this impl, these types would have none
		{"an impl that is ==, for a type with a function", "type Handler = { name : String, run : Int -> Int }\n\nimpl Eq Handler where\n    eq a b = a == b",
			"in impl Eq Handler, 'eq' uses (==) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values", 4},
		{"an impl that is ==, for a type with a function through an impl in the source", "type Handler = Handler (Boxed (Int -> Int))\n\nimpl Eq Handler where\n    eq a b = a == b\n\ntype Boxed a = Boxed a\n\nimpl Eq (Boxed a) where\n    eq a b = match (a, b) when (Boxed x, Boxed y) -> x == y",
			"in impl Eq Handler, 'eq' uses (==) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values", 4},
		{"an impl that is ==, for an external type", "external type Handle\n\nimpl Eq Handle where\n    eq a b = a == b",
			"in impl Eq Handle, 'eq' uses (==) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values", 4},

		// What is in ${...}
		{"a part of a string", "x =\n    \"a ${1} ${next} b\"", "no Show instance for type Int -> Int, because functions cannot be shown", 2},
		{"a part of a string over several lines", "x = \"\"\"\n    a ${1}\n    b ${[next]}\n    \"\"\"", "no Show instance for type Int -> Int, because functions cannot be shown", 3},
		{"a part that turns out to be a function later", "x f =\n    let text = \"${[f]}\"\n    in text ++ f 1", "no Show instance for type a -> b, because functions cannot be shown", 2},
		{"a part of a string, and a signature", "describe : a -> String\ndescribe x = \"<${x}>\"", "the body of 'describe' needs Show a, but its signature does not say so. Change the signature to:\n\n    describe : Show a => a -> String", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkWith(library, start+tt.code+"\n")
			if err == nil {
				t.Fatal("accepted")
			}
			d := diag.Of(err)
			if d.Msg != tt.want {
				t.Errorf("got  %s\nwant %s", d.Msg, tt.want)
			}
			if line := d.Line - strings.Count(start, "\n"); line != tt.line {
				t.Errorf("reported on line %d, want %d", line, tt.line)
			}
		})
	}
}

// TestImplsThatUseOperators has impls with operators for something else than the impl itself, or
// that do not get there each time.
func TestImplsThatUseOperators(t *testing.T) {
	for _, code := range []string{
		"impl Eq T where\n    eq a b = compare a b == EQ\n\nimpl Ord T where\n    compare _ _ = EQ",
		"impl Ord T where\n    compare a b = if a == b then EQ else LT",
		"isEnd x =\n    match x\n        when End -> true\n        when _ -> false\n\nimpl Eq T where\n    eq a b = isEnd a && isEnd b || isEnd b && b == a",
		"impl Eq T where\n    eq a b =\n        match (a, b)\n            when (End, End) -> true\n            when (T _ _, End) -> false\n            when (End, _) -> b == a\n            when (T m x, T n y) -> m == n && x == y",
		"impl Show T where\n    show x =\n        let later = \\_ -> \"${x}\"\n        in if eq x x then \"\" else later ()",
		"impl Show T where\n    show x = \n        match x\n            when T n rest -> \"${n} ${rest}\"\n            when End -> \"\"",
		"impl Eq T where\n    eq a b = \n        match (a, b)\n            when (T m x, T n y) -> m == n && x == y\n            when _ -> false",
	} {
		if _, err := checkWith(nil, "type T = T Int T | End\n\n"+code+"\n"); err != nil {
			t.Errorf("%v\n%s", err, code)
		}
	}
}

// Nothing decides what is in this list, so it has no impls. A test can nevertheless show and
// compare it, because that makes no difference.
func TestImplsForNothing(t *testing.T) {
	if _, err := checkWith(nil, `
type Box a = Box a

shown : Show a => [a] -> [a]
shown xs = xs

xs = shown []

test "nothing" =
    assert (xs == [])
    assert (show xs == "[]")
    assert (Box xs <= Box [])
    assert ("${(Box xs, 1)}" == "(Box [], 1)")
`); err != nil {
		t.Error(err)
	}
}

// If the main of a module could start a program, but nothing starts with it, and the module is
// only right without that, it is checked once more. The impls of the first time are gone then.
func TestDerivedImplsWhenMainDoesNotCount(t *testing.T) {
	p, err := resolved(nil, `
type T = T (Int, Bool)

text = show (T (1, true))

trait Label a where
    label : a -> Int

impl Label Int where
    label n = n + limit

-- With main, these are Ints, and then limit needs itself
xs = labelled []

labelled : Label a => [a] -> [a]
labelled ys = ys

limit = total xs

total ys =
    match ys
        when [y|_] ->
            label y
        when [] ->
            0

main args =
    match xs
        when [x|_] ->
            x
        when [] ->
            error "nothing"
`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Check(p, func(*resolve.Module) bool { return true }); err == nil || !strings.Contains(err.Error(), "the constant limit is defined through itself") {
		t.Errorf("as a program: %v", err)
	}
	result, err := Check(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.checks < 3 {
		t.Errorf("the module was not checked again: %d checks", result.checks)
	}
	if err := core.Verify(result.Program); err != nil {
		t.Error(err)
	}
}

// TestUsesOfImpls checks the types of functions that use impls for what they get.
func TestUsesOfImpls(t *testing.T) {
	p, err := checkWith(nil, `
type Box a = Box a

text x = "${x}"

texts x y = "${Box x} ${y ++ ""}"

number x = "${x + 1}"

both f x = "${f x}"
`)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"text":   "Show a => a -> String",
		"texts":  "Show a => a -> String -> String",
		"number": "Int -> String",
		"both":   "Show b => (a -> b) -> a -> String",
	} {
		if got := types.SchemeToString(p.typeOf(t, name)); got != want {
			t.Errorf("%s : %s, want %s", name, got, want)
		}
	}
}

// TestNeedsOfRandomDerivedImpls compares what derived impls need with the same worked out by the
// test. The types contain each other, with other arguments, and some have impls in the source
// that need other traits than their own. Whether the types are in the same module makes no
// difference, and neither does the order of the declarations.
func TestNeedsOfRandomDerivedImpls(t *testing.T) {
	possible, impossible := 0, 0
	for seed := range int64(400) {
		g := randomNeeds(rand.New(rand.NewSource(seed)))
		decls := g.declarations()
		var asks, wrong []string
		want := map[string]string{}
		for i := range g.types {
			for trait := range deriveTraits {
				name := fmt.Sprintf("ask%s%d", deriveTraits[trait], i)
				method := []string{"show v", "eq v v", "compare v v"}[trait]
				ask := fmt.Sprintf("%s v =\n    let _ = is%d v\n    in %s\n", name, i, method)
				if g.lacks[trait][i] {
					wrong = append(wrong, ask)
					continue
				}
				asks = append(asks, ask)
				want[name] = g.scheme(trait, i)
			}
		}
		possible, impossible = possible+len(asks), impossible+len(wrong)
		check := func(library map[string]string, code string) {
			t.Helper()
			p, err := checkWith(library, code)
			if err != nil {
				t.Fatalf("seed %d: %v\n%s", seed, err, strings.Join(decls, "\n")+code)
			}
			for name, want := range want {
				if got := types.SchemeToString(p.typeOf(t, name)); got != want {
					t.Fatalf("seed %d: %s : %s\nwant %s\n%s", seed, name, got, want, strings.Join(decls, "\n"))
				}
			}
		}
		for range 3 {
			all := slices.Concat(decls, asks)
			g.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
			check(nil, strings.Join(all, "\n"))
		}
		exported := map[string]string{"Types": strings.ReplaceAll("\n"+strings.Join(decls, "\n"), "\ntype ", "\nexport type ")}
		imports := "import Types ("
		for i := range g.types {
			imports += fmt.Sprintf("T%d, is%d, ", i, i)
			exported["Types"] += fmt.Sprintf("\nexport is%d\n", i)
		}
		imports = strings.TrimSuffix(imports, ", ") + ")\n"
		check(exported, imports+strings.Join(asks, "\n"))
		for _, ask := range wrong {
			for _, err := range []error{typecheck(strings.Join(decls, "\n") + "\n" + ask), func() error { _, err := checkWith(exported, imports+ask); return err }()} {
				if err == nil || !strings.Contains(err.Error(), " has no ") || !strings.Contains(err.Error(), " a function") && !strings.Contains(err.Error(), " has an impl of Eq of its own") {
					t.Fatalf("seed %d: got %v\n%s\n%s", seed, err, strings.Join(decls, "\n"), ask)
				}
			}
		}
	}
	if possible < 3000 || impossible < 200 {
		t.Errorf("too little was tested: %d impls, and %d that cannot be", possible, impossible)
	}
}

var deriveTraits = []string{"Show", "Eq", "Ord"}

// partType is a type in a value: a, b, a list, a pair, a function or Ti x y.
type partType struct {
	kind string // a, b, Int, list, pair, function or type
	of   int    // the i of Ti
	args []partType
}

func (p partType) String() string {
	switch p.kind {
	case "list":
		return "[" + p.args[0].String() + "]"
	case "pair":
		return "(" + p.args[0].String() + ", " + p.args[1].String() + ")"
	case "function":
		return "(Int -> Int)"
	case "type":
		return fmt.Sprintf("(T%d %s %s)", p.of, p.args[0], p.args[1])
	}
	return p.kind
}

// paramNeed is a trait that a or b has to have.
type paramNeed struct{ trait, param int }

type randomTypes struct {
	*rand.Rand
	types [][]partType // what is in a value
	// What the impls in the source need, by trait and type, or nil
	written [3][]map[paramNeed]bool
	// What all need, and whether one is missing because of a function, or for Ord because of an impl of Eq in the source
	needs [3][]map[paramNeed]bool
	lacks [3][]bool
}

func randomNeeds(r *rand.Rand) *randomTypes {
	g := &randomTypes{Rand: r}
	n := 1 + r.Intn(5)
	var part func(depth int) partType
	part = func(depth int) partType {
		kind := []string{"a", "b", "Int", "type", "type", "type", "list", "pair"}[r.Intn(8)]
		if depth == 0 && kind != "a" && kind != "b" {
			kind = "Int"
		}
		if r.Intn(25) == 0 {
			kind = "function"
		}
		p := partType{kind: kind, of: r.Intn(n)}
		for range map[string]int{"type": 2, "list": 1, "pair": 2}[kind] {
			p.args = append(p.args, part(depth-1))
		}
		return p
	}
	for range n {
		parts := make([]partType, r.Intn(4))
		for i := range parts {
			parts[i] = part(2)
		}
		g.types = append(g.types, parts)
	}
	for trait := range deriveTraits {
		for range n {
			var needs map[paramNeed]bool
			if r.Intn(4) == 0 {
				needs = map[paramNeed]bool{}
				for range r.Intn(3) {
					needs[paramNeed{r.Intn(3), r.Intn(2)}] = true
				}
			}
			g.written[trait] = append(g.written[trait], needs)
			g.needs[trait] = append(g.needs[trait], map[paramNeed]bool{})
			g.lacks[trait] = append(g.lacks[trait], false)
		}
	}
	for i := range g.types {
		g.lacks[2][i] = g.written[1][i] != nil && g.written[2][i] == nil
	}
	for changed := true; changed; {
		changed = false
		for trait := range deriveTraits {
			for i := range g.types {
				before, lacked := len(g.needs[trait][i]), g.lacks[trait][i]
				if g.written[trait][i] != nil {
					g.needs[trait][i] = g.written[trait][i]
				} else {
					for _, p := range g.types[i] {
						g.follow(trait, p, g.needs[trait][i], &g.lacks[trait][i])
					}
				}
				changed = changed || len(g.needs[trait][i]) != before || g.lacks[trait][i] != lacked
			}
		}
	}
	return g
}

// follow adds what a part of a value needs to have a trait.
func (g *randomTypes) follow(trait int, p partType, needs map[paramNeed]bool, lacks *bool) {
	switch p.kind {
	case "a", "b":
		needs[paramNeed{trait, int(p.kind[0] - 'a')}] = true
	case "function":
		*lacks = *lacks || deriveTraits[trait] != "Show"
	case "list", "pair":
		for _, arg := range p.args {
			g.follow(trait, arg, needs, lacks)
		}
	case "type":
		*lacks = *lacks || g.lacks[trait][p.of]
		for need := range maps.Clone(g.needs[trait][p.of]) {
			g.follow(need.trait, p.args[need.param], needs, lacks)
		}
	}
}

// scheme returns the type of a function that uses an impl.
func (g *randomTypes) scheme(trait, i int) string {
	var constraints []string
	for param := range 2 {
		for _, name := range []string{"Eq", "Ord", "Show"} { // sorted
			if g.needs[trait][i][paramNeed{slices.Index(deriveTraits, name), param}] {
				constraints = append(constraints, fmt.Sprintf("%s %c", name, 'a'+param))
			}
		}
	}
	ty := fmt.Sprintf("T%d a b -> %s", i, []string{"String", "Bool", "Ordering"}[trait])
	switch len(constraints) {
	case 0:
		return ty
	case 1:
		return constraints[0] + " => " + ty
	}
	return "(" + strings.Join(constraints, ", ") + ") => " + ty
}

func (g *randomTypes) declarations() []string {
	decls := []string{
		"useShow x = show x == \"\"\n",
		"useEq x = eq x x\n",
		"useOrd x = compare x x == EQ\n",
	}
	for i, parts := range g.types {
		// The impls in the source need something to use a and b for
		ty := fmt.Sprintf("type T%d a b = N%d", i, i)
		for _, p := range parts {
			ty += " " + p.String()
		}
		decls = append(decls, ty+"\n", fmt.Sprintf("is%d : T%d a b -> ()\nis%d _ = ()\n", i, i, i))
		for trait, name := range deriveTraits {
			if g.written[trait][i] == nil {
				continue
			}
			uses := ""
			for need := range 6 {
				if g.written[trait][i][paramNeed{need / 2, need % 2}] {
					uses += fmt.Sprintf("use%s (get%c%d v) && ", deriveTraits[need/2], "AB"[need%2], i)
				}
			}
			decls = append(decls, fmt.Sprintf("impl %s (T%d a b) where\n    %s v%s = if %strue then %s else %s\n", name, i,
				[]string{"show", "eq", "compare"}[trait], []string{"", " _", " _"}[trait], uses,
				[]string{`""`, "true", "EQ"}[trait], []string{`"-"`, "false", "LT"}[trait]))
		}
		decls = append(decls, fmt.Sprintf("getA%d : T%d a b -> a\ngetA%d _ = error \"\"\n", i, i, i), fmt.Sprintf("getB%d : T%d a b -> b\ngetB%d _ = error \"\"\n", i, i, i))
	}
	return decls
}

// A derived impl shows a function that is in a value. That must not make it possible to show a
// function anywhere else: in a module that is checked later, or in a test.
func TestNoImplForFunctionsAfterOneWasShown(t *testing.T) {
	const want = "no Show instance for type Int -> Int, because functions cannot be shown"
	library := map[string]string{
		"A": "export type H = H (Int -> Int)\n\nexport\na = show (H (\\x -> x))\n",
		"B": "export\nb = show (\\x -> x + 1)\n",
	}
	for _, imports := range []string{"import A (a)\nimport B (b)\n", "import B (b)\nimport A (a)\n"} {
		if _, err := checkWith(library, imports+"\nc = a ++ b\n"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", imports, err)
		}
	}
	for _, shown := range []string{"", "text = show (H inc)\n\n"} {
		for _, use := range []string{"show inc", "show [inc]", "\"${inc}\"", "show (H inc) ++ show (1, inc)"} {
			code := "type H = H (Int -> Int)\n\ninc x = x + 1\n\n" + shown + "test \"a function\" =\n    assert (" + use + " == \"\")\n"
			if _, err := checkWith(nil, code); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got %v\n%s", err, code)
			}
		}
	}
}

// What a test means does not depend on what the module around it uses: whether it is known
// already what an impl needs, or whether the module was checked twice.
func TestDerivedImplsThatOnlyATestUses(t *testing.T) {
	modules := map[string]string{
		"nothing else":                 "",
		"the module uses the impl":     "also = show (Wrap 1) ++ show (Just 1)\n\n",
		"the module was checked twice": "type Other a = Other a\n\ntext = id (\\x -> show (Other x))\n\nused = text 1\n\n",
		"both":                         "type Other a = Other a\n\ntext = id (\\x -> show (Other x))\n\nused = text 1\n\nalso = show (Wrap 1) ++ show (Just 1)\n\n",
	}
	for name, module := range modules {
		for _, tt := range []struct{ test, err string }{
			{"    let f = id (\\x -> show (Wrap x))\n    assert (f 1 == \"\")", ""},
			{"    let f = id (\\x -> show (Just x))\n    assert (f 1 == \"\")", ""},
			{"    let f = id (\\x -> show [Deep (Wrap x) None])\n    assert (f 1 == \"\")", ""},
			{"    let f = id (\\x -> show (Wrap x))\n    assert (f 1 == f \"\")", "'f' has one type for all uses, because the type needs Show"},
			{"    let f = id (\\x y -> Deep (Wrap x) None == Deep (Wrap y) None)\n    assert (f 1 1)\n    assert (f \"\" \"\")", "'f' has one type for all uses, because the type needs Eq"},
			{"    let f = id (\\x -> Left x 1)\n    assert (f 1 == f 2)\n    assert (f \"\" != f \"a\")", ""},
			{"    let same x = Left x 1 == Right 1 x\n    assert (same 1)\n    assert (same \"\")", ""},
			{"    assert (Left 1 next == Left 1 next)", "no Eq instance for type Int -> Int"},
		} {
			_, err := checkWith(nil, "import Std:Maybe (Just)\n\ntype Wrap a = Wrap a\n\ntype Deep a = Deep (Wrap a) (Maybe2 a)\n\ntype Maybe2 a = None | Some (Deep a)\n\ntype Two a b = Left a b | Right b a\n\nid x = x\n\nnext : Int -> Int\nnext n = n + 1\n\n"+module+
				"test \"t\" =\n"+tt.test+"\n")
			if tt.err == "" && err != nil || tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
				t.Errorf("%s: want %q, got %v\n%s", name, tt.err, err, tt.test)
			}
		}
	}
}

// An impl can need another one that gives a value, and then it matters which type that is for. An
// operator or a string has no name that the error could mention.
func TestOperatorsThatNeedAnUndecidedImpl(t *testing.T) {
	const start = `
trait Default a where
    default : a

impl Default Int where
    default = 0

type Wrap a = Wrap (Opt a)

type Opt a = None | Some a

getOr x =
    match x
        when None ->
            default
        when Some v ->
            v

impl Eq (Opt a) where
    eq x y = getOr x == getOr y

impl Ord (Opt a) where
    compare x y = compare (getOr x) (getOr y)

impl Show (Opt a) where
    show x = show (getOr x)

opt _ = None

`
	for _, tt := range []struct{ code, want string }{
		{"x = None == None", "cannot tell which impl of Default (==) needs here: it compares values of type Opt _, and nothing says what _ is. Use a definition at top level here, with a signature that says it"},
		{"x = [None] >= []", "cannot tell which impl of Default (>=) needs here: it compares values of type [Opt _], and nothing says what _ is. Use a definition at top level here, with a signature that says it"},
		{"x = Wrap None != Wrap None", "cannot tell which impl of Default (!=) needs here: it compares values of type Wrap _, and nothing says what _ is. Use a definition at top level here, with a signature that says it"},
		{"x = \"a ${opt 1}\"", "cannot tell which impl of Default ${...} needs here: it shows a value of type Opt _, and nothing says what _ is. Use a definition at top level here, with a signature that says it"},
		{"x = \"a ${None}\"", "cannot tell which impl of Default ${...} needs here: it shows a value of type Opt _, and nothing says what _ is. Use a definition at top level here, with a signature that says it"},
		{"x = eq None None", "cannot tell which impl of Default 'eq' needs here: its type is Opt _ -> Opt _ -> Bool, and nothing says what _ is"},
		{"x =\n    let y = None\n    in \"${y}\"", "cannot tell which impl of Default ${...} needs here: it shows a value of type Opt _, and nothing says what _ is. Use a definition at top level here, with a signature that says it"},
	} {
		_, err := checkWith(nil, start+tt.code+"\n")
		if err == nil || !strings.HasPrefix(diag.Of(err).Msg, tt.want) {
			t.Errorf("%s\ngot  %v\nwant %s", tt.code, err, tt.want)
		} else if line := diag.Of(err).Line - strings.Count(start, "\n"); line != strings.Count(tt.code, "\n")+1 {
			t.Errorf("%s\nreported on line %d", tt.code, line)
		}
	}
}
