package typechecker

import (
	"testing"

	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// A failed attempt leaves no traces: not in variables, also those that only
// point to another one, and not in what has to be checked later.
func TestFailedAttemptChangesNothing(t *testing.T) {
	p, err := resolved(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	tc := (&program{source: p}).checker(p.Entries[0])
	tc.level = 2
	outer := &types.Var{ID: -1, Level: 1}
	rigid := tc.rigid("r")
	number := tc.fresh()
	number.Traits = []*symbol.Symbol{symbol.Num}
	shown := tc.fresh()
	shown.Traits = []*symbol.Symbol{p.Prelude.Show}
	// a -> b -> c: looking at a shortens the chain
	c := tc.fresh()
	b := &types.Var{ID: -2, Level: 2, Is: c}
	a := &types.Var{ID: -3, Level: 2, Is: b}

	vars := []*types.Var{outer, rigid, number, shown, a, b, c}
	before := make([]types.Var, len(vars))
	for i, v := range vars {
		before[i] = *v
	}
	tuple := func(tys ...types.Type) types.Type { return types.TTuple(tys) }
	// Each pair but the last can be equal, and leaves a trace of its own: a
	// level, a trait, a requirement of r, a shorter chain, and a link
	clash := tc.attempt(
		tuple(outer, number, shown, c, a, types.TInt),
		tuple(types.TList(tc.fresh()), tc.fresh(), rigid, types.TString, a, types.TBool))
	if clash == nil {
		t.Fatal("Int and Bool are equal")
	}
	for i, v := range vars {
		if v.Is != before[i].Is || v.Level != before[i].Level || len(v.Traits) != len(before[i].Traits) {
			t.Errorf("variable %d was %+v and is %+v", i, before[i], *v)
		}
	}
	if len(tc.required) != 0 || len(tc.numbers) != 0 {
		t.Errorf("left behind: %v, %v", tc.required, tc.numbers)
	}

	if clash := tc.attempt(tuple(shown, a), tuple(rigid, types.TString)); clash != nil {
		t.Fatal("cannot be equal")
	}
	if len(tc.required) != 1 || types.TypeToString(a) != "String" || a.Is != types.Type(c) {
		t.Errorf("a successful attempt did not last: %v, %s", tc.required, types.TypeToString(a))
	}
}
