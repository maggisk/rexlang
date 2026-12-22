package typechecker

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

// largeProgram returns a program of n functions, seven lines each, that use
// local definitions, lambdas, imports and each other.
func largeProgram(n int) string {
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
	b.WriteString("main _ = 0\n")
	return b.String()
}

// longFunction returns a program of one function with n local definitions, half
// of which are functions that get a general type.
func longFunction(n int) string {
	var b strings.Builder
	b.WriteString("f x0 =\n    let\n        g0 y = y\n")
	for i := 1; i <= n/2; i++ {
		fmt.Fprintf(&b, "        g%d y = g%d (y, x%d)\n", i, 0, i-1)
		fmt.Fprintf(&b, "        x%d = x%d + 1\n", i, i-1)
	}
	fmt.Fprintf(&b, "    in x%d\n", n/2)
	return b.String()
}

// webOfImpls returns a program of n types that contain each other, with impls
// that leave the work to helpers without a signature. What each needs depends
// on many others.
func webOfImpls(n int) string {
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
	return b.String()
}

// chainOfTypes returns a program of n types that each contain the one before, and
// are encoded and decoded in that order.
func chainOfTypes(n int) string {
	var b strings.Builder
	b.WriteString("import Std:Json (encodeString)\nimport Std:Json.Decode (DecodeError, decodeString, decoder)\nimport Std:Result (Result)\n\n")
	content := "Int"
	for i := range n {
		fmt.Fprintf(&b, "type T%d = T%d %s\n\n", i, i, content)
		content = fmt.Sprintf("T%d", i)
		fmt.Fprintf(&b, "write%d : T%d -> String\nwrite%d x = encodeString x\n\n", i, i, i)
		fmt.Fprintf(&b, "read%d : String -> Result T%d DecodeError\nread%d s = decodeString decoder s\n\n", i, i, i)
	}
	return b.String()
}

// deepType returns a program that shows a type of n levels, each of which needs two
// impls of what is in it.
func deepType(n int) string {
	return `
import Std:Json.Decode (decoder)

type V a = V a

impl Show (V a) where
    show v =
        match v
            when V a ->
                if a == a then show a else ""

impl Eq (V a) where
    eq v w =
        match (v, w)
            when (V a, V b) ->
                if show a == show b then a == b else false

type Deep = Deep ` + strings.Repeat("(V ", n) + "Int" + strings.Repeat(")", n) + `

showDeep : Deep -> String
showDeep x = show x
`
}

// chainOfConstants returns a program of n constants that each use the one before.
func chainOfConstants(n int) string {
	var b strings.Builder
	b.WriteString("c0 = 1\n")
	for i := range n {
		fmt.Fprintf(&b, "c%d = c%d + 1\n", i+1, i)
	}
	return b.String()
}

// TestCheckingGrowsWithSize guards against copying or searching something that
// grows with the program at every step. It compares how much is allocated for a
// program and for one four times as large, which does not depend on the machine.
// What the standard library takes is left out.
func TestCheckingGrowsWithSize(t *testing.T) {
	for name, program := range map[string]func(int) string{
		"many functions":                largeProgram,
		"a long one":                    longFunction,
		"a web of impls":                webOfImpls,
		"types that contain each other": chainOfTypes,
		"constants that use each other": chainOfConstants,
	} {
		t.Run(name, func(t *testing.T) {
			allocated := func(code string) float64 {
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				if err := typecheck(code); err != nil {
					t.Fatal(err)
				}
				runtime.ReadMemStats(&after)
				return float64(after.TotalAlloc - before.TotalAlloc)
			}
			allocated(program(10)) // what happens only once
			library := allocated(program(0))
			small, large := allocated(program(500))-library, allocated(program(2000))-library
			if ratio := large / small; ratio > 6 {
				t.Errorf("4 times the program takes %.1f times the memory (%.0f and %.0f bytes)", ratio, small, large)
			}
		})
	}
}

// TestLargeProgramIsFast catches slowness that allocates nothing. It normally
// takes well under a tenth of a second.
func TestLargeProgramIsFast(t *testing.T) {
	code := largeProgram(1700) // 12,000 lines
	start := time.Now()
	if err := typecheck(code); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("checking 12,000 lines took %v", took)
	}
}

// TestDeepTypeIsFast has a type for which the work would double with each level.
func TestDeepTypeIsFast(t *testing.T) {
	done := make(chan error, 1)
	go func() { done <- typecheck(deepType(100)) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("checking a type of 100 levels does not end")
	}
}

func BenchmarkCheck(b *testing.B) {
	for _, n := range []int{425, 1700, 6800} {
		p, err := resolved(nil, largeProgram(n))
		if err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("%dlines", 7*n), func(b *testing.B) {
			for b.Loop() {
				if _, err := Check(p, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
