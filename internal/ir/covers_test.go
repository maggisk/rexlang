package ir

import (
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/programtest"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/typechecker"
	"github.com/maggisk/rexlang/internal/types"
)

// TestCovers takes each arm out of matches that need all of theirs.
func TestCovers(t *testing.T) {
	const code = `
type Shape = Dot | Line Int Int | Group [Shape] (Maybe Bool)

type Point = { x : Int, on : Bool, shape : Shape }

type Maybe a = Nothing | Just a

type One = One Bool

-- all arms are needed
bool b =
    match b
        when true -> 1
        when false -> 2

unit u =
    match u
        when () -> 1

list xs =
    match xs
        when [] -> 1
        when [true] -> 2
        when [false] -> 3
        when [_, _|_] -> 4

pair p =
    match p
        when (true, _) -> 1
        when (_, true) -> 2
        when (false, false) -> 3

shape s =
    match s
        when Dot -> 1
        when Line _ _ -> 2
        when Group [] _ -> 3
        when Group _ Nothing -> 4
        when Group _ (Just true) -> 5
        when Group [_|_] (Just false) -> 6

point p =
    match p
        when Point { on = true, shape = Dot } -> 1
        when Point { shape = Line _ _ } -> 2
        when Point { on = true, shape = Group _ _ } -> 3
        when Point { on = false, shape = Dot } -> 4
        when Point { on = false, shape = Group _ _ } -> 5

one o =
    match o
        when One true -> 1
        when One false -> 2

some s =
    match s
        when Dot | Group [] _ -> 1
        when Line (0 | 1) _ | Group [_|_] (Nothing | Just true) -> 2
        when Line _ _ | Group _ (Just false) -> 3

-- only the last one is
number_ n =
    match n
        when 0 -> 1
        when 1 -> 2
        when _ -> 3

text_ s =
    match s
        when "" -> 1
        when "a" -> 2
        when other -> 3

float_ f =
    match f
        when 1.5 -> 1
        when _ -> 2

shape_ s =
    match s
        when Line 0 1 -> 1
        when Group [Dot] _ -> 2
        when Line _ 0 -> 3
        when Dot -> 4
        when _ -> 5

list_ xs =
    match xs
        when [1] -> 1
        when [_, 2|_] -> 2
        when [] -> 3
        when rest -> 4
`
	resolved, err := programtest.Resolve("native", map[string]string{"Main": code})
	if err != nil {
		t.Fatal(err)
	}
	result, err := typechecker.Check(resolved, func(*resolve.Module) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	v := &verifier{Scope: core.NewScope(result.Program)}
	arms := 0
	for _, step := range result.Program.Entries[0].Steps {
		if step.Group == nil {
			continue
		}
		b := step.Group.Bindings[0]
		m := b.Body.(*core.Lambda).Body.(*core.Match)
		rows := make([][]Pattern, len(m.Arms))
		for i, arm := range m.Arms {
			rows[i] = []Pattern{lowerPattern(arm.Pat)}
		}
		tys := []types.Type{m.Scrutinee.Type()}
		if !v.covers(rows, tys) {
			t.Errorf("%s: not all values have an arm", b.Sym.Name)
		}
		for i := range rows {
			needed := i == len(rows)-1 || !strings.HasSuffix(b.Sym.Name, "_")
			if v.covers(slices.Delete(slices.Clone(rows), i, i+1), tys) == needed {
				t.Errorf("%s: arm %d is needed: %v", b.Sym.Name, i+1, needed)
			}
			arms++
		}
	}
	if arms != 43 {
		t.Errorf("%d arms", arms)
	}
}
