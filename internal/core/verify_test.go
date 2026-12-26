package core_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/programtest"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/typechecker"
	"github.com/maggisk/rexlang/internal/types"
)

// everything uses every kind of node, pattern and evidence.
const everything = `
import Std:Json (encode)
import Std:Maybe (Maybe, Just, Nothing)
import Std:List (map)
import Std:Result (Ok, Err)

type User = { name : String, age : Int, home : Place }

type Place = { city : String, size : Float }

type Tree a = Leaf | Node (Tree a) a (Tree a)

trait Pretty a where
    pretty : Show b => a -> b -> String
    plain : a

impl Show (Tree a) where
    show t =
        match t
            when Leaf ->
                "."
            when Node l x r ->
                show l ++ show x ++ show r

impl Pretty Int where
    pretty n b = show n ++ show b
    plain = 1

impl Pretty (Tree a) where
    pretty t b = pretty (first t) b
    plain = Node Leaf plain Leaf

first t =
    match t
        when Node _ x _ ->
            x
        when Leaf ->
            plain

type Step = Step (Int -> Int)

step = show (Step (\x -> x)) ++ show (1, "a")

json = encode (Just 1)

type Day = Monday | Tuesday Int | Wednesday Day | Thursday

sooner a b = a < b && a == b && [Monday, Tuesday 1, Wednesday Monday, Thursday] != [b]

one = show 1

external shout : Show a => a -> String

loud = shout 1

ping : (Show a, Ord b) => Int -> a -> b -> String
ping n x y = if n == 0 && true || false then show x else pong (n - 1) y x

pong n a b = if compare a a == EQ then "" else ping (n % 2) b a

middle day =
    match day
        when Tuesday n | Wednesday (Tuesday n) ->
            n
        when Monday | (Wednesday _ | Thursday) ->
            0

older user = { user | age = user.age + 1, home.size = -user.home.size * 2.0 }

literal x =
    match x
        when (1, "a") ->
            Just [1.5]
        when (_, "b") ->
            Nothing
        when _ ->
            Just []

parts user =
    match user
        when User { name = n, home = Place { size = 2.5 } } ->
            [n]
        when User { home = Place { city = c } } ->
            c :: []

unit x =
    match (x, true, [x])
        when ((), true, [_]) ->
            'x'
        when (_, _, [_|_]) ->
            'y'
        when _ ->
            'z'

nobody = show [] ++ "${User { name = "", age = 1, home = Place "x" 1.0 }}"

least : Ord a => [a]
least = []

tag texts values = "${texts}${values}"

four = 4

five = four + 1

-- definitions that take several steps, and are general
blocks x =
    let
        empty = [[], []]
        describe = [least, []] |> ping 1
    in (describe x, describe 1, [1] :: empty, [""] :: empty)

apart (a, b) c () (User { home = Place { city = d } }) =
    [(c, a), (d, b)] |> map (\(x, y) z -> (x, z, y))

lines x =
    let
        show x |> ignored
        n <- first_ [x]
        let
            ignored n
            (a, _) = (n, 1)
        in ignored a
        (m, _) <- Just (n, x)
        _ <- first_ [m]
    in Just "${m}"

ignored x = let _ = x in ()

first_ xs =
    match xs
        when [x|_] ->
            Just x
        when [] ->
            Nothing

checked x =
    let y <- if x == 0 then Err "zero" else Ok x
    in Ok [y]

local x =
    let
        twice f y = f (f y)
        rec_ = 1
    in
    let rec
        even n = if n == 0 then show x else odd (n - 1)
        and odd n = if n == 0 then "" else even (n - rec_)
    in tag` + "`a${x}`" + ` ++ even 3 ++ twice (\s -> s ++ "") "" ++ Int:show 1

main args = if show args == "" then 0 else 1

test "t" =
    let n = double 2
    ignored n
    assert n == 4
    assert (double 1.5 > 2.0)

double x = x + x
`

func treeOf(t *testing.T, code string) *core.Program {
	t.Helper()
	code = strings.NewReplacer("'x'", `"x"`, "'y'", `"y"`, "'z'", `"z"`).Replace(code)
	p, err := programtest.Resolve("native", map[string]string{"Main": code})
	if err != nil {
		t.Fatal(err)
	}
	result, err := typechecker.Check(p, func(*resolve.Module) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return result.Program
}

func TestVerifyAccepts(t *testing.T) {
	if err := core.Verify(treeOf(t, everything)); err != nil {
		t.Error(err)
	}
}

// visitNodes calls visit for every struct in a tree that can be changed, and the
// slices of evidence, types and parts in them.
func visitNodes(m *core.Module, visit func(reflect.Value)) {
	seen := map[any]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			switch v.Interface().(type) {
			case *symbol.Symbol, *symbol.Module, *types.Param, nil:
				return
			}
			if v.IsNil() || seen[v.Interface()] {
				return
			}
			seen[v.Interface()] = true
			walk(v.Elem())
		case reflect.Interface:
			if _, isType := v.Interface().(types.Type); !v.IsNil() && !isType {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			if v.CanSet() {
				visit(v)
			}
			for i := range v.NumField() {
				walk(v.Field(i))
			}
		}
	}
	walk(reflect.ValueOf(m.Types))
	walk(reflect.ValueOf(m.Traits))
	walk(reflect.ValueOf(m.Externals))
	walk(reflect.ValueOf(m.Steps))
	walk(reflect.ValueOf(m.Tests))
}

// TestVerifyCatchesEveryChange changes one thing at a time in a tree that is
// right, everywhere, and requires that the result is rejected: every type, every
// name, every piece of evidence, every expression and every pattern. What makes no
// difference is left out: the type of an external that nothing uses, what a test
// results in, and the name of something that nothing mentions. Verify does not notice
// another literal, a match arm that is gone (see core.Match) or a lost ByType either.
func TestVerifyCatchesEveryChange(t *testing.T) {
	p := treeOf(t, everything)
	main := p.Entries[0]
	other := &types.Param{Name: "other"}
	stranger := symbol.NewLocal("stranger", p.Start.At)
	var impls []*core.Impl
	for _, m := range p.Modules {
		for _, step := range m.Steps {
			if step.Impl != nil {
				impls = append(impls, step.Impl)
			}
		}
	}

	changes := map[string]int{}
	var harmless []string
	// try makes a change, looks at the result and takes the change back
	try := func(where reflect.Value, what string, field reflect.Value, to any) {
		old := reflect.ValueOf(field.Interface())
		value := reflect.Zero(field.Type())
		if to != nil {
			value = reflect.ValueOf(to)
		}
		field.Set(value)
		err := core.Verify(p)
		if old.IsValid() {
			field.Set(old)
		} else {
			field.SetZero()
		}
		changes[what]++
		if err == nil {
			harmless = append(harmless, fmt.Sprintf("%s of a %s: %#v", what, where.Type(), to))
		}
	}
	visitNodes(main, func(v reflect.Value) {
		if _, unused := v.Interface().(core.Test); unused {
			return
		}
		if b, ok := v.Interface().(core.Binding); ok && b.Sym.Name == "_" {
			return
		}
		for i := range v.NumField() {
			field, name := v.Field(i), v.Type().Field(i).Name
			switch x := field.Interface().(type) {
			case *types.Param:
				try(v, "type parameter", field, other)
			case types.Type:
				for _, ty := range []types.Type{types.TInt, types.TNever, types.TList(x), &types.Var{}, other, nil} {
					if ty == nil {
						try(v, "type", field, nil)
					} else if !core.Equal(ty, x) {
						try(v, "type", field, ty)
					}
				}
			case []types.Type:
				for j := range x {
					for _, ty := range []types.Type{types.TUnit, types.TList(x[j]), other} {
						if v.Type() == reflect.TypeFor[core.ByImpl]() || !core.Equal(ty, x[j]) {
							try(v, "type argument", field.Index(j), ty)
						}
					}
				}
				if len(x) > 0 {
					try(v, "type arguments", field, x[:len(x)-1])
				}
				try(v, "type arguments", field, append(slices.Clone(x), types.TInt))
			case core.Evidence:
				if _, optional := v.Interface().(core.Assert); !optional { // without it, a message has no values
					try(v, "evidence", field, nil)
				}
				for _, e := range []core.Evidence{core.Number{Type: symbol.String}, core.NoValue{Trait: symbol.Num}, core.Given{Constraint: types.Constraint{Trait: symbol.Num, Param: other}}, &core.ByImpl{Impl: impls[0]}} {
					if !reflect.DeepEqual(e, x) {
						try(v, "evidence", field, e)
					}
				}
			case []core.Evidence:
				for j := range x {
					if x[j] != nil {
						try(v, "evidence", field.Index(j), nil)
					}
					for _, e := range []core.Evidence{core.Number{Type: symbol.String}, core.NoValue{Trait: symbol.Num}, core.Given{Constraint: types.Constraint{Trait: p.Entries[0].Traits[0].Sym, Param: other}}} {
						try(v, "evidence", field.Index(j), e)
					}
					for k := range j {
						swapped := slices.Clone(x)
						swapped[j], swapped[k] = swapped[k], swapped[j]
						if !reflect.DeepEqual(swapped, x) {
							try(v, "order of evidence", field, swapped)
						}
					}
				}
				if len(x) > 0 {
					try(v, "evidence", field, x[:len(x)-1])
				}
				try(v, "evidence", field, append(slices.Clone(x), core.Evidence(core.Number{Type: symbol.Int})))
			case *core.Impl:
				for _, impl := range impls {
					if impl != x && v.Type() == reflect.TypeFor[core.ByImpl]() {
						try(v, "impl", field, impl)
					}
				}
			case *symbol.Symbol:
				_, isLambda := v.Interface().(core.Lambda)
				if isLambda && x.Name == "_" { // nothing mentions it
					continue
				}
				if v.Type() == reflect.TypeFor[core.NoValue]() || x != nil {
					try(v, "symbol", field, stranger)
				}
			case core.Expr:
				try(v, "expression", field, nil)
				try(v, "expression", field, &core.List{Node: core.Node{Ty: types.TList(types.TList(types.TFloat)), At: p.Start.At}})
			case core.Pattern:
				try(v, "pattern", field, nil)
				try(v, "pattern", field, &core.PVar{Node: core.Node{Ty: types.TList(types.TList(types.TFloat)), At: p.Start.At}, Sym: stranger})
			case bool:
				if name == "PerUse" || name == "Recursive" || name == "Pipe" || name == "Record" {
					try(v, name, field, !x)
				}
			case []types.Constraint:
				if len(x) > 0 {
					try(v, "constraint", field, x[1:])
					if len(x) > 1 {
						try(v, "order of constraints", field, []types.Constraint{x[1], x[0]})
					}
				}
				try(v, "constraint", field, append(slices.Clone(x), types.Constraint{Trait: symbol.Num, Param: other}))
			case []*types.Param:
				if len(x) > 0 {
					try(v, "type parameter", field, x[1:])
				}
				try(v, "type parameter", field, append(slices.Clone(x), other))
			case string:
				if name == "Op" || name == "Name" && v.Type() != reflect.TypeFor[core.Test]() || name == "Field" {
					try(v, name, field, "nothing")
				}
			case []core.Field, []*core.Method, []*core.Ctor, []string:
				if field.Len() > 0 {
					try(v, name, field, field.Slice(1, field.Len()).Interface())
				}
			}
		}
	})
	total := 0
	for _, n := range changes {
		total += n
	}
	for _, kind := range []string{"type", "type argument", "evidence", "order of evidence", "impl", "symbol", "expression", "pattern", "PerUse", "Recursive", "constraint", "order of constraints", "type parameter", "Op", "Field"} {
		if changes[kind] == 0 {
			t.Errorf("nothing of this kind was changed: %s", kind)
		}
	}
	if len(harmless) > 0 {
		slices.Sort(harmless)
		t.Errorf("%d of %d changes were not noticed:\n%s", len(harmless), total, strings.Join(slices.Compact(harmless), "\n"))
	}
	t.Log(total, "changes:", changes)
	if err := core.Verify(p); err != nil {
		t.Fatalf("the tree did not get back to what it was: %v", err)
	}
}

// TestVerifyCatchesMistakes breaks a tree in ways that are easy to get wrong when
// making one.
func TestVerifyCatchesMistakes(t *testing.T) {
	find := func(p *core.Program, name string) *core.Binding {
		for _, step := range p.Entries[0].Steps {
			if step.Group != nil {
				for _, b := range step.Group.Bindings {
					if b.Sym.Name == name {
						return b
					}
				}
			}
		}
		t.Fatalf("there is no %s", name)
		return nil
	}
	use := func(b *core.Binding, name string) *core.Var {
		var found *core.Var
		core.Walk(b.Body, func(e core.Expr) bool {
			if v, ok := e.(*core.Var); ok && v.Sym.Name == name {
				found = v
			}
			return true
		})
		return found
	}
	for name, tt := range map[string]struct {
		breaks func(p *core.Program)
		want   string
	}{
		"passing on the own constraints in their own order": {func(p *core.Program) {
			v := use(find(p, "ping"), "pong")
			slices.Reverse(v.Evidence)
		}, "ping: pong: evidence for"},
		"the constraints of another member of the group": {func(p *core.Program) {
			v := use(find(p, "ping"), "pong")
			v.Evidence[0] = core.Given{Constraint: find(p, "pong").Scheme.Constraints[0]}
		}, "nothing around this has the constraint"},
		"the type parameters of another member of the group": {func(p *core.Program) {
			v := use(find(p, "ping"), "pong")
			v.Types[0] = find(p, "pong").Scheme.Params[0]
		}, "does not stand for anything here"},
		"one type parameter for two definitions": {func(p *core.Program) {
			a, b := find(p, "ping"), find(p, "pong")
			b.Scheme.Params[0] = a.Scheme.Params[0]
		}, "belongs to something else too"},
		"no evidence for a constraint that was found late": {func(p *core.Program) {
			use(find(p, "pong"), "compare").Evidence = nil
		}, "0 pieces of evidence for 1 constraints"},
		"evidence that forgets what an impl needs": {func(p *core.Program) {
			use(find(p, "nobody"), "show").Evidence[0].(*core.ByImpl).Needs = nil
		}, "0 pieces of evidence for 1 constraints"},
		"no value for a trait that can do without one": {func(p *core.Program) {
			v := use(find(p, "first"), "plain")
			v.Types[0], v.Ty = types.TNever, types.TNever
			v.Evidence[0] = core.NoValue{Trait: v.Sym.Owner}
		}, "a method of the trait can run without a value"},
		"a local variable from somewhere else": {func(p *core.Program) {
			use(find(p, "ping"), "x").Sym = use(find(p, "pong"), "a").Sym
		}, "the variable a is not in scope"},
		"a variable that is bound twice": {func(p *core.Program) {
			a, b := find(p, "ping").Body.(*core.Lambda), find(p, "pong").Body.(*core.Lambda)
			old := b.Param
			b.Param = a.Param
			core.Walk(b, func(e core.Expr) bool {
				if v, ok := e.(*core.Var); ok && v.Sym == old {
					v.Sym = a.Param
				}
				return true
			})
		}, "n is bound twice"},
		"a recursive definition that does not say so": {func(p *core.Program) {
			for _, step := range p.Entries[0].Steps {
				if step.Group != nil && step.Group.Bindings[0].Sym.Name == "ping" {
					step.Group.Recursive = false
				}
			}
		}, "a group of 2 that is not recursive"},
		"something of a later module": {func(p *core.Program) {
			p.Modules = append([]*core.Module{p.Modules[len(p.Modules)-1]}, p.Modules[:len(p.Modules)-1]...)
		}, "is not declared here or in a module before this one"},
		"two impls for one type": {func(p *core.Program) {
			for _, step := range p.Entries[0].Steps {
				if step.Impl != nil {
					twin := *step.Impl
					p.Entries[0].Steps = append(p.Entries[0].Steps, core.Step{Impl: &twin})
					return
				}
			}
		}, "there is another one"},
		"a constant before one that it mentions": {func(p *core.Program) {
			step := func(name string) int {
				return slices.IndexFunc(p.Entries[0].Steps, func(s core.Step) bool { return s.Group != nil && s.Group.Bindings[0].Sym.Name == name })
			}
			s, i, j := p.Entries[0].Steps, step("four"), step("five")
			s[i], s[j] = s[j], s[i]
		}, "five: four comes later"},
		"an impl before a definition that it mentions": {func(p *core.Program) {
			s := p.Entries[0].Steps
			i := slices.IndexFunc(s, func(s core.Step) bool {
				return s.Impl != nil && s.Impl.Trait.Name == "Pretty" && s.Impl.Target.Type.Name == "Tree"
			})
			impl := s[i]
			copy(s[1:], s[:i])
			s[0] = impl
		}, "first comes later"},
		"a group of functions that do not use each other": {func(p *core.Program) {
			s := p.Entries[0].Steps
			i := slices.IndexFunc(s, func(s core.Step) bool { return s.Group != nil && s.Group.Bindings[0].Sym.Name == "double" })
			s[i].Group = &core.Group{Recursive: true, Bindings: []*core.Binding{find(p, "double"), find(p, "unit")}}
			j := slices.IndexFunc(s, func(s core.Step) bool { return s.Group != nil && s.Group.Bindings[0].Sym.Name == "unit" })
			p.Entries[0].Steps = slices.Delete(s, j, j+1)
		}, "a recursive group with parts that do not use each other"},
		"a name that cannot be mentioned": {func(p *core.Program) {
			find(p, "double").Body.(*core.Lambda).Param.Name = "_"
		}, "nothing can mention _"},
		"a field twice in a pattern": {func(p *core.Program) {
			core.Walk(find(p, "parts").Body, func(e core.Expr) bool {
				if m, ok := e.(*core.Match); ok {
					pat := m.Arms[0].Pat.(*core.PRecord)
					pat.Fields = append(pat.Fields, core.PField{Name: "name", Pat: &core.PWild{Node: core.Node{Ty: types.TString, At: pat.At}}})
				}
				return true
			})
		}, "field name is there twice"},
		"an alternative without a variable": {func(p *core.Program) {
			alts := find(p, "middle").Body.(*core.Lambda).Body.(*core.Match).Arms[0].Pat.(*core.POr).Alts
			alts[1] = &core.PWild{Node: core.Node{Ty: alts[1].Type(), At: alts[1].Place()}}
		}, "an alternative with 0 variables, and the first one has 1"},
		"an alternative with another variable": {func(p *core.Program) {
			alts := find(p, "middle").Body.(*core.Lambda).Body.(*core.Match).Arms[0].Pat.(*core.POr).Alts
			v := alts[0].(*core.PCtor).Args[0].(*core.PVar)
			alts[0].(*core.PCtor).Args[0] = &core.PVar{Node: v.Node, Sym: symbol.NewLocal("other", v.At)}
		}, "n is not in the first alternative"},
		"only one alternative": {func(p *core.Program) {
			or := find(p, "middle").Body.(*core.Lambda).Body.(*core.Match).Arms[1].Pat.(*core.POr)
			or.Alts = or.Alts[:1]
		}, "1 alternatives"},
		"Type:member for something else": {func(p *core.Program) {
			use(find(p, "five"), "four").ByType = true
		}, "four is no method"},
		"an entry that is no module of the program": {func(p *core.Program) {
			p.Entries = append(p.Entries, &core.Module{ID: &symbol.Module{Path: "Other"}})
		}, "this one is not in the program"},
		"tests in a module that is no entry": {func(p *core.Program) {
			p.Modules[0].Tests = p.Entries[0].Tests
		}, "it has tests, but is no entry module"},
		"a part that is not in the whole": {func(p *core.Program) {
			use(find(p, "five"), "four").At = find(p, "double").Body.Place()
		}, "which is not in what it is a part of"},
		"an impl in the module that needs it": {func(p *core.Program) {
			for _, m := range p.Modules {
				for i, step := range m.Steps {
					if step.Impl != nil && step.Impl.Derived && step.Impl.Target.Type == symbol.Tuple {
						m.Steps = slices.Delete(m.Steps, i, i+1)
						p.Entries[0].Steps = slices.Insert(p.Entries[0].Steps, 0, step)
						return
					}
				}
			}
			t.Error("there is no derived impl")
		}, "it belongs to Std:Prelude"},
		"an impl of a later trait in the module that needs it": {func(p *core.Program) {
			for _, m := range p.Modules {
				for i, step := range m.Steps {
					if step.Impl != nil && step.Impl.Derived && step.Impl.Trait.Name == "Encode" && step.Impl.Target.Type.Name == "Maybe" {
						m.Steps = slices.Delete(m.Steps, i, i+1)
						p.Entries[0].Steps = slices.Insert(p.Entries[0].Steps, 0, step)
						return
					}
				}
			}
			t.Error("there is no derived impl")
		}, "it belongs to Std:Json"},
		"an impl for functions": {func(p *core.Program) {
			for _, m := range p.Modules {
				for _, step := range m.Steps {
					if step.Impl != nil && step.Impl.Target.Type == symbol.Fun {
						use(find(p, "one"), "show").Evidence[0] = &core.ByImpl{Impl: step.Impl, Types: []types.Type{types.TInt, types.TInt}}
						return
					}
				}
			}
			t.Error("no function was shown")
		}, "the impl for functions is only there for derived impls"},
		"the position of something without constructors": {func(p *core.Program) {
			core.Walk(derived(t, p, "Ord", "Day").Methods[0].Body, func(e core.Expr) bool {
				if at, ok := e.(*core.Position); ok {
					at.Value = &core.Int{Node: core.Node{Ty: types.TInt, At: at.At}}
				}
				return true
			})
		}, "the values of type Int have no constructors"},
		"the position of a record": {func(p *core.Program) {
			core.Walk(derived(t, p, "Ord", "Day").Methods[0].Body, func(e core.Expr) bool {
				if at, ok := e.(*core.Position); ok {
					place := types.TCon{Sym: find(p, "older").Body.Type().(types.TCon).Args[0].(types.TCon).Sym}
					place.Sym = p.TypeOf(place.Sym).Ctors[0].Args[2].(types.TCon).Sym
					at.Value = &core.Record{Node: core.Node{Ty: place, At: at.At}, Fields: []core.Field{
						{Name: "city", Value: &core.String{Node: core.Node{Ty: types.TString, At: at.At}}},
						{Name: "size", Value: &core.Float{Node: core.Node{Ty: types.TFloat, At: at.At}}},
					}}
				}
				return true
			})
		}, "the values of type Place have no constructors"},
		"NaN in an operator for another type": {func(p *core.Program) {
			core.Walk(find(p, "sooner").Body, func(e core.Expr) bool {
				if b, ok := e.(*core.Binary); ok {
					b.NaNLast = true
				}
				return true
			})
		}, "NaNLast for Lt of "},
		"a constructor that is not for a derived impl": {func(p *core.Program) {
			derived(t, p, "Eq", "Day").Derived = false
		}, "only a derived impl asks for the constructor of a value"},
		"a pattern that ends before it starts": {func(p *core.Program) {
			core.Walk(find(p, "parts").Body, func(e core.Expr) bool {
				if m, ok := e.(*core.Match); ok {
					m.Arms[0].Pat.(*core.PRecord).At.EndLine = 1
				}
				return true
			})
		}, "has no place in the source"},
	} {
		t.Run(name, func(t *testing.T) {
			p := treeOf(t, everything)
			tt.breaks(p)
			if err := core.Verify(p); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("want %q, got %v", tt.want, err)
			}
		})
	}
}

// derived returns a derived impl of the entry module.
func derived(t *testing.T, p *core.Program, trait, of string) *core.Impl {
	t.Helper()
	for _, step := range p.Entries[0].Steps {
		if i := step.Impl; i != nil && i.Derived && i.Trait.Name == trait && i.Target.Type.Name == of {
			return i
		}
	}
	t.Fatalf("there is no derived impl %s %s", trait, of)
	return nil
}

// The methods of an impl are in the order of the declaration that TraitOf returns.
func TestTraitOf(t *testing.T) {
	p := treeOf(t, everything)
	for _, m := range p.Modules {
		for _, step := range m.Steps {
			if step.Impl == nil {
				continue
			}
			trait := p.TraitOf(step.Impl.Trait)
			if trait == nil || trait.Sym != step.Impl.Trait || len(trait.Methods) != len(step.Impl.Methods) {
				t.Fatalf("%s: got %v", step.Impl.Trait.Name, trait)
			}
			for i, b := range step.Impl.Methods {
				if trait.Methods[i].Sym != b.Sym {
					t.Errorf("%s: %s is not method %d of it", trait.Sym.Name, b.Sym.Name, i)
				}
			}
		}
	}
	if p.TraitOf(symbol.Num) != nil {
		t.Error("Num is not declared anywhere")
	}
}
