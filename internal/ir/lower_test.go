package ir_test

import (
	"fmt"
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
	p.Modules = p.Modules[:len(p.Modules)-1]
	return &ir.Program{Decls: prog.Decls[len(ir.Lower(p, false).Decls):]}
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
	if !strings.Contains(s, "f[Int] 42") {
		t.Fatalf("expected application f 42, got:\n%s", s)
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
    in \x -> x
`)
	outer := prog.Decls[0].(ir.DLet).Body.(ir.EComplex).C.(ir.CLambda)
	let := outer.Body.(ir.ELet)
	inner := let.Body.(ir.EComplex).C.(ir.CLambda)
	if used := let.Bind.(ir.CBinop).Left.(ir.AVar).Sym; used != outer.Param {
		t.Error("the let uses another x than the parameter")
	}
	if result := inner.Body.(ir.EAtom).A.(ir.AVar).Sym; result != inner.Param || result == let.Sym || let.Sym == outer.Param {
		t.Error("the inner x is not the parameter of the lambda")
	}
}

func TestShake(t *testing.T) {
	p := checked(t, map[string]string{
		"Main": `
import Lib (used)

type T = T

impl Show T where
    show _ = helper

helper = "T"

unused = used 1

_ = effect 1

effect x = x

a x = b x

b x = a x

main _ = a 0
`,
		"Lib": "export\nused x = x\n",
	})
	prog := ir.Lower(p, false)
	var got []string
	ir.Definitions(ir.Shake(prog), func(s *symbol.Symbol, _ ir.Expr) { got = append(got, s.Name) })
	if want := "helper effect a b main"; strings.Join(got, " ") != want {
		t.Errorf("kept %v, want %s", got, want)
	}
}

// The text of IR shows everything that decides which impl runs.
func TestPrint(t *testing.T) {
	prog := lowerCode(t, `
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
`)
	want := strings.TrimSpace(`
impl Parse Int
  parse = \_ -> 1

impl Parse List [a] (Parse a)
  parse = \s -> let _t = parse[a]{Parse a} s
in [_t]

label [a, b] (Ord a, Show b) = \a -> \b -> let _t = compare[a]{Ord a} a
in let _t = _t a
in let _t = _t Eq EQ
in if _t then
    show[b]{Show b} b
else
    ""

least [a] (Ord a) per use = []

blocks [a, b] (Num a, Ord a, Show a) = \x -> let pairs [d] = { let _t = []
in let _t = []
in [_t, _t] }
in let describe [c] (Show c) per use = { let _t = []
in let _t = [least[_]{Ord _}, _t]
in label[[[_]], c]{Ord List[[_]]{Ord List[_]{Ord _}}, Show c} _t }
in let _t = describe[a]{Show a} x
in let _t = describe[Int]{Show Int} 1
in let _t = _t Concat _t
in let _t = Int:parse[Int]{Parse Int} ""
in let _t = _t Add 1
in let _t = x Add{Num a} x
in (pairs[b], _t, _t, _t)
`)
	if got := ir.ProgramToString(prog); !strings.Contains(got, want) {
		t.Errorf("got\n%s", got)
	}
}

// A general local definition keeps its steps to itself. One that needs evidence is left
// out if nothing uses it: nothing would say which.
func TestLowerLocalDefinitions(t *testing.T) {
	prog := lowerCode(t, `
label : (Ord a, Show b) => a -> b -> String
label a b = if compare a a == EQ then show b else ""

blocks x =
    let
        pairs = [[], []]
        describe = label [[x], []]
        unused = label [x]
        dropped = show
    in (pairs, describe x ++ describe 1)

main _ = 0
`)
	body := prog.Decls[1].(ir.DLet).Body.(ir.EComplex).C.(ir.CLambda).Body
	var got []string
	for {
		let, ok := body.(ir.ELet)
		if !ok {
			break
		}
		_, isBlock := let.Bind.(ir.CBlock)
		got = append(got, fmt.Sprintf("%s per use: %v, block: %v", let.Sym.Name, let.PerUse, isBlock))
		body = let.Body
	}
	if want := "pairs per use: false, block: true\ndescribe per use: true, block: true"; !strings.HasPrefix(strings.Join(got, "\n"), want) || strings.Contains(strings.Join(got, " "), "unused") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}
