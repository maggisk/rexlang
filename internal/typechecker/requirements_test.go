package typechecker

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/parser"
	"github.com/maggisk/rexlang/internal/types"
)

// The random programs below have types T0 a b, T1 a b, ... that contain each
// other, and two traits, P and Q. The impl of a trait for a type uses a trait
// on some parts of its values: on an a, on a b, or on another T, whose
// arguments can be swapped. What the impl needs of a and b follows from that.

// step is one use of a trait in an impl.
type step struct {
	trait   int
	part    int  // which Ti, or -1 for a and -2 for b
	swapped bool // Ti b a instead of Ti a b
}

type randomProgram struct {
	parts   [][]step // what each type contains; trait is not used
	uses    [2][][]step
	helpers [2][]bool // whether the impl leaves the work to an unsigned helper
	direct  [2][]bool // whether it calls the helpers of other impls directly
	types   int
	source  string
}

var traitNames = [2]string{"P", "Q"}

func randomImpls(r *rand.Rand) *randomProgram {
	p := &randomProgram{types: 2 + r.Intn(4)}
	for range p.types {
		var parts []step
		for j := range p.types {
			if r.Float64() < 0.4 {
				parts = append(parts, step{part: j, swapped: r.Intn(3) == 0})
			}
		}
		if r.Intn(3) == 0 {
			parts = append(parts, step{part: -1})
		}
		if r.Intn(4) == 0 {
			parts = append(parts, step{part: -2})
		}
		p.parts = append(p.parts, parts)
	}
	for t := range traitNames {
		for i := range p.types {
			var uses []step
			for _, part := range p.parts[i] {
				part.trait = t
				if r.Intn(5) == 0 {
					part.trait = 1 - t
				}
				uses = append(uses, part)
			}
			p.uses[t] = append(p.uses[t], uses)
			p.helpers[t] = append(p.helpers[t], r.Intn(2) == 0)
			p.direct[t] = append(p.direct[t], r.Intn(2) == 0)
		}
	}

	var decls []string
	for t := range traitNames {
		decls = append(decls, fmt.Sprintf("trait %s a where\n    %s : a -> String\n", traitNames[t], method(t)),
			fmt.Sprintf("impl %s Int where\n    %s _ = \"\"\n", traitNames[t], method(t)))
	}
	for i := range p.types {
		decl := fmt.Sprintf("type T%d a b = N%d", i, i)
		for k, part := range p.parts[i] {
			decl += fmt.Sprintf(" | C%dx%d %s", i, k, part.typeSyntax())
		}
		decls = append(decls, decl+"\n")
	}
	for t := range traitNames {
		for i := range p.types {
			body := fmt.Sprintf("        match x\n            when N%d ->\n                \"\"\n", i)
			for k, use := range p.uses[t][i] {
				call := method(use.trait)
				// Not with swapped arguments: if the other helper uses this one
				// too, a and b would be the same type in both
				if use.part >= 0 && !use.swapped && p.direct[t][i] && p.helpers[use.trait][use.part] {
					call = helper(use.trait, use.part)
				}
				body += fmt.Sprintf("            when C%dx%d y ->\n                %s y\n", i, k, call)
			}
			head := fmt.Sprintf("impl %s (T%d a b) where\n", traitNames[t], i)
			if p.helpers[t][i] {
				decls = append(decls, fmt.Sprintf("%s    %s x = %s x\n", head, method(t), helper(t, i)),
					fmt.Sprintf("%s x =\n%s", helper(t, i), body))
			} else {
				decls = append(decls, fmt.Sprintf("%s    %s x =\n%s", head, method(t), body))
			}
			// Users that do not need anything of a and b, to make the order in
			// which the checker looks at the impls more varied
			if r.Intn(2) == 0 {
				decls = append(decls, fmt.Sprintf("example%d%d = %s (same%d N%d)\n", t, i, method(t), i, i))
			}
		}
	}
	for i := range p.types {
		decls = append(decls, fmt.Sprintf("same%d : T%d Int Int -> T%d Int Int\nsame%d x = x\n", i, i, i, i))
	}
	r.Shuffle(len(decls), func(i, j int) { decls[i], decls[j] = decls[j], decls[i] })
	p.source = strings.Join(decls, "\n")
	return p
}

func method(trait int) string       { return strings.ToLower(traitNames[trait]) + "Text" }
func helper(trait, part int) string { return fmt.Sprintf("help%s%d", traitNames[trait], part) }

func (s step) typeSyntax() string {
	switch {
	case s.part == -1:
		return "a"
	case s.part == -2:
		return "b"
	case s.swapped:
		return fmt.Sprintf("(T%d b a)", s.part)
	}
	return fmt.Sprintf("(T%d a b)", s.part)
}

// needsOf follows every path through the uses of an impl, and returns which
// traits (P, Q) it needs of a and of b.
func (p *randomProgram) needsOf(trait, part int) [2][2]bool {
	type place struct {
		trait, part int
		swapped     bool
	}
	var needs [2][2]bool // by argument and trait
	seen := map[place]bool{}
	var visit func(at place)
	visit = func(at place) {
		if seen[at] {
			return
		}
		seen[at] = true
		for _, use := range p.uses[at.trait][at.part] {
			if use.part >= 0 {
				visit(place{use.trait, use.part, at.swapped != use.swapped})
				continue
			}
			argument := -use.part - 1
			if at.swapped {
				argument = 1 - argument
			}
			needs[argument][use.trait] = true
		}
	}
	visit(place{trait, part, false})
	return needs
}

// TestNeedsOfRandomImpls compares what the checker works out for impls that
// use each other with following every path by hand.
func TestNeedsOfRandomImpls(t *testing.T) {
	for seed := range int64(600) {
		r := rand.New(rand.NewSource(seed))
		p := randomImpls(r)
		check := func(source string) (TypeEnv, error) {
			exprs, err := parser.Parse(source)
			if err != nil {
				t.Fatalf("seed %d: %v\n%s", seed, err, source)
			}
			env, _, err := CheckProgram(exprs, "")
			return env, err
		}
		env, err := check(p.source)
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, p.source)
		}

		// The types of the helpers show the needs
		for trait := range traitNames {
			for i := range p.types {
				if !p.helpers[trait][i] {
					continue
				}
				var want []string
				for argument, name := range []string{"a", "b"} {
					for other := range traitNames {
						if p.needsOf(trait, i)[argument][other] {
							want = append(want, traitNames[other]+" "+name)
						}
					}
				}
				got := types.SchemeToString(env[helper(trait, i)])
				constraints, _, ok := strings.Cut(got, " => ")
				if !ok {
					constraints = ""
				}
				if constraints = strings.Trim(constraints, "()"); constraints != strings.Join(want, ", ") {
					t.Fatalf("seed %d: %s : %s\nwant the constraints %v\n%s", seed, helper(trait, i), got, want, p.source)
				}
			}
		}

		// Using an impl with a type that lacks a trait is an error if it is
		// needed. Only has P or Q, Neither has none.
		trait, i := r.Intn(2), r.Intn(p.types)
		for lacking := range traitNames {
			for argument := range 2 {
				args := []string{"Int", "Int"}
				args[argument] = "Only" + traitNames[1-lacking]
				source := p.source + fmt.Sprintf(`
type OnlyP = OnlyP

type OnlyQ = OnlyQ

impl P OnlyP where
    pText _ = ""

impl Q OnlyQ where
    qText _ = ""

value : T%d %s
value = N%d

result = %s value
`, i, strings.Join(args, " "), i, method(trait))
				_, err := check(source)
				if needed := p.needsOf(trait, i)[argument][lacking]; needed != (err != nil) {
					t.Fatalf("seed %d: needs %v, but the checker says: %v\n%s", seed, needed, err, source)
				}
				if err != nil && !strings.Contains(err.Error(), "no "+traitNames[lacking]+" instance for type "+args[argument]) {
					t.Fatalf("seed %d: wrong error: %v", seed, err)
				}
			}
		}
	}
}

// Whether a program is right does not depend on the order of its declarations.
func TestOrderOfImplsDoesNotMatter(t *testing.T) {
	decls := []string{
		"type Tree a = Leaf | Node (Tree a) a (Tree a)\n",
		"impl Show (Tree a) where\n    show t = showTree t\n",
		"showTree t =\n    match t\n        when Leaf ->\n            \".\"\n        when Node l x r ->\n            showSide l ++ show x ++ show r\n",
		"showSide t = showTree t\n",
		"example = show (Node Leaf 1 Leaf)\n",
	}
	order := []int{0, 1, 2, 3, 4}
	var permute func(n int)
	permute = func(n int) {
		if n == len(order) {
			var b strings.Builder
			for _, i := range order {
				b.WriteString(decls[i] + "\n")
			}
			if got := types.SchemeToString(getScheme(t, b.String(), "showTree")); got != "Show a => Tree a -> String" {
				t.Errorf("order %v: showTree : %s", order, got)
			}
			if err := typecheck(b.String() + "\nwrong = show (Node Leaf (\\x -> x) Leaf)\n"); err == nil || !strings.Contains(err.Error(), "no Show instance for type a -> a") {
				t.Errorf("order %v: got %v", order, err)
			}
			return
		}
		for i := n; i < len(order); i++ {
			order[n], order[i] = order[i], order[n]
			permute(n + 1)
			order[n], order[i] = order[i], order[n]
		}
	}
	permute(0)
	if !slices.IsSorted(order) {
		t.Fatal("permute did not restore the order")
	}
}
