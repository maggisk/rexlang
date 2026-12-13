package types

import (
	"testing"

	"github.com/maggisk/rexlang/internal/symbol"
)

// named returns a type of a module.
func named(module, name string) *symbol.Symbol {
	return &symbol.Symbol{Name: name, Kind: symbol.Type, Module: &symbol.Module{Path: module}}
}

func TestStrings(t *testing.T) {
	a, b := &Var{ID: 1}, &Var{ID: 2}
	rigid := &Var{ID: 3, Rigid: "a"}
	solved := &Var{ID: 4, Is: TInt}
	maybeSym := named("Maybe", "Maybe")
	maybe := func(ty Type) Type { return TCon{Sym: maybeSym, Args: []Type{ty}} }
	msgA, msgB := TCon{Sym: named("Pages.A", "Msg")}, TCon{Sym: named("Pages.B", "Msg")}
	myInt := TCon{Sym: named("Main", "Int")}
	for _, tt := range []struct {
		types []Type
		want  []string
	}{
		{[]Type{TFun(TFun(TInt, TUnit), TList(TString))}, []string{"(Int -> ()) -> [String]"}},
		{[]Type{maybe(maybe(TInt))}, []string{"Maybe (Maybe Int)"}},
		{[]Type{TFun(maybe(TInt), maybe(TFun(TInt, TInt)))}, []string{"Maybe Int -> Maybe (Int -> Int)"}},
		{[]Type{TTuple([]Type{a, TList(b)}), b}, []string{"(a, [b])", "b"}},
		{[]Type{TFun(b, rigid)}, []string{"b -> a"}}, // a is taken
		{[]Type{TFun(TVar{Name: "k"}, TVar{Name: GeneratedName(7)})}, []string{"k -> a"}},
		{[]Type{TList(solved)}, []string{"[Int]"}},
		{[]Type{TFun(msgA, TInt), maybe(msgA)}, []string{"Msg -> Int", "Maybe Msg"}},
		{[]Type{TFun(msgA, TInt), maybe(msgB)}, []string{"Pages.A.Msg -> Int", "Maybe Pages.B.Msg"}},
		{[]Type{myInt, TInt}, []string{"Main.Int", "Int"}},
	} {
		for i, got := range (Printer{}).Types(tt.types...) {
			if got != tt.want[i] {
				t.Errorf("got %s, want %s", got, tt.want[i])
			}
		}
	}
}

func TestSchemeToStringOrdersConstraints(t *testing.T) {
	v := func(name string) Type { return TVar{Name: name} }
	trait := func(name string) *symbol.Symbol { return &symbol.Symbol{Name: name, Kind: symbol.Trait} }
	got := SchemeToString(Scheme{
		Vars:        []string{"'1", "'2"},
		Constraints: []Constraint{{trait("Show"), "'1"}, {trait("Ord"), "'2"}, {trait("Eq"), "'1"}},
		Ty:          TFun(v("'2"), v("'1")),
	})
	if want := "(Ord a, Eq b, Show b) => a -> b"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestMapSharesWhatDoesNotChange(t *testing.T) {
	unchanged := TList(TInt).(TCon)
	solved := &Var{Is: TString}
	got := Resolve(TTuple([]Type{unchanged, solved})).(TCon)
	if &got.Args[0].(TCon).Args[0] != &unchanged.Args[0] {
		t.Error("copied a type without variables")
	}
	if TypeToString(got) != "([Int], String)" || got.Args[1].(TCon).Sym != symbol.String {
		t.Errorf("got %s", TypeToString(got))
	}
}
