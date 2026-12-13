package ir_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

const manyThings = `
type User = { name : String, age : Int, home : Place }

type Place = { city : String, size : Float }

type Tree a = Leaf | Node (Tree a) a (Tree a)

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1

impl Show (Tree a) where
    show t =
        match t
            when Leaf ->
                "."
            when Node l x r ->
                show l ++ show x ++ show r

older user = { user | age = -(user.age + 1) % 3, home.size = user.home.size * 2.0 }

first pair =
    let (a, _) = pair
    in a

label : (Ord a, Show b) => a -> b -> String
label a b = if compare a a == EQ then show b else ""

least : Ord a => [a]
least = []

a1 = 1 + 1

a2 = a1 + 1

-- definitions that take several steps, and are general
blocks x =
    let
        empty = [[], []]
        describe = label [least, []]
        unused = label [x]
    in describe x ++ describe 1 ++ show ([1] :: first (empty, 2)) ++ show ([""] :: first (empty, 2))

steps x =
    let
        f y = show (x, y)
        order =
            let none = []
            in if compare none none == EQ then [none] else none :: []
        rec_ = parse "1"
    in
    let rec go n = if n == rec_ && true then f n else go (n - 1)
    in go 3 ++ "${first (1, "a")} ${[1, 2]}" ++ show (order == [[]])

make name = User { name = name, age = 1, home = Place "x" 1.5 }

kind x =
    match x
        when [(User { age = 1 }, "")] ->
            1
        when [_|_] ->
            2
        when [] ->
            3

-- two constraints each, so that their order matters: a method, functions that use each
-- other, and local definitions
trait Two t where
    two : (Show b, Ord c) => t -> b -> c -> String

impl Two Int where
    two a b c = show a ++ show b ++ (if compare c c == EQ then "=" else "#")

ping n x y = if n == 0 then show x else pong (n - 1) y x

pong n a b = if n == 0 then (if compare a a == EQ then "e" else "n") else ping (n - 1) b a

local z =
    let
        both a b = show a ++ (if compare b b == EQ then "=" else "#") ++ z
        shows = label [[]]
    in
    let rec
        up n x y = if n == 0 then show x else down (n - 1) y x
        and down n a b = if n == 0 then (if compare a a == EQ then "e" else "n") else up (n - 1) b a
    in both 1 "a" ++ both "a" 1 ++ up 3 1 "a" ++ down 2 "b" 1 ++ shows 1

twos = local "" ++ ping 3 1 "a" ++ two 1 "x" 2

main args = kind [(make (blocks 1), ""), (make (steps args), ""), (older (make ""), "x")]
`

func TestVerifyLowered(t *testing.T) {
	for _, tests := range []bool{false, true} {
		prog := ir.Lower(checked(t, map[string]string{"Main": manyThings}), tests)
		if err := ir.Verify(prog); err != nil {
			t.Error(err)
		}
		if err := ir.Verify(ir.Shake(prog)); err != nil {
			t.Error(err)
		}
	}
}

// TestVerifyCatchesEveryChange changes one thing at a time in a program that is
// right: a type, a constraint, a name, evidence, an operator or PerUse. Verify has to
// notice all of it.
func TestVerifyCatchesEveryChange(t *testing.T) {
	prog := ir.Lower(checked(t, map[string]string{"Main": manyThings}), false)
	own := slices.IndexFunc(prog.Decls, func(d ir.Decl) bool {
		t, ok := d.(ir.DType)
		return ok && t.Sym.Name == "User"
	})
	rest := prog.Decls[own:]
	stranger := symbol.NewLocal("stranger", diag.Span{})

	// change returns a copy of the program with the n-th thing changed, and what
	// that was. It is "" if there is no such thing.
	change := func(n int) (*ir.Program, string) {
		what := ""
		replace := func(of, with any) reflect.Value {
			if n--; n != -1 {
				return reflect.ValueOf(of)
			}
			what = fmt.Sprintf("%T %v", of, of)
			return reflect.ValueOf(with)
		}
		var copyOf func(v reflect.Value) reflect.Value
		copyOf = func(v reflect.Value) reflect.Value {
			out := reflect.New(v.Type()).Elem()
			out.Set(v)
			switch x := v.Interface().(type) {
			case *core.Type, *core.Impl, types.Target, *types.Param:
				return out
			case []*types.Param:
				if len(x) > 0 {
					out.Set(replace(x, x[1:]))
				}
				return out
			case []types.Constraint:
				if len(x) > 0 {
					out.Set(replace(x, x[1:]))
				}
				if len(x) > 1 && what == "" {
					out.Set(replace(x, []types.Constraint{x[1], x[0]}))
				}
				return out
			case types.Type:
				out.Set(replace(x, types.TList(x)))
				return out
			case []core.Evidence:
				if len(x) > 0 {
					out.Set(replace(x, x[1:]))
				}
				return out
			case core.Evidence:
				out.Set(replace(x, core.NoValue{Trait: symbol.Num}))
				return out
			case *symbol.Symbol:
				// Nobody minds another name for something that is not used
				if x != nil && x.Name != "_" && (x.Kind != symbol.Local || strings.HasPrefix(x.Name, "_t")) && v.CanInterface() {
					out.Set(replace(x, stranger))
				}
				return out
			}
			switch v.Kind() {
			case reflect.Interface:
				if !v.IsNil() {
					out.Set(copyOf(v.Elem()))
				}
			case reflect.Slice:
				out.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
				for i := range v.Len() {
					out.Index(i).Set(copyOf(v.Index(i)))
				}
			case reflect.Struct:
				for i := range v.NumField() {
					if name := v.Type().Field(i).Name; name == "Op" {
						out.Field(i).Set(replace(v.Field(i).String(), "Nothing"))
					} else if name == "PerUse" {
						out.Field(i).Set(replace(v.Field(i).Bool(), !v.Field(i).Bool()))
					} else {
						out.Field(i).Set(copyOf(v.Field(i)))
					}
				}
			}
			return out
		}
		changed := *prog
		changed.Decls = slices.Clone(prog.Decls)
		for i, d := range rest {
			if _, isType := d.(ir.DType); !isType {
				changed.Decls[own+i] = copyOf(reflect.ValueOf(&d).Elem()).Interface().(ir.Decl)
			}
		}
		return &changed, what
	}
	n := 0
	for ; ; n++ {
		changed, what := change(n)
		if what == "" {
			break
		}
		if ir.Verify(changed) == nil {
			t.Errorf("change %d was not noticed: %s", n, what)
		}
	}
	if n < 300 {
		t.Errorf("only %d changes", n)
	}
	if err := ir.Verify(prog); err != nil {
		t.Errorf("the program itself was changed: %v", err)
	}
}

// TestVerifyCatchesMistakes breaks a program in ways that a lowering could.
func TestVerifyCatchesMistakes(t *testing.T) {
	let := func(p *ir.Program, name string) (int, ir.DLet) {
		i := slices.IndexFunc(p.Decls, func(d ir.Decl) bool { l, ok := d.(ir.DLet); return ok && l.Sym.Name == name })
		return i, p.Decls[i].(ir.DLet)
	}
	impl := func(p *ir.Program, trait, target string) int {
		return slices.IndexFunc(p.Decls, func(d ir.Decl) bool {
			l, ok := d.(ir.DImpl)
			return ok && l.Trait.Name == trait && l.Target.String() == target
		})
	}
	lambda := func(d ir.DLet) ir.CLambda { return d.Body.(ir.EComplex).C.(ir.CLambda) }
	for name, tt := range map[string]struct {
		breaks func(p *ir.Program)
		want   string
	}{
		"a constant comes before one that it mentions": {func(p *ir.Program) {
			i, a := let(p, "a1")
			j, b := let(p, "a2")
			p.Decls[i], p.Decls[j] = b, a
		}, "Main.a1 comes later"},
		"everything the other way round": {func(p *ir.Program) { slices.Reverse(p.Decls) }, "comes later"},
		"an impl that evidence refers to is gone": {func(p *ir.Program) {
			i := impl(p, "Show", "Int")
			p.Decls = slices.Delete(p.Decls, i, i+1)
		}, "the program has no impl Show Int"},
		"an impl that evidence needs inside is gone": {func(p *ir.Program) {
			i := impl(p, "Ord", "List")
			p.Decls = slices.Delete(p.Decls, i, i+1)
		}, "the program has no impl Ord List"},
		"a type is gone": {func(p *ir.Program) {
			i := slices.IndexFunc(p.Decls, func(d ir.Decl) bool { x, ok := d.(ir.DType); return ok && x.Sym.Name == "User" })
			p.Decls = slices.Delete(p.Decls, i, i+1)
		}, "User of the program"},
		"a definition twice": {func(p *ir.Program) { _, d := let(p, "a1"); p.Decls = append(p.Decls, d) }, "Main.a1: it is defined twice"},
		"an impl twice":      {func(p *ir.Program) { p.Decls = append(p.Decls, p.Decls[impl(p, "Show", "Int")]) }, "impl Show Int: it is there twice"},
		"a match without arms": {func(p *ir.Program) {
			i, d := let(p, "kind")
			l := lambda(d)
			m := l.Body.(ir.EComplex).C.(ir.CMatch)
			m.Arms = nil
			l.Body = ir.EComplex{C: m}
			d.Body = ir.EComplex{C: l}
			p.Decls[i] = d
		}, "a match without arms"},
		"a field twice in a record": {func(p *ir.Program) {
			_, d := let(p, "make")
			body := lambda(d).Body
			for {
				step, ok := body.(ir.ELet)
				if !ok {
					break
				}
				body = step.Body
			}
			fields := body.(ir.EComplex).C.(ir.CRecord).Fields
			fields[1] = fields[0]
		}, "is there twice"},
		"it starts with something else": {func(p *ir.Program) { _, d := let(p, "a1"); p.Main = d.Sym }, "starts with something else than its main"},
		"it starts with nothing":        {func(p *ir.Program) { p.Main = nil }, "starts with something else than its main"},
		"a definition that the typed tree does not have": {func(p *ir.Program) {
			p.Decls = append(p.Decls, ir.DLet{Sym: &symbol.Symbol{Name: "new", Kind: symbol.Value, Module: p.Main.Module}, Scheme: types.Scheme{Ty: types.TInt}, Body: ir.EAtom{A: ir.AInt{}}})
		}, "the typed tree has no new"},
	} {
		p := ir.Lower(checked(t, map[string]string{"Main": manyThings}), false)
		if err := ir.Verify(p); err != nil {
			t.Fatal(err)
		}
		tt.breaks(p)
		if err := ir.Verify(p); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: want %q, got %v", name, tt.want, err)
		}
	}
}
