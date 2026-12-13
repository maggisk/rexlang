package typechecker

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
)

// randomGroups returns a program of functions that use each other in random ways,
// with values of any type that swap places, traits that they need, some signatures,
// and local functions inside that use each other and those around them. Every
// function takes a number and three values, and returns a String.
func randomGroups(r *rand.Rand) string {
	n := 2 + r.Intn(5)
	signed := make([]bool, n)
	for i := range signed {
		signed[i] = r.Intn(4) == 0
	}
	pick := func(values []string) string { return values[r.Intn(len(values))] }
	var expr func(depth int, values, functions []string) string
	// wrap returns a value that contains one of the given ones
	wrap := func(values []string) string {
		v := pick(values)
		switch r.Intn(6) {
		case 0:
			return "[" + v + "]"
		case 1:
			return "(" + v + ", " + pick(values) + ")"
		case 2:
			return "(Box " + v + ")"
		case 3:
			return "(Pair " + v + " " + pick(values) + ")"
		case 4:
			return pick([]string{"[]", "None", "1", "1.5", `"s"`})
		}
		return v
	}
	names := 0
	expr = func(depth int, values, functions []string) string {
		kind := r.Intn(12)
		if depth <= 0 && kind > 6 {
			kind = r.Intn(6)
		}
		switch kind {
		case 0, 1:
			return "show " + wrap(values)
		case 2:
			v := wrap(values)
			return fmt.Sprintf("(if compare %s %s == EQ then \"\" else \"x\")", v, v)
		case 3:
			return fmt.Sprintf("title %s", wrap(values))
		case 4, 5, 6, 7:
			f := pick(functions)
			args := []string{pick(values), pick(values), pick(values)}
			if strings.HasPrefix(f, "s") { // it has a signature, so it can get another type
				args = []string{wrap(values), wrap(values), wrap(values)}
			}
			return fmt.Sprintf("%s (n - 1) %s", f, strings.Join(args, " "))
		case 8:
			return fmt.Sprintf("(if %s == %s then \"\" else %s)", pick(values), pick(values), expr(depth-1, values, functions))
		case 9:
			names++
			name := fmt.Sprintf("v%d", names)
			return fmt.Sprintf("(let %s = %s in %s)", name, wrap(values), expr(depth-1, append([]string{name}, values...), functions))
		case 10:
			return fmt.Sprintf("%s ++ %s", expr(depth-1, values, functions), expr(depth-1, values, functions))
		}
		// Local functions, which see what is around them
		names++
		id := names
		own := []string{fmt.Sprintf("l%da", id), fmt.Sprintf("l%db", id)}[:1+r.Intn(2)]
		out := "(let rec "
		for i, name := range own {
			if i > 0 {
				out += " and "
			}
			params := []string{fmt.Sprintf("p%d", id), fmt.Sprintf("q%d", id), fmt.Sprintf("r%d", id)}
			out += fmt.Sprintf("%s n %s = if n == 0 then %s else %s", name, strings.Join(params, " "),
				expr(depth-2, append(params, values...), append(own, functions...)), expr(depth-2, append(params, values...), own))
		}
		return out + " in " + expr(depth-1, values, append(own, functions...)) + ")"
	}
	var functions []string
	for i := range n {
		functions = append(functions, fmt.Sprintf("%s%d", map[bool]string{true: "s", false: "f"}[signed[i]], i))
	}
	var decls []string
	for i, f := range functions {
		decl := fmt.Sprintf("%s n a b c = if n == 0 then %s else %s\n", f, expr(2, []string{"a", "b", "c"}, functions), expr(3, []string{"a", "b", "c"}, functions))
		if signed[i] {
			traits := []string{"Show a", "Eq a", "Ord a", "Show b", "Eq b", "Ord b", "Show c", "Eq c", "Ord c", "Twice a", "Twice b", "Twice c"}
			r.Shuffle(len(traits), func(i, j int) { traits[i], traits[j] = traits[j], traits[i] })
			decl = fmt.Sprintf("%s : (%s) => Int -> a -> b -> c -> String\n", f, strings.Join(traits, ", ")) + decl
		}
		decls = append(decls, decl)
	}
	decls = append(decls,
		"title x = show x ++ twice (Box x)\n",
		"type Box a = Box a\n",
		"type Pair a b = Pair a b | None\n",
		"trait Twice a where\n    twice : a -> String\n",
		"impl Show (Box a) where\n    show b = match b when Box x -> label x\n",
		"label x = show x ++ show (Pair 1 x)\n",
		"impl Ord (Box a) where\n    compare x y = match (x, y) when (Box a, Box b) -> compare a b\n",
		"impl Twice (Box a) where\n    twice b = match b when Box x -> twice x ++ show [x]\n",
		"impl Show (Pair a b) where\n    show p =\n        match p\n            when Pair a b ->\n                show b ++ twice a\n            when None ->\n                \"\"\n",
		"impl Ord (Pair a b) where\n    compare p q =\n        match (p, q)\n            when (Pair a b, Pair c d) ->\n                if label a == \"\" then compare a c else compare b d\n            when _ ->\n                EQ\n",
		"impl Twice (Pair a b) where\n    twice _ = \"\"\n",
		"impl Twice Int where\n    twice _ = \"\"\n",
		"impl Twice Float where\n    twice _ = \"\"\n",
		"impl Twice String where\n    twice _ = \"\"\n",
		"impl Twice [a] where\n    twice xs =\n        match xs\n            when [x|_] ->\n                show x\n            when _ ->\n                \"\"\n",
		"impl Twice (a, b) where\n    twice p = show p\n",
		fmt.Sprintf("use = %s 3 1 \"x\" 1.5\n", pick(functions)),
	)
	r.Shuffle(len(decls), func(i, j int) { decls[i], decls[j] = decls[j], decls[i] })
	return strings.Join(decls, "\n")
}

// TestEvidenceOfRandomGroups has the consistency checker look at the evidence of
// random programs: checkWith calls it for every program that is right. Not all are,
// because values that swap places can end up with one type.
func TestEvidenceOfRandomGroups(t *testing.T) {
	right, given, several := 0, 0, 0
	const programs = 3000
	for seed := range int64(programs) {
		source := randomGroups(rand.New(rand.NewSource(seed)))
		p, err := checkWith(nil, source)
		if err != nil {
			if d := diag.Of(err); d.Kind != "Type error" {
				t.Fatalf("seed %d: %v\n%s", seed, err, source)
			}
			continue
		}
		right++
		p.Program.Entries[0].Each(func(body core.Expr) {
			core.Walk(body, func(e core.Expr) bool {
				if v, ok := e.(*core.Var); ok && len(v.Evidence) > 1 {
					several++
					for _, e := range v.Evidence {
						if _, ok := e.(core.Given); ok {
							given++
						}
					}
				}
				return true
			})
		})
	}
	if right < 900 || several < 5000 || given < 8000 {
		t.Errorf("too little was tested: %d programs, %d uses with several pieces of evidence, %d constraints passed on", right, several, given)
	}
}
