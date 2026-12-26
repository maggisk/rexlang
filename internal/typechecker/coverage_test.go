package typechecker

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// TestCoverageOfRandomPatterns compares coverage.go with trying every value of
// a type with few values: (Bool, T, Int, [Bool]), where only the numbers 0 to 4
// and lists of up to 3 elements are tried and no pattern needs more.
func TestCoverageOfRandomPatterns(t *testing.T) {
	none, some := twoCtors("None", 0, "Some", 1)
	var digits []*Ctor
	for i := range 5 {
		digits = append(digits, &Ctor{Name: fmt.Sprint(i)})
	}
	value := func(c *Ctor, args ...shape) shape { return shape{ctor: c, args: args} }
	bools := []shape{value(trueCtor), value(falseCtor)}
	options := []shape{value(none), value(some, bools[0]), value(some, bools[1])}
	var ints []shape
	for _, d := range digits {
		ints = append(ints, value(d))
	}
	lists := []shape{value(nilCtor)}
	for range 3 {
		for _, l := range lists[:len(lists):len(lists)] {
			for _, b := range bools {
				lists = append(lists, value(consCtor, b, l))
			}
		}
	}
	var values []shape
	for _, b := range bools {
		for _, o := range options {
			for _, i := range ints {
				for _, l := range lists {
					values = append(values, value(tupleCtor(4), b, o, i, l))
				}
			}
		}
	}

	var matches func(pattern, value shape) bool
	matches = func(pattern, value shape) bool {
		if pattern.alts != nil {
			return slices.ContainsFunc(pattern.alts, func(alt shape) bool { return matches(alt, value) })
		}
		if pattern.ctor == nil {
			return true
		}
		if pattern.ctor.Name != value.ctor.Name {
			return false
		}
		for i := range pattern.args {
			if !matches(pattern.args[i], value.args[i]) {
				return false
			}
		}
		return true
	}

	for seed := range int64(400) {
		r := rand.New(rand.NewSource(seed))
		any := func(shapes ...shape) shape { return shapes[r.Intn(len(shapes))] }
		boolean := func() shape { return any(shape{}, bools[0], bools[1]) }
		// maybeOr returns a shape that something makes, or sometimes several as alternatives. at says which they are
		number := 0
		maybeOr := func(one func() shape) shape {
			if seed%2 == 0 || r.Intn(4) > 0 {
				return one()
			}
			or := shape{}
			for range 2 + r.Intn(2) {
				or.alts = append(or.alts, one())
				or.at = append(or.at, ast.PInt{Value: number})
				number++
			}
			return or
		}
		var list func(depth int) shape
		list = func(depth int) shape {
			if depth == 0 {
				return any(shape{}, value(nilCtor))
			}
			return any(shape{}, value(nilCtor), value(consCtor, boolean(), list(depth-1)))
		}
		arms := make([]shape, 1+r.Intn(7))
		for i := range arms {
			arm := func() shape {
				return value(tupleCtor(4), maybeOr(boolean), maybeOr(func() shape { return any(shape{}, value(none), value(some, maybeOr(boolean))) }),
					maybeOr(func() shape { return any(shape{}, shape{}, ints[r.Intn(3)]) }), maybeOr(func() shape { return list(2) }))
			}
			arms[i] = maybeOr(arm)
			if r.Intn(8) == 0 {
				arms[i] = shape{}
			}
		}

		reached := make([]bool, len(arms))
		unhandled := 0
		for _, v := range values {
			handled := false
			for i, arm := range arms {
				if matches(arm, v) {
					reached[i], handled = true, true
					break
				}
			}
			if !handled {
				unhandled++
			}
		}
		examples := uncovered(asRows(arms), 1)
		if (len(examples) > 0) != (unhandled > 0) {
			t.Fatalf("seed %d: %v: %d values are not handled, examples: %v", seed, arms, unhandled, examples)
		}
		for _, e := range examples {
			found := false
			for _, v := range values {
				if !matches(e[0], v) {
					continue
				}
				found = true
				for _, arm := range arms {
					if matches(arm, v) {
						t.Fatalf("seed %d: the example %v includes %v, which %v handles", seed, e[0], v, arm)
					}
				}
			}
			if !found {
				t.Fatalf("seed %d: the example %v is none of the values", seed, e[0])
			}
		}
		unreachable := map[int]bool{}
		for _, i := range unreachablePatterns(arms) {
			unreachable[i] = true
		}
		for i := range arms {
			if unreachable[i] == reached[i] {
				t.Fatalf("seed %d: %v: arm %d: unreachable is %v", seed, arms, i, unreachable[i])
			}
			if unreachable[i] {
				continue
			}
			// An alternative is reached if some value gets to the arm and in it to the alternative
			got := map[int]bool{}
			var reach func(pattern, value shape)
			reach = func(pattern, value shape) {
				for j, alt := range pattern.alts {
					if matches(alt, value) {
						got[pattern.at[j].(ast.PInt).Value] = true
						reach(alt, value)
						return
					}
				}
				for j, arg := range pattern.args {
					reach(arg, value.args[j])
				}
			}
			for _, v := range values {
				if matches(arms[i], v) && !slices.ContainsFunc(arms[:i], func(arm shape) bool { return matches(arm, v) }) {
					reach(arms[i], v)
				}
			}
			never := map[int]bool{}
			for _, alt := range unreachableAlternatives(arms, i) {
				never[alt.(ast.PInt).Value] = true
			}
			// Those in one that is unreachable are not reported
			var compare func(pattern shape)
			compare = func(pattern shape) {
				for j, alt := range pattern.alts {
					n := pattern.at[j].(ast.PInt).Value
					if never[n] == got[n] {
						t.Fatalf("seed %d: %v: arm %d, alternative %v: unreachable is %v", seed, arms, i, alt, never[n])
					}
					if got[n] {
						compare(alt)
					}
				}
				for _, arg := range pattern.args {
					compare(arg)
				}
			}
			compare(arms[i])
		}
	}
}
