package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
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
                when (Node a1 a2 a3) -> texts (interp(" ", a2 {Show a}, " ") :: (texts ("Node " :: done) a1)) a3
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
		{"order of many constructors", `
type T = A | B Int | C | D

x = compare A D
`, `
impl Ord T
    compare : T -> T -> Ordering =
        \x -> \y -> match x
            when A -> match y
                when A -> EQ
                when _ -> LT
            when D -> match y
                when D -> EQ
                when _ -> GT
            when _ -> let i : Int =
                match x
                    when A -> 0
                    when (B _) -> 1
                    when C -> 2
                    when D -> 3
            in let j : Int =
                match y
                    when A -> 0
                    when (B _) -> 1
                    when C -> 2
                    when D -> 3
            in if i =={Eq Int} j then (match x
                when (B a1) -> match y
                    when (B b1) -> compare[Int]{Ord Int} a1 b1
                when C -> match y
                    when C -> EQ) else (compare[Int]{Ord Int} i j)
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
		{"the shortest way", "type A = A B\n\ntype B = B C | None\n\ntype C = C A | Run (Int -> Int)\n\nx = eq (A None) (A None)",
			"A has no Eq, because the argument of its constructor A contains a function: A -> B -> C -> Run. Write an impl of Eq for C, or compare something else", 7},
		{"one of several arguments", "type Msg a = Click a | Run Int (a -> a)\n\nx = compare (Click 1) (Click 2)",
			"Msg Int has no Ord, because argument 2 of its constructor Run is a function. Write an impl of Ord for Msg, or compare something else", 3},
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
		{"a function", "x = eq next next", "no Eq instance for type Int -> Int, because functions cannot be compared", 1},
		{"a function as the argument of a type", "x = show (Box next)", "no Show instance for type Int -> Int, because functions cannot be shown", 1},
		// Inside of H, the function would be shown. But the impl for Box asks for more
		{"what a written impl needs", "type Odd a = Odd a\n\nimpl Show (Odd a) where\n    show b = match b when Odd x -> if compare x x == EQ then \"\" else \"\"\n\ntype H = H (Odd (Int -> Int))\n\nx = show (H (Odd next))",
			"H has no Show, because the argument of its constructor H contains a function, which has no Ord. Write an impl of Show for H, or show something else", 8},
		{"a signature", "same : Box a -> Box a -> Bool\nsame x y = eq x y", "the body of 'same' needs Eq a, but its signature does not say so. Change the signature to:\n\n    same : Eq a => Box a -> Box a -> Bool", 1},
		{"an impl in the wrong module", "import Pages.Home (Model)\n\nimpl Show Model where\n    show _ = \"\"",
			"an impl of Show for Model can only be in Pages.Home, the module of the type. The derived impl could already be in use there, and a program must not show a type in two ways", 3},
		{"an impl for a type of the standard library", "import Std:Maybe (Maybe)\n\nimpl Eq (Maybe a) where\n    eq _ _ = true",
			"an impl of Eq for Maybe a can only be in Std:Maybe, the module of the type. The derived impl could already be in use there, and a program must not compare a type in two ways. To compare it in another way, put it into a type of your own", 3},
		{"an impl for a built-in type", "impl Show Int where\n    show _ = \"\"", "Int already has an impl of Show, as all built-in types do, so there cannot be another one", 1},
		// These worked as long as == and ${...} looked at what is in a value
		{"an impl that is ==", "type T = T Int\n\nimpl Eq T where\n    eq a b = a == b",
			"in impl Eq T, 'eq' uses (==) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: every type has one that does that", 4},
		{"an impl that starts with <", "type T = T Int\n\nimpl Ord T where\n    compare a b = if not (b < a) then LT else GT",
			"in impl Ord T, 'compare' uses (<) for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: every type has one that does that", 4},
		{"an impl that is a string", "type T a = T a\n\nimpl Show (T a) where\n    show x =\n        let y = \"<${x}>\"\n        in y",
			"in impl Show T, 'show' uses ${...} for the values that it gets, and that is this impl again, so it would never end. Use what is in the values, or leave the impl out: every type has one that does that", 4},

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
		"impl Eq T where\n    eq a b = compare a b == EQ",
		"impl Ord T where\n    compare a b = if a == b then EQ else LT",
		"impl Show T where\n    show x = if eq x x then \"\" else \"${x}\"",
		"impl Show T where\n    show x = \n        match x\n            when T n rest -> \"${n} ${rest}\"\n            when End -> \"\"",
		"impl Eq T where\n    eq a b = \n        match (a, b)\n            when (T m x, T n y) -> m == n && x == y\n            when _ -> false",
	} {
		if _, err := checkWith(nil, "type T = T Int T | End\n\n"+code+"\n"); err != nil {
			t.Errorf("%v\n%s", err, code)
		}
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
