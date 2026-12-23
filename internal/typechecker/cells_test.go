package typechecker

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// The programs below create an actor and get it to a constant in a random way:
// returned, in a data type, through a function parameter, through a trait
// method, through helpers, some of them in another module. The constant is then
// used with one type of message, which is fine, or with two, which is not.

// actorProgram collects the definitions of such a program.
type actorProgram struct {
	r        *rand.Rand
	library  strings.Builder // the first definitions, in a module of their own
	main     strings.Builder
	current  *strings.Builder
	exported []string
	route    []string // the ways that were taken, for a message
	n        int
}

// define adds a definition, and for some its signature.
func (p *actorProgram) define(name, signature, rest string) {
	if p.current == &p.library {
		p.exported = append(p.exported, name)
		p.current.WriteString("export\n")
	}
	if signature != "" && p.r.Intn(2) == 0 {
		fmt.Fprintf(p.current, "%s : %s\n", name, signature)
	}
	fmt.Fprintf(p.current, "%s%s\n\n", name, rest)
}

// step defines something that uses maker, which is the name of a function of
// type () -> Pid a. It returns an expression of type Pid a that goes through the
// new definitions.
func (p *actorProgram) step(maker string) string {
	p.n++
	n := p.n
	name := func(s string) string { return fmt.Sprintf("%s%d", s, n) }
	exportType := func(names ...string) string {
		if p.current == &p.library {
			p.exported = append(p.exported, names...)
			return "export "
		}
		return ""
	}
	ways := []struct {
		name string
		run  func() string
	}{
		{"returned", func() string {
			p.define(name("get"), "() -> Pid a", fmt.Sprintf(" _ = %s ()", maker))
			return name("get") + " ()"
		}},
		{"partly applied", func() string {
			p.define(name("get"), "() -> Int -> Pid a", fmt.Sprintf(" _ =\n    let p = %s ()\n    in \\_ -> p", maker))
			return name("get") + " () 1"
		}},
		{"through a local function, maybe with a signature", func() string {
			signature := []string{"", "        own : () -> Pid b\n"}[p.r.Intn(2)]
			p.define(name("get"), "() -> Pid a", fmt.Sprintf(" _ =\n    let\n%s        own _ = %s ()\n    in own ()", signature, maker))
			return name("get") + " ()"
		}},
		{"through local functions that use each other", func() string {
			// With a signature, a function has a general type also for the one before it
			first := []string{"", "        first : Int -> Pid b\n"}[p.r.Intn(2)]
			second := []string{"    and second", "    and\n        second : Int -> Pid c\n        second"}[p.r.Intn(2)]
			p.define(name("get"), "() -> Pid a", fmt.Sprintf(" _ =\n    let rec\n%s        first n = if n == 0 then %s () else second (n - 1)\n%s n = if n == 0 then %s () else first (n - 1)\n    in first 1", first, maker, second, maker))
			return name("get") + " ()"
		}},
		{"in a data type", func() string {
			fmt.Fprintf(p.current, "%stype %s a = %s a\n\n", exportType(name("Box")), name("Box"), name("Box"))
			p.define(name("box"), fmt.Sprintf("() -> %s (Pid a)", name("Box")), fmt.Sprintf(" _ = %s (%s ())", name("Box"), maker))
			p.define(name("unbox"), fmt.Sprintf("%s a -> a", name("Box")), fmt.Sprintf(" b =\n    match b\n        when %s x ->\n            x", name("Box")))
			return fmt.Sprintf("%s (%s ())", name("unbox"), name("box"))
		}},
		{"in a list", func() string {
			p.define(name("list"), "() -> [Pid a]", fmt.Sprintf(" _ = [%s ()]", maker))
			p.define(name("first"), "[a] -> a", " xs =\n    match xs\n        when [x|_] ->\n            x\n        when [] ->\n            error \"\"")
			return fmt.Sprintf("%s (%s ())", name("first"), name("list"))
		}},
		{"in a constant function", func() string {
			p.define(name("pick"), "Int -> () -> Pid a", fmt.Sprintf(" =\n    \\_ -> \\u -> %s u", maker))
			return name("pick") + " 1 ()"
		}},
		{"passed to a function", func() string {
			p.define(name("with"), "(Pid a -> b) -> b", fmt.Sprintf(" f = f (%s ())", maker))
			return name("with") + " (\\p -> p)"
		}},
		{"passed to a function, its result in a list", func() string {
			p.define(name("with"), "(Pid a -> b) -> [b]", fmt.Sprintf(" f = [f (%s ())]", maker))
			p.define(name("first"), "[a] -> a", " xs =\n    match xs\n        when [x|_] ->\n            x\n        when [] ->\n            error \"\"")
			return fmt.Sprintf("%s (%s (\\p -> p))", name("first"), name("with"))
		}},
		{"made by a function that is passed along", func() string {
			p.define(name("apply"), "(a -> b) -> a -> b", " f x = f x")
			return fmt.Sprintf("%s %s ()", name("apply"), maker)
		}},
		{"through a trait method", func() string {
			fmt.Fprintf(p.current, "%strait %s t where\n    %s : t -> Pid b\n\n", exportType(name("make")), name("Make"), name("make"))
			fmt.Fprintf(p.current, "impl %s Int where\n    %s _ = %s ()\n\n", name("Make"), name("make"), maker)
			return name("make") + " 1"
		}},
		{"through a trait method for any type", func() string {
			fmt.Fprintf(p.current, "%strait %s t where\n    %s : t -> (Pid b -> c) -> c\n\n", exportType(name("give")), name("Give"), name("give"))
			fmt.Fprintf(p.current, "impl %s Int where\n    %s _ f = f (%s ())\n\n", name("Give"), name("give"), maker)
			p.define(name("via"), fmt.Sprintf("%s t => t -> Pid b", name("Give")), fmt.Sprintf(" t = %s t (\\p -> p)", name("give")))
			return name("via") + " 1"
		}},
		{"through an impl that the trait's type does not show", func() string {
			fmt.Fprintf(p.current, "%strait %s t where\n    %s : t -> t\n\n", exportType(name("renew")), name("Renew"), name("renew"))
			fmt.Fprintf(p.current, "%stype %s b = %s | %s (Pid b)\n\n", exportType(name("Opt"), name("None"), name("Some")), name("Opt"), name("None"), name("Some"))
			fmt.Fprintf(p.current, "impl %s (%s b) where\n    %s _ = %s (%s ())\n\n", name("Renew"), name("Opt"), name("renew"), name("Some"), maker)
			p.define(name("again"), fmt.Sprintf("%s t => t -> t", name("Renew")), fmt.Sprintf(" t = %s t", name("renew")))
			p.define(name("open"), fmt.Sprintf("%s b -> Pid b", name("Opt")), fmt.Sprintf(" o =\n    match o\n        when %s p ->\n            p\n        when %s ->\n            error \"\"", name("Some"), name("None")))
			renew := []string{name("again"), name("renew"), name("Opt") + ":" + name("renew")}[p.r.Intn(3)]
			return fmt.Sprintf("%s (%s %s)", name("open"), renew, name("None"))
		}},
	}
	ways = append(ways, struct {
		name string
		run  func() string
	}{"through a method that only says what it returns", func() string {
		fmt.Fprintf(p.current, "%strait %s t where\n    %s : () -> t\n\n", exportType(name("New"), name("new")), name("New"), name("new"))
		fmt.Fprintf(p.current, "%stype %s b = %s (Pid b)\n\n", exportType(name("Cell")), name("Cell"), name("Cell"))
		fmt.Fprintf(p.current, "impl %s (%s b) where\n    %s _ = %s (%s ())\n\n", name("New"), name("Cell"), name("new"), name("Cell"), maker)
		p.define(name("read"), fmt.Sprintf("%s b -> Pid b", name("Cell")), fmt.Sprintf(" c =\n    match c\n        when %s p ->\n            p", name("Cell")))
		fresh := []string{"new%d", "fresh%d", "(\\u -> new%d u)", name("Cell") + ":new%d"}[p.r.Intn(4)]
		if strings.HasPrefix(fresh, "fresh") {
			p.define(name("fresh"), fmt.Sprintf("%s t => () -> t", name("New")), fmt.Sprintf(" u = %s u", name("new")))
		}
		return fmt.Sprintf("%s (%s ())", name("read"), fmt.Sprintf(fresh, n))
	}})
	way := ways[p.r.Intn(len(ways))]
	p.route = append(p.route, way.name)
	return way.run()
}

// TestActorsHaveOneMessageType requires that every way to get an actor to two
// users with different types is rejected, and the same program with one type is
// not.
func TestActorsHaveOneMessageType(t *testing.T) {
	for seed := range int64(1500) {
		r := rand.New(rand.NewSource(seed))
		p := &actorProgram{r: r}
		p.current = &p.library
		steps := 1 + r.Intn(4)
		split := r.Intn(steps + 1) // how many are in the library
		if split == 0 {
			p.current = &p.main
		}
		switch r.Intn(4) {
		case 0:
			p.current.WriteString("external open : () -> Pid a\n\n")
			p.define("make", "() -> Pid a", " _ = open ()")
		case 1:
			p.current.WriteString("external openWith : (Pid a -> b) -> b\n\n")
			p.define("make", "() -> Pid a", " _ = openWith (\\p -> p)")
		default:
			p.define("make", "() -> Pid a", " _ =\n    spawn \\me ->\n        let _ = receive me\n        in ()")
		}
		maker, value := "make", "make ()"
		for i := range steps {
			if i == split {
				p.current = &p.main
			}
			value = p.step(maker)
			if i < steps-1 {
				maker = fmt.Sprintf("maker%d", i)
				p.define(maker, "() -> Pid a", fmt.Sprintf(" _ = %s", value))
			}
		}
		p.current = &p.main

		// The constant is the actor, or something that contains it
		kinds := []struct{ constant, use string }{
			{"%s", "send actor %s"},
			{"sender (%s)", "actor %s"},
			{"[%s]", "sendAll actor %s"},
			{"keep (%s)", "send (actor ()) %s"},
			{"(\\p -> { p | sent = 1 }) (Account { pid = %s, sent = 0 })", "send (accountPid actor) %s"},
		}
		kind := kinds[r.Intn(len(kinds))]
		constant := fmt.Sprintf(kind.constant, value)
		program := func(first, second string) string {
			a, b := fmt.Sprintf(kind.use, first), fmt.Sprintf(kind.use, second)
			source := "import Std:Process (Pid, spawn, send, receive)\n\n"
			if len(p.exported) > 0 {
				source += "import Library (" + strings.Join(p.exported, ", ") + ")\n\n"
			}
			source += p.main.String() + `
type Account a = { pid : Pid a, sent : Int }

accountPid : Account a -> Pid a
accountPid account = account.pid

sender p = \v -> send p v

keep p = \_ -> p

sendAll ps v =
    match ps
        when [] ->
            ()
        when [p|rest] ->
            let _ = send p v
            in sendAll rest v

`
			switch r.Intn(3) {
			case 0: // at top level
				return source + fmt.Sprintf("actor = %s\n\na = %s\n\nb = %s\n", constant, a, b)
			case 1: // in a function
				return source + fmt.Sprintf("f _ =\n    let actor = %s\n    in (%s, %s)\n", constant, a, b)
			}
			return source + fmt.Sprintf("test \"t\" =\n    let actor = %s\n    let _ = %s\n    let _ = %s\n    assert true\n", constant, a, b)
		}
		check := func(source string) error {
			library := map[string]string{
				"Library": "import Std:Process (Pid, spawn, send, receive)\n\n" + p.library.String(),
			}
			_, err := checkWith(library, source)
			return err
		}
		if source := program("1", "2"); check(source) != nil {
			t.Fatalf("seed %d: %v: rejected with one type: %v\n-- Library\n%s\n-- Main\n%s", seed, p.route, check(source), p.library.String(), source)
		}
		source := program("1", `"text"`)
		if err := check(source); err == nil {
			t.Fatalf("seed %d: %v: accepted with two types\n-- Library\n%s\n-- Main\n%s", seed, p.route, p.library.String(), source)
		} else if !strings.Contains(err.Error(), "String") || !strings.Contains(err.Error(), "Int") {
			t.Fatalf("seed %d: rejected for another reason: %v\n%s", seed, err, source)
		}
	}
}

// TestMentionsThatStartActors covers constants that keep a constraint. They are
// worked out again wherever they are mentioned, and the impl that they get there can
// start an actor, which then belongs to whatever mentions them.
func TestMentionsThatStartActors(t *testing.T) {
	const library = `
export trait New t where
    new : () -> t

-- The same function for each use that asks for one
export
once : New t => () -> t
once =
    let x = new ()
    in \_ -> x

export
again : New t => () -> t
again u = new u

export
plain : New t => () -> t
plain = new
`
	const main = `
import Std:Process (Pid, spawn, send)
import Library (New, new, once, again, plain)

type Cell b = Cell (Pid b)

start : () -> Cell b
start _ = Cell (spawn \_ -> ())

put c v =
    match c
        when Cell p ->
            send p v

impl New (Cell b) where
    new _ = start ()

f = VALUE

g : () -> Cell b
g = VALUE

two = (put (f ()) 1, put (f ()) TWO, put (g ()) 1, put (g ()) "")
`
	for _, tt := range []struct {
		value  string
		shared bool // the function always returns the same actor
	}{
		{"new", false},
		{"Cell:new", false},
		{"again", false},
		{`\u -> again u`, false},
		{`\u -> once u`, false}, // worked out for each call
		{"once", true},
		{"(once, 1) |> first", true},
		{"plain", true}, // it could do the same, as far as its type says
	} {
		source := strings.NewReplacer("VALUE", tt.value, "TWO", "2").Replace(main) + "\nfirst p =\n    let (a, _) = p\n    in a\n"
		unsigned := source[:strings.Index(source, "g :")] + "two = (put (f ()) 1, put (f ()) 2)\n" + source[strings.Index(source, "\nfirst"):]
		check := func(source string) error {
			_, err := checkWith(map[string]string{"Library": library}, source)
			return err
		}
		// Without a signature, the uses decide about the type of something shared
		if err := check(unsigned); err != nil {
			t.Errorf("%s: rejected with one type: %v", tt.value, err)
		}
		if err := check(strings.Replace(unsigned, "(f ()) 2", `(f ()) ""`, 1)); (err != nil) != tt.shared {
			t.Errorf("%s with two types: got %v", tt.value, err)
		}
		// A signature cannot say that it works for every type
		err := check(source)
		if (err != nil) != tt.shared || err != nil && !strings.Contains(err.Error(), "the signature of 'g' says that b can be any type") {
			t.Errorf("%s with a signature: got %v", tt.value, err)
		}
	}
}

// An impl without parameters must not create an actor: each mention would start one.
func TestImplsThatAreActors(t *testing.T) {
	for impl, want := range map[string]string{
		"impl Cell Int where\n    cell = start ()":                                     "in impl Cell Int, method 'cell' is worked out again for each use, and each starts an actor of its own, because it is one, or something that uses one. To share one, start it in a definition, cellOfInt = ..., and write cell = cellOfInt here. If each use should have its own, give 'cell' a parameter in the trait",
		"impl Cell Int where\n    cell = cellOfInt\n\ncellOfInt = start ()":            "",
		"impl New Int where\n    new =\n        let _ = start ()\n        in \\_ -> 1": "in impl New Int, method 'new' is worked out again for each use",
		"impl New Int where\n    new =\n        let _ = 2\n        in \\_ -> 1":        "",
		"impl New [a] where\n    new =\n        let _ = new2 ()\n        in \\_ -> []\n\nnew2 _ = Int:new ()\n\nimpl New Int where\n    new _ =\n        let _ = start ()\n        in 1": "in impl New List, method 'new' is worked out again for each use, and each starts an actor of its own, because it is one, or something that uses one (through the impl New Int)",
		"impl Cell (Box a) where\n    cell = start ()": "in impl Cell Box, method 'cell' starts an actor",
		// They start nothing before they have their argument
		"impl All Int where\n    all = pmap (\\n -> n + 1)":                                                "",
		"impl All Int where\n    all = pmap next\n\nnext n = n + 1":                                        "",
		"impl All Int where\n    all = later 1\n\nlater n xs =\n    let _ = start ()\n    in n :: xs":      "",
		"impl All Int where\n    all = now 1\n\nnow n =\n    let _ = start ()\n    in \\xs -> n :: xs":     "in impl All Int, method 'all' is worked out again for each use",
		"impl All Int where\n    all = pmap (now 1)\n\nnow n =\n    let _ = start ()\n    in \\x -> n + x": "in impl All Int, method 'all' is worked out again for each use",
		"impl New (Box a) where\n    new u = Box (start u)":                                                "",
		"impl New (Box a) where\n    new =\n        let b = Box (start ())\n        in \\_ -> b":           "in impl New Box, method 'new' starts an actor",
	} {
		_, err := checkWith(nil, `
import Std:Process (Pid, spawn)
import Std:Parallel (pmap)

type Box a = Box (Pid a)

trait All t where
    all : [t] -> [t]

trait Cell t where
    cell : Pid t

trait New t where
    new : () -> t

start : () -> Pid a
start _ = spawn \_ -> ()

`+impl+"\n")
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s\ngot %v", impl, err)
		}
	}
}

// TestExternalsThatGiveAccess checks which externals count as creating cells.
func TestExternalsThatGiveAccess(t *testing.T) {
	tests := []struct {
		ty   string
		want bool
	}{
		{"a -> Cell a", true},
		{"a -> (() -> a, a -> ())", true},
		{"a -> Ref a", true},
		{"(a -> b) -> Cell a", true},
		{"(Cell a -> b) -> b", true},
		{"((a -> ()) -> b) -> b", true},
		{"[Cell a -> b] -> b", true},
		{"Maybe (Cell a -> b) -> b", true},
		{"(Int, Cell a -> b) -> b", true},
		{"Use a b -> b", true},
		{"((b -> Cell a) -> b) -> b", true},
		{"Cell (a -> Int) -> Int", true}, // it can put a function into the cell
		{"Cell (Cell a) -> Int", true},
		{"(Ref (a -> Int) -> b) -> b", true},
		{"Grow (Cell a -> b) -> b", true},
		{"Give a b -> b", true},
		{"Int -> Perfect (Cell a)", true},

		{"Cell a -> a", false},
		{"Cell a -> a -> ()", false},
		{"Cell a -> Cell b -> a -> ()", false},
		{"Cell Int -> a -> a", false},
		{"Int -> Cell Int", false},
		{"(() -> a) -> a", false},
		{"(a -> a -> Int) -> [a] -> [a]", false},
		{"(a, a -> Int) -> Int", false},
		{"[a -> Int] -> [a] -> Int", false},
		{"Use Int b -> b", false},
		{"Tree a -> [a]", false},
		{"(((a -> Int) -> Int) -> Int) -> Int", false},
		{"Grow a -> Int", false},
		{"Perfect a -> Perfect a", false},
		{"Perfect (a -> Int) -> Int", false},
		{"This a -> That a -> Int", false},
	}
	for _, tt := range tests {
		p, err := resolved(nil, `
import Std:Maybe (Maybe)
external type Cell a
type Ref a = Ref Int
type Use a b = Use (Cell a -> b)
type Tree a = Leaf | Node (Tree a) a (Tree a)
type Perfect a = Zero a | Succ (Perfect (a, a))
type Grow a = Grow a (Grow [a]) (Grow (a, a)) | End
type This a = This (That a) (This [a]) | NoThis
type That a = That (This (a, a)) (That (That a)) | NoThat a
type Give a b = Give (Got a -> b)
type Got a = Got (Cell a)
external f : `+tt.ty)
		if err != nil {
			t.Fatal(err)
		}
		result, err := Check(p, nil)
		if err != nil {
			t.Fatalf("%s: %v", tt.ty, err)
		}
		f := p.Entries[0].Externals[0].Sym
		if got := result.bindings[f].makesCells != nil; got != tt.want {
			t.Errorf("%s: %v, want %v", tt.ty, got, tt.want)
		}
	}
}
