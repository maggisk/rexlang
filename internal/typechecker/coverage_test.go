package typechecker

import (
	"fmt"
	"math/rand"
	"testing"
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
	value := func(c *Ctor, args ...shape) shape { return shape{c, args} }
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
		var list func(depth int) shape
		list = func(depth int) shape {
			if depth == 0 {
				return any(shape{}, value(nilCtor))
			}
			return any(shape{}, value(nilCtor), value(consCtor, boolean(), list(depth-1)))
		}
		arms := make([]shape, 1+r.Intn(7))
		for i := range arms {
			arms[i] = value(tupleCtor(4), boolean(), any(shape{}, value(none), value(some, boolean())),
				any(shape{}, shape{}, ints[r.Intn(3)]), list(2))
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
		}
	}
}
