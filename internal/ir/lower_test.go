package ir_test

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/programtest"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/typechecker"
)

// lowerCode lowers a program and returns what it declares itself.
func lowerCode(t *testing.T, code string) *ir.Program {
	t.Helper()
	p := checked(t, map[string]string{"Main": code})
	prog := ir.Lower(p, false)
	if err := ir.Verify(prog); err != nil {
		t.Errorf("%v\n%s", err, ir.ProgramToString(prog))
	}
	main := p.Entries[0].ID
	prog.Decls = slices.DeleteFunc(prog.Decls, func(d ir.Decl) bool {
		switch d := d.(type) {
		case ir.DType:
			return d.Sym.Module != main
		case ir.DExternal:
			return d.Sym.Module != main
		case ir.DTrait:
			return d.Sym.Module != main
		case ir.DImpl:
			return d.Methods[0].Module != main
		case ir.DFuncs:
			return d.Funcs[0].Sym.Module != main
		case ir.DConst:
			return d.Sym.Module != main
		}
		return false
	})
	return prog
}

// checked returns the typed tree of a program.
func checked(t *testing.T, sources map[string]string) *core.Program {
	t.Helper()
	p, err := programtest.Resolve("native", sources)
	if err != nil {
		t.Fatal(err)
	}
	result, err := typechecker.Check(p, func(*resolve.Module) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return result.Program
}

func TestLowerLiteral(t *testing.T) {
	prog := lowerCode(t, "x = 42\n")
	if len(prog.Decls) != 1 {
		t.Fatalf("expected 1 decl, got %d", len(prog.Decls))
	}
	s := ir.DeclToString(prog.Decls[0])
	if !strings.Contains(s, "42") {
		t.Fatalf("expected 42, got: %s", s)
	}
}

func TestLowerBinop(t *testing.T) {
	prog := lowerCode(t, "x = 1 + 2\n")
	s := ir.ProgramToString(prog)
	// ANF: x = 1 Add 2
	if !strings.Contains(s, "1 Add 2") {
		t.Fatalf("expected binop in ANF, got:\n%s", s)
	}
}

func TestLowerNestedBinop(t *testing.T) {
	prog := lowerCode(t, "x = 1 + 2 + 3\n")
	s := ir.ProgramToString(prog)
	// Should have a let binding for the intermediate result
	if !strings.Contains(s, "let _t") {
		t.Fatalf("expected let binding for intermediate, got:\n%s", s)
	}
}

func TestLowerFunctionDef(t *testing.T) {
	prog := lowerCode(t, "f x = x + 1\n")
	s := ir.ProgramToString(prog)
	// Should contain a lambda
	if !strings.Contains(s, "\\x ->") || !strings.Contains(s, "\\") {
		t.Fatalf("expected lambda, got:\n%s", s)
	}
}

func TestLowerApp(t *testing.T) {
	prog := lowerCode(t, "f x = x\ny = f 42\n")
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "f[Int](42)") {
		t.Fatalf("expected the call f(42), got:\n%s", s)
	}
}

func TestLowerIf(t *testing.T) {
	prog := lowerCode(t, `
f x =
    if x then
        1
    else
        2
`)
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "if") && !strings.Contains(s, "then") {
		t.Fatalf("expected if/then, got:\n%s", s)
	}
}

func TestLowerMatch(t *testing.T) {
	prog := lowerCode(t, `
f x =
    match x
        when 0 ->
            1
        when _ ->
            2
`)
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "match") {
		t.Fatalf("expected match, got:\n%s", s)
	}
	if !strings.Contains(s, "when") {
		t.Fatalf("expected when arms, got:\n%s", s)
	}
}

func TestLowerList(t *testing.T) {
	prog := lowerCode(t, "xs = [1, 2, 3]\n")
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "[1, 2, 3]") {
		t.Fatalf("expected [1, 2, 3], got:\n%s", s)
	}
}

func TestLowerTuple(t *testing.T) {
	prog := lowerCode(t, "p = (1, 2)\n")
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "(1, 2)") {
		t.Fatalf("expected (1, 2), got:\n%s", s)
	}
}

func TestLowerLambda(t *testing.T) {
	prog := lowerCode(t, `f = \x -> x + 1`+"\n")
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "\\x ->") {
		t.Fatalf("expected lambda, got:\n%s", s)
	}
}

func TestLowerLetIn(t *testing.T) {
	prog := lowerCode(t, `
f x =
    let y = x + 1
    in y + 2
`)
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "let y") {
		t.Fatalf("expected let y binding, got:\n%s", s)
	}
}

func TestLowerNestedApp(t *testing.T) {
	// f (g x) should become: let t = g x in f t
	prog := lowerCode(t, `
f x = x
g x = x
y = f (g 1)
`)
	s := ir.ProgramToString(prog)
	// Should have a temporary for the inner application
	if !strings.Contains(s, "let _t") {
		t.Fatalf("expected temp binding for nested app, got:\n%s", s)
	}
}

func TestLowerTypeDecl(t *testing.T) {
	prog := lowerCode(t, "type Color = Red | Blue\n")
	s := ir.ProgramToString(prog)
	if !strings.Contains(s, "type Color") {
		t.Fatalf("expected type decl, got:\n%s", s)
	}
}

// Every variable has a symbol of its own, also if the source gives two of them
// one name.
func TestLowerKeepsVariablesApart(t *testing.T) {
	prog := lowerCode(t, `
f x =
    let x = x + 1
    in (x, \x -> x)
`)
	f := prog.Decls[0].(ir.DFuncs).Funcs[0]
	let := f.Body.(ir.ELet)
	inner := let.Body.(ir.ELet).Bind.(ir.CLambda)
	if used := let.Bind.(ir.CBinop).Left.(ir.AVar).Sym; used != f.Params[0].Sym {
		t.Error("the let uses another x than the parameter")
	}
	if result := inner.Body.(ir.EAtom).A.(ir.AVar).Sym; result != inner.Params[0].Sym || result == let.Sym || let.Sym == f.Params[0].Sym {
		t.Error("the inner x is not the parameter of the lambda")
	}
}

// What cannot run is left out: impls that nothing uses, methods of dictionaries included.
func TestShake(t *testing.T) {
	p := checked(t, map[string]string{
		"Main": `
import Lib (used)

type T = T

type U = U

impl Show T where
    show _ = helper

impl Show U where
    show _ = unusedHelper

impl Eq T where
    eq _ _ = true

helper = "T"

unusedHelper = "U"

unused = used 1

_ = effect T

effect x = show [x]

a x = b x

b x = a x

main _ = b 0
`,
		"Lib": "export\nused x = x\n",
	})
	prog := ir.Shake(ir.Lower(p, false))
	if err := ir.Verify(prog); err != nil {
		t.Error(err)
	}
	var got []string
	ir.Definitions(prog, func(s *symbol.Symbol, _ func(func(*symbol.Symbol))) { got = append(got, s.Name) })
	if want := "joinPairs joinReversed joinInOrder effect a b main helper"; strings.Join(got, " ") != want {
		t.Errorf("kept %v, want %s", got, want)
	}
	got = nil
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DTrait:
			got = append(got, "trait "+d.Sym.Name)
		case ir.DImpl:
			got = append(got, "impl "+d.Decl.Target.String())
		case ir.DDict:
			got = append(got, d.Sym.Name)
		case ir.DFuncs:
			if d.Funcs[0].Impl != nil {
				got = append(got, d.Funcs[0].Sym.Name)
			}
		}
	}
	if want := "trait Show, impl T, List:show, T:show, Show_T"; strings.Join(got, ", ") != want {
		t.Errorf("kept %s, want %s", strings.Join(got, ", "), want)
	}
}

// What is in a loop of many functions is only looked at once. Like the test for the checker
// (size_test.go there), this compares how much is allocated.
func TestShakeGrowsWithSize(t *testing.T) {
	allocated := func(n int) float64 {
		var code strings.Builder
		for i := range n {
			fmt.Fprintf(&code, "f%d n = if n == 0 then %d else f%d (n - 1)\n\n", i, i, (i+1)%n)
		}
		code.WriteString("main _ = f0 1\n")
		prog := ir.Lower(checked(t, map[string]string{"Main": code.String()}), false)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		ir.Shake(prog)
		runtime.ReadMemStats(&after)
		return float64(after.TotalAlloc - before.TotalAlloc)
	}
	small, large := allocated(500), allocated(2000)
	if large/small > 6 {
		t.Errorf("a loop of four times as many functions takes %.1f times as much", large/small)
	}
}

// The whole of what the package comment describes, as text.
func TestPrint(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"traits", `
trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1

impl Parse [a] where
    parse s = [parse s]

label : (Ord a, Show b) => a -> b -> String
label a b = if compare a a == EQ then show b else ""

least : Ord a => [a]
least = []

blocks x =
    let
        pairs = [[], []]
        describe = label [least, []]
        unused = label [x]
    in (pairs, describe x ++ describe 1, parse "" + 1, x + x)

main _ = 0
`, `
trait Parse = parse/1

impl Parse Int = Int:parse

impl Parse List [a] (Parse a) = List:parse

Int:parse = \_ -> 1

List:parse [a] (Parse a) = \{Parse_a} s -> let _t = Parse_a.parse[a](s)
in [_t]

label [a, b] (Ord a, Show b) = \{Ord_a, Show_b} a b -> let _t = Ord_a.compare[a](a, a)
in let _t = Ordering:eq(_t, EQ)
in if _t then
    Show_b.show[b](b)
else
    ""

least [a] (Ord a) = \{Ord_a} -> []

blocks [a, b] (Num a, Ord a, Show a) = \{Num_a, Ord_a, Show_a} x -> let pairs [d] = { let _t = []
in let _t = []
in [_t, _t] }
in let describe [c] (Show c) = \{Show_c} -> let _t = least[_]{Ord_Never}()
in let _t = []
in let _t = [_t, _t]
in label[[[_]], c]{Ord_List, Show_c}(_t, ..)
in let _t = describe[a]{Show_a}()
in let _t = _t x
in let _t = describe[Int]{Show_Int}()
in let _t = _t 1
in let _t = _t Concat _t
in let _t = Int:parse("")
in let _t = _t Add 1
in let _t = x Add{Num_a} x
in (pairs[b], _t, _t, _t)

main [a] = \_ -> 0
`},
		{"dictionaries", `
type Rose a = Rose a [Rose a]

impl Show (Rose a) where
    show r =
        match r
            when Rose x rest ->
                show x ++ show rest

-- one is made, outside of the function that is passed on, but not if n is 0
pick : (Show a, Eq a) => Int -> a -> [Int] -> String
pick n x ns =
    if n == 0 then
        show x
    else if n == 1 then
        both [x] [x]
    else
        each (\m -> both [x] [m]) ns

both : (Show a, Show b) => a -> b -> String
both x y = show x ++ show y

each f ns =
    match ns
        when [] ->
            ""
        when [n|rest] ->
            f n ++ each f rest

-- polymorphic recursion needs another one for each call
nest : Show a => Int -> a -> String
nest n x = if n == 0 then show x else nest (n - 1) [x]

-- here it is the same in each round
rounds : Show a => Int -> a -> String -> String
rounds n x text = if n == 0 then text else rounds (n - 1) x (text ++ both [x] 1)

main _ = 0
`, `
impl Show Rose [a] (Show a) = Rose:show

Rose:show [a] (Show a) = \{Show_a} r -> match r
  when Rose x rest ->
    let _t = Show_a.show[a](x)
in dict Show_Rose = impl Show Rose{Show_a}
in let _t = List:show[Rose a]{Show_Rose}(rest)
in _t Concat _t

pick [a] (Show a, Eq a) = \{Show_a, Eq_a} n x ns -> let _t = n Eq 0
in if _t then
    Show_a.show[a](x)
else
    let _t = n Eq 1
in dict Show_List = impl Show List{Show_a}
in if _t then
      let _t = [x]
in let _t = [x]
in both[[a], [a]]{Show_List, Show_List}(_t, _t)
  else
      let _t = \m -> let _t = [x]
in let _t = [m]
in both[[a], [Int]]{Show_List, Show_List}(_t, _t)
in each[Int](_t, ns)

both [a, b] (Show a, Show b) = \{Show_a, Show_b} x y -> let _t = Show_a.show[a](x)
in let _t = Show_b.show[b](y)
in _t Concat _t

each [a] = \f ns -> match ns
  when [] ->
    ""
  when [n | rest] ->
    let _t = f n
in let _t = each[a](f, rest)
in _t Concat _t

loop nest [a] (Show a) = \{Show_a} n x -> let _t = n Eq 0
in if _t then
    Show_a.show[a](x)
else
    let _t = n Sub 1
in let _t = [x]
in dict Show_List = impl Show List{Show_a}
in jump nest[[a]]{Show_List}(_t, _t)

loop rounds [a] (Show a) = \{Show_a!} n x! text -> dict Show_List = impl Show List{Show_a}
in let _t = n Eq 0
in if _t then
    text
else
    let _t = n Sub 1
in let _t = [x]
in let _t = both[[a], Int]{Show_List, Show_Int}(_t, 1)
in let _t = text Concat _t
in jump rounds[a]{Show_a}(_t, x, _t)

main [a] = \_ -> 0
`},
		{"a dictionary that one place makes for two", `
f : Show a => Bool -> a -> String
f b x = (if b then g [x] else "") ++ g [x]

g : Show a => a -> String
g x = show x

main _ = 0
`, `
f [a] (Show a) = \{Show_a} b x -> dict Show_List = impl Show List{Show_a}
in let _t = if b then
      let _t = [x]
in g[[a]]{Show_List}(_t)
  else
      ""
`},
		{"tail calls", `
isEven n = if n == 0 then true else isOdd (n - 1)

isOdd n = n != 0 && isEven (n - 1)

notInTheLoop n = isEven n

-- go is a part of count, and so is next, which goes back to the start of it
count n acc =
    let next k = count (n - 1) (acc + k)
    in
    let rec go i = if i % 3 == 0 then next i else go (i + 1)
    in if n == 0 then acc else go n

-- here it is a function, because something gets it
apart n =
    let rec go i = if i == n then i else go (i + 1)
    in twice go n

-- and here because that is not the end
middle n =
    let rec go i = if i == n then i else go (i + 1)
    in go 0 + 1

twice f x = f (f x)

main _ = 0
`, `
loop isEven = \n -> let _t = n Eq 0
in if _t then
    true
else
    let _t = n Sub 1
in jump isOdd(_t)
and isOdd = \n -> let _t = n Neq 0
in if _t then
    let _t = n Sub 1
in jump isEven(_t)
else
    false

notInTheLoop = \n -> isEven(n)

loop count = \n acc -> let joined next = \k -> let _t = n Sub 1
in let _t = acc Add k
in jump count(_t, _t)
in let joined loop go = \i -> let _t = i Mod 3
in let _t = _t Eq 0
in if _t then
    jump next(i)
else
    let _t = i Add 1
in jump go(_t)
in let _t = n Eq 0
in if _t then
    acc
else
    jump go(n)

apart = \n -> let loop go = \i -> let _t = i Eq n
in if _t then
    i
else
    let _t = i Add 1
in jump go(_t)
in twice[Int](go, n)

middle = \n -> let loop go = \i -> let _t = i Eq n
in if _t then
    i
else
    let _t = i Add 1
in jump go(_t)
in let _t = go(0)
in _t Add 1
`},
		{"applications", `
add a b = a + b

twice f x = f (f x)

values x y =
    let
        all = add x y
        some = add x
        none = add
        more = twice (add x) y
        unknown = (if x == 1 then add else none) x y
        piped = x |> add y
        constructors = (Pair x, Pair x y, Pair)
    in (all, some, none, more, (unknown, piped, constructors))

type Pair = Pair Int Int

main _ = 0
`, `
values [a] (Num a) = \{Num_a} x y -> let all = add[Int]{Num_Int}(x, y)
in let some = add[Int]{Num_Int}(x, ..)
in let none [b] (Num b) = \{Num_b} _a _a -> add[b]{Num_b}(_a, _a)
in let _t = add[Int]{Num_Int}(x, ..)
in let more = twice[Int](_t, y)
in let _t = x Eq 1
in let _t = if _t then
      add[Int]{Num_Int}
  else
      none[Int]{Num_Int}
in let _t = _t x
in let unknown = _t y
in let piped = add[Int]{Num_Int}(y, x)
in let _t = Pair(x, ..)
in let _t = Pair(x, y)
in let constructors = (_t, _t, Pair)
in let _t = (unknown, piped, constructors)
in (all, some, none[a]{Num_a}, more, _t)
`},
		{"a method that has to get its arguments one by one", `
trait Talk a where
    talk : a -> Int -> String

type A = A

type B = B

impl Talk A where
    talk = talkA 1

talkA n a m = showInt n

impl Talk B where
    talk b =
        let text = error "no"
        in \n -> text

both : Talk a => a -> String
both a = talk a (f 1)

f x = x

main _ = 0
`, `
trait Talk = talk/1

impl Talk A = A:talk

impl Talk B = B:talk

A:talk = \_a _a -> talkA[A, Int](1, _a, _a)

B:talk = \b -> let text [a] = error[a]("no")
in \n -> text[String]

both [a] (Talk a) = \{Talk_a} a -> let _t = Talk_a.talk[a](a)
in let _t = f[Int](1)
in _t _t
`},
		{"a local function that is also a value exists twice, if a tail call of it leads back", `
twice f = f

count n =
    let step m =
        if m == 0 then
            "done"
        else
            count (m - 1)
    in
    if n == 3 then
        twice step n
    else
        step n
`, `
loop count = \n -> let step = \m -> let _t = m Eq 0
in if _t then
    "done"
else
    let _t = m Sub 1
in count(_t)
let joined step = \m -> let _t = m Eq 0
in if _t then
    "done"
else
    let _t = m Sub 1
in jump count(_t)
in let _t = n Eq 3
in if _t then
    let _t = twice[Int -> String](step)
in _t n
else
    jump step(n)
`},
		{"a joined function makes a dictionary once", `
text x = show x

labels xs =
    let rec go ys n =
        match ys
            when [] ->
                n
            when [y|r] ->
                go r (n ++ text [y])
    in go xs ""
`, `
labels [a] (Show a) = \{Show_a} xs -> let joined loop go [b] (Show b) = \{Show_b!} ys n -> dict Show_List = impl Show List{Show_b}
in match ys
  when [] ->
    n
  when [y | r] ->
    let _t = [y]
in let _t = text[[b]]{Show_List}(_t)
in let _t = n Concat _t
in jump go[b]{Show_b}(r, _t)
in jump go[a]{Show_a}(xs, "")
`},
		{"a let that ends with its own name, and a general type", `
fill : Int -> [a]
fill n =
    if n == 0 then
        []
    else
        let r = fill (n - 1)
        in r
`, `
loop fill [a] = \n -> let _t = n Eq 0
in if _t then
    []
else
    let _t = n Sub 1
in jump fill[a](_t)
`},
	} {
		got := ir.ProgramToString(lowerCode(t, tt.code))
		for _, want := range strings.Split(strings.TrimSpace(tt.want), "\n\n") {
			if !strings.Contains(got+"\n\n", want) {
				t.Errorf("%s: no\n%s\n\nin\n%s", tt.name, want, got)
			}
		}
	}
}

// Values that nothing uses are gone, and so is what only they use. What can do something
// stays.
func TestLowerUnused(t *testing.T) {
	prog := lowerCode(t, `
f x =
    let
        pairs = [x]
        unused = [pairs]
        describe = sort
        other y = y
        helper y = other y
        _ = error "x"
        kept = error "y"
    in 1

-- division by zero stops the program
divided x =
    let
        unused = 1 / x
        rest = 1 % x
    in 1

sort : Ord a => [a] -> [a]
sort xs = xs

_ = sort

main _ = 0
`)
	want := `sort [a] (Ord a) = \{Ord_a} xs -> xs

f [a] = \x -> let _ [b] = error[b]("x")
in let _ [c] = error[c]("y")
in 1

divided = \x -> let _ = 1 Div x
in let _ = 1 Mod x
in 1

main [a] = \_ -> 0`
	if got := ir.ProgramToString(prog); got != want {
		t.Errorf("got\n%s", got)
	}
}

// A function that is also a value can exist twice in each copy of the function around it. With
// many in each other that must not double the code each time.
func TestCopiesAreLimited(t *testing.T) {
	const depth = 12
	code := "twice f = f\n\nf0 n0 =\n"
	for i := 1; i <= depth; i++ {
		pad := strings.Repeat(" ", i*2)
		code += fmt.Sprintf("%slet f%d n%d =\n", pad, i, i)
	}
	code += strings.Repeat(" ", depth*2+2) + "f0 n1\n"
	for i := depth; i > 0; i-- {
		pad := strings.Repeat(" ", i*2)
		code += fmt.Sprintf("%sin if n%d == 0 then twice f%d 1 else f%d 2\n", pad, i-1, i, i)
	}
	prog := lowerCode(t, code)
	n := strings.Count(ir.ProgramToString(prog), fmt.Sprintf("= \\n%d ->", depth))
	if want := 1 + 12 + 66 + 220; n != want {
		t.Errorf("the innermost function is there %d times, want %d", n, want)
	}
}
