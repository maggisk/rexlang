package typechecker

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/parser"
)

// largeProgram returns a program of n functions, seven lines each, that use
// local definitions, lambdas, imports and each other.
func largeProgram(tb testing.TB, n int) []ast.Expr {
	tb.Helper()
	var b strings.Builder
	b.WriteString("import Std:List (map, foldl)\n\n")
	for i := range n {
		fmt.Fprintf(&b, "f%d : Int -> Int\n", i)
		fmt.Fprintf(&b, "f%d x =\n", i)
		b.WriteString("    let\n")
		fmt.Fprintf(&b, "        a = x + %d\n", i)
		fmt.Fprintf(&b, "        b = [a, %d, 3] |> map (\\y -> y * 2) |> foldl (\\p q -> p + q) 0\n", i)
		b.WriteString("    in if a > b then a - b else b + a")
		if i%7 == 6 {
			fmt.Fprintf(&b, " + f%d x", i-1)
		}
		b.WriteString("\n\n")
	}
	exprs, err := parser.Parse(b.String())
	if err != nil {
		tb.Fatal(err)
	}
	return exprs
}

// longFunction returns a program of one function with n local definitions, half
// of which are functions that get a general type.
func longFunction(tb testing.TB, n int) []ast.Expr {
	tb.Helper()
	var b strings.Builder
	b.WriteString("f x0 =\n    let\n        g0 y = y\n")
	for i := 1; i <= n/2; i++ {
		fmt.Fprintf(&b, "        g%d y = g%d (y, x%d)\n", i, 0, i-1)
		fmt.Fprintf(&b, "        x%d = x%d + 1\n", i, i-1)
	}
	fmt.Fprintf(&b, "    in x%d\n", n/2)
	exprs, err := parser.Parse(b.String())
	if err != nil {
		tb.Fatal(err)
	}
	return exprs
}

// webOfImpls returns a program of n types that contain each other, with impls
// that leave the work to helpers without a signature. What each needs depends
// on many others.
func webOfImpls(tb testing.TB, n int) []ast.Expr {
	tb.Helper()
	const links = 5
	var b strings.Builder
	for i := range n {
		var ctors, arms string
		for k := range links {
			other := (i*7 + k*k + 1) % n
			ctors += fmt.Sprintf(" | R%dx%d (T%d a)", i, k, other)
			arms += fmt.Sprintf("        when R%dx%d y ->\n            show y ++ text%d y\n", i, k, other)
		}
		fmt.Fprintf(&b, "type T%d a = L%d a%s\n\n", i, i, ctors)
		fmt.Fprintf(&b, "impl Show (T%d a) where\n    show x = text%d x\n\n", i, i)
		fmt.Fprintf(&b, "text%d x =\n    match x\n        when L%d y ->\n            show y\n%s\n", i, i, arms)
	}
	exprs, err := parser.Parse(b.String())
	if err != nil {
		tb.Fatal(err)
	}
	return exprs
}

// TestCheckingGrowsWithSize guards against copying or searching something that
// grows with the program at every step. It compares how much is allocated for a
// program and for one four times as large, which does not depend on the machine.
func TestCheckingGrowsWithSize(t *testing.T) {
	for name, program := range map[string]func(testing.TB, int) []ast.Expr{
		"many functions": largeProgram,
		"a long one":     longFunction,
		"a web of impls": webOfImpls,
	} {
		t.Run(name, func(t *testing.T) {
			allocated := func(n int) float64 {
				exprs := program(t, n)
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				if _, _, err := CheckProgram(exprs, ""); err != nil {
					t.Fatal(err)
				}
				runtime.ReadMemStats(&after)
				return float64(after.TotalAlloc - before.TotalAlloc)
			}
			allocated(10) // loads the modules
			small, large := allocated(500), allocated(2000)
			if ratio := large / small; ratio > 6 {
				t.Errorf("4 times the program takes %.1f times the memory (%.0f and %.0f bytes)", ratio, small, large)
			}
		})
	}
}

// TestLargeProgramIsFast catches slowness that allocates nothing. It normally
// takes well under a tenth of a second.
func TestLargeProgramIsFast(t *testing.T) {
	exprs := largeProgram(t, 1700) // 12,000 lines
	start := time.Now()
	if _, _, err := CheckProgram(exprs, ""); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("checking 12,000 lines took %v", took)
	}
}

func BenchmarkCheck(b *testing.B) {
	for _, n := range []int{425, 1700, 6800} {
		exprs := largeProgram(b, n)
		b.Run(fmt.Sprintf("%dlines", 7*n), func(b *testing.B) {
			for b.Loop() {
				if _, _, err := CheckProgram(exprs, ""); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
