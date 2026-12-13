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
	if !strings.Contains(s, "f 42") {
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

func TestLowerDump(t *testing.T) {
	// Visual check — not a real assertion, just prints the IR
	prog := lowerCode(t, `
type Shape = Circle Float | Rect Float Float

area s =
    match s
        when Circle r ->
            3.14 * r * r
        when Rect w h ->
            w * h

main _ = 0
`)
	s := ir.ProgramToString(prog)
	fmt.Println("=== IR dump ===")
	fmt.Println(s)
	fmt.Println("===============")
	// Just verify it doesn't crash and produces output
	if len(s) == 0 {
		t.Fatal("expected non-empty IR dump")
	}
}
