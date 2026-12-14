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

trait Pair a where
    one : a -> Int
    other : a -> Int

impl Pair Int where
    one a = a
    other a = 0 - a

ones x = one x

-- impls that get their arguments from a function that lacks them, or not all at once
trait Sum a where
    sum : a -> Int -> Int -> Int

impl Sum Bool where
    sum _ = plus 1

impl Sum Int where
    sum a = if a == 0 then plus a else plus 2

plus a b c = a + b + c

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

type Day = Monday | Tuesday Int | Wednesday Day | Thursday

sooner a b = a < b && a == b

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

-- loops: one with dictionaries that stay the same and some that do not, one for two
-- functions, and local ones
rounds : (Show a, Show b) => Int -> a -> b -> String -> String
rounds n x y text = if n == 0 then text ++ show [x] else rounds (n - 1) x y (text ++ label 1 [y])

nest : Show a => Int -> a -> String
nest n x = if n == 0 then show x else nest (n - 1) [x]

back n x = if n == 0 then show x else forth x (n - 1)

forth x n = match n
    when 0 -> "0"
    when _ -> back (n - 1) x

more n =
    let rec up i acc = if i == n then acc else up (i + 1) (i :: acc)
    in
    let rec
        one i = if i == 0 then up 0 [] else two_ (i - 1) i
        and two_ i j = if i == j then [] else one i
    in one n

partly = label 1

total n =
    let rec go i = if i == 0 then total (n - 1) else if n == 0 then i else go (i - 1)
    in go n

-- step is also used as a value, so it exists twice, with all that is in it
stepped : Show a => Int -> a -> String
stepped n x =
    let step y =
        let
            pairs = [[], []]
            text z = show (z, y)
        in
        let rec again i z = if text z == "" then show pairs else if i == 0 then stepped (n - 1) y else again (i - 1) z
        in if show ([1] :: pairs) == "" then show (["a"] :: pairs) else again 2 [n]
    in if n == 0 then show x else if n == 3 then same step x else step x

same f = f

arithmetic x y = [x + y, x - y, x * y, x / y, -x]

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

twos = stepped 5 1 ++ local "" ++ ping 3 1 "a" ++ two 1 "x" 2 ++ rounds 1 "" 2 "" ++ nest 2 1 ++ back 1 2 ++ partly 1 ++ show (more 2)

-- needs twos, but only through the impl
late = show (Place "x" 1.0) ++ list (Place "x" 1.0) ++ show (sumOf 1 + sumOf true)

sumOf x = sum x 1 2

list : Show a => a -> String
list x = show [x]

impl Show Place where
    show _ = twos

main args = if sooner Monday Thursday then 1 else kind [(make (blocks 1), ""), (make (steps args), ""), (older (make late), "x")] + (arithmetic 1 2 |> first2) + total 1 + (arithmetic 1.5 2.0 |> count)

first2 xs = match xs
    when [_, x|_] -> x
    when _ -> 1

count xs = match xs
    when [] -> 0
    when [_|rest] -> 1 + count rest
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

// waitingThings has everything that may wait for a message, for which ir.Waiting puts something into the program.
const waitingThings = `
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (try)

type Msg = Ask (Pid Int) | Do (Int -> Int)

type Job = { run : Int -> Int, name : String }

type Two a = Two a a

type Made = Made (Int -> Int) | Nobody

external make : () -> Made

external keep : a -> ()

external kept : () -> a

fetch _ = kept ()

trait Source a where
    next : a -> Int
    later : Int -> a -> Int

impl Source Int where
    next n = n
    later a b = a + b

type Worker = Worker (Pid Msg)

impl Source Worker where
    next w = match w
        when Worker pid -> call pid Ask
    later _ = next

ask : Pid Msg -> Int
ask pid = call pid Ask

each f xs = match xs
    when [] -> []
    when [x|rest] -> f x :: each f rest

both a b = next a + later 1 b

jobs pid = [Job { run = \n -> ask pid + n, name = "asks" }, Job { run = same, name = "same" }]

same n = n

runs job =
    let other = { job | run = same }
    in job.run 1 + other.run 2

loop me f n =
    let stop m = if m == 0 then n else loop me f (n - 1)
    in match receiveTimeout me 5
        when Just (Do g) -> stop (g n)
        when Just (Ask reply) -> let _ = send reply (f n) in stop 1
        when Nothing -> loop me f 0

worker = spawn \me -> loop me (\n -> n) 10

start = ask worker

quiet = each same [1] :: []

pick two = match two
    when Two a _ -> a

main args =
    let rec go f n = if n == 0 then f 0 else go f (n - 1)
    in
    let
        wait = \a b -> ask worker + a + b
        _ = each (wait 1) [1]
        _ = each runs (jobs worker)
        _ = try (\_ -> both 1 (Worker worker))
        _ = try (\_ -> 1 / 0)
        _ = tryCall worker Ask
        _ = match make ()
            when Made f -> f 1
            when Nobody -> 0
        _ = keep (Two same same)
        _ = match fetch ()
            when Two f _ -> f 1
        _ = send worker (Do (go ((pick (Two same (\n -> ask worker))))))
    in go same 1 + go (\n -> ask worker) 2 + (if start == 1 then same else (\n -> both n (Worker worker))) 1
`

// TestVerifyCatchesEveryChange changes one thing at a time in a program that is
// right: a type, a constraint, a name, a dictionary, how many arguments something takes, an
// operator, what is said about loops or about what waits. Verify has to notice all of it.
func TestVerifyCatchesEveryChange(t *testing.T) {
	t.Run("lowered", func(t *testing.T) {
		changeEverything(t, ir.Lower(checked(t, map[string]string{"Main": manyThings}), false), 1000)
	})
	t.Run("waiting", func(t *testing.T) {
		marked := ir.Waiting(ir.Shake(ir.Lower(checked(t, map[string]string{"Main": waitingThings}), false)))
		changeEverything(t, marked, 500)
		if changed := *marked; ir.Verify(&changed) == nil {
			if changed.Marked = false; ir.Verify(&changed) == nil {
				t.Error("nobody noticed that nobody has looked for what waits")
			}
		}
	})
}

// flipArrow returns a type with the first arrow the other way: it may wait, or not. It is nil if there is none.
func flipArrow(ty types.Type) types.Type {
	con, ok := ty.(types.TCon)
	if !ok {
		return nil
	}
	switch con.Sym {
	case symbol.Fun:
		return types.TCon{Sym: symbol.WaitingFun, Args: con.Args}
	case symbol.WaitingFun:
		return types.TCon{Sym: symbol.Fun, Args: con.Args}
	}
	for i, arg := range con.Args {
		if flipped := flipArrow(arg); flipped != nil {
			args := slices.Clone(con.Args)
			args[i] = flipped
			return types.TCon{Sym: con.Sym, Args: args}
		}
	}
	return nil
}

func changeEverything(t *testing.T, prog *ir.Program, atLeast int) {
	main := prog.Start.Sym.Module
	own := func(d ir.Decl) bool {
		switch d := d.(type) {
		case ir.DTrait:
			return d.Sym.Module == main
		case ir.DImpl:
			return d.Methods[0].Module == main
		case ir.DFuncs:
			return d.Funcs[0].Sym.Module == main
		case ir.DConst:
			return d.Sym.Module == main
		case ir.DType:
			return prog.Marked && d.Sym.Module == main
		}
		_, isDict := d.(ir.DDict)
		return isDict
	}
	stranger, strangeDict := symbol.NewLocal("stranger", diag.Span{}), &symbol.Symbol{Name: "strange", Kind: symbol.Dictionary}
	var otherImpl *ir.Impl
	for _, d := range prog.Decls {
		if d, ok := d.(ir.DImpl); ok {
			otherImpl = d.Impl
		}
	}

	// change returns a copy of the program with the n-th thing changed, and what
	// that was. It is "" if there is no such thing.
	change := func(n int) (*ir.Program, string) {
		what, at := "", ""
		used := map[*symbol.Symbol]bool{} // by the function around this place
		var parent any
		replace := func(of, with any) reflect.Value {
			if n--; n != -1 {
				return reflect.ValueOf(of)
			}
			what = fmt.Sprintf("%T %v to %v in %s", of, of, with, at)
			return reflect.ValueOf(with)
		}
		var copyOf func(v reflect.Value) reflect.Value
		copyOf = func(v reflect.Value) reflect.Value {
			out := reflect.New(v.Type()).Elem()
			out.Set(v)
			switch x := v.Interface().(type) {
			case *core.Type:
				if !prog.Marked {
					return out
				}
				changed := *x
				changed.Ctors = nil
				for _, c := range x.Ctors {
					ctor := *c
					ctor.Args = slices.Clone(c.Args)
					for i, arg := range c.Args {
						if flipped := flipArrow(arg); flipped != nil {
							ctor.Args[i] = replace(arg, flipped).Interface().(types.Type)
						}
					}
					changed.Ctors = append(changed.Ctors, &ctor)
				}
				return reflect.ValueOf(&changed)
			case *core.Impl, types.Target, *types.Param:
				return out
			case *ir.Impl:
				if x != nil && x != otherImpl {
					out.Set(replace(x, otherImpl))
				}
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
				if flipped := flipArrow(x); flipped != nil && what == "" {
					out.Set(replace(x, flipped))
				}
				return out
			case []*symbol.Symbol:
				if len(x) > 0 {
					out.Set(replace(x, x[1:]))
				}
				if len(x) > 1 && x[0] != x[1] && what == "" {
					out.Set(replace(x, append([]*symbol.Symbol{x[1], x[0]}, x[2:]...)))
				}
				return out
			case *symbol.Symbol:
				// Nobody minds another name for something that is not used
				if x != nil && x.Kind == symbol.Dictionary {
					if _, isParam := parent.(ir.DictParam); isParam && !used[x] {
						return out
					}
					out.Set(replace(x, strangeDict))
				} else if x != nil && x.Name != "_" && (x.Kind != symbol.Local || strings.HasPrefix(x.Name, "_t")) && v.CanInterface() {
					out.Set(replace(x, stranger))
				}
				return out
			}
			switch v.Kind() {
			case reflect.Pointer:
				if !v.IsNil() {
					if f, ok := v.Interface().(*ir.Func); ok {
						at = f.Sym.Name
						clear(used)
						ir.Refs(f.Body, func(s *symbol.Symbol) { used[s] = true })
					}
					out.Set(reflect.New(v.Type().Elem()))
					out.Elem().Set(copyOf(v.Elem()))
				}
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
				if d, ok := v.Interface().(ir.DType); ok { // nobody else than Lower makes the rest
					out.FieldByName("Decl").Set(copyOf(reflect.ValueOf(d.Decl)))
					return out
				}
				for i := range v.NumField() {
					switch v.Type().Field(i).Name {
					case "Op":
						out.Field(i).Set(replace(v.Field(i).String(), "Nothing"))
					case "Fixed", "Loop", "Joined", "Waits":
						before := what
						if out.Field(i).Set(replace(v.Field(i).Bool(), !v.Field(i).Bool())); what != before {
							what += fmt.Sprintf(" (%s of a %s)", v.Type().Field(i).Name, v.Type())
						}
					case "Params":
						if v.Field(i).Kind() == reflect.Int {
							out.Field(i).Set(replace(int(v.Field(i).Int()), int(v.Field(i).Int())+1))
							continue
						}
						fallthrough
					default:
						parent = v.Interface()
						out.Field(i).Set(copyOf(v.Field(i)))
					}
				}
			}
			return out
		}
		changed := *prog
		changed.Decls = slices.Clone(prog.Decls)
		for i, d := range changed.Decls {
			if own(d) {
				at = fmt.Sprintf("%T", d)
				changed.Decls[i] = copyOf(reflect.ValueOf(&d).Elem()).Interface().(ir.Decl)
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
	if n < atLeast {
		t.Errorf("only %d changes", n)
	}
	if err := ir.Verify(prog); err != nil {
		t.Errorf("the program itself was changed: %v", err)
	}
}

// TestVerifyCatchesMistakes breaks a program in ways that a lowering could.
func TestVerifyCatchesMistakes(t *testing.T) {
	constant := func(p *ir.Program, name string) (int, ir.DConst) {
		i := slices.IndexFunc(p.Decls, func(d ir.Decl) bool { c, ok := d.(ir.DConst); return ok && c.Sym.Name == name })
		return i, p.Decls[i].(ir.DConst)
	}
	function := func(p *ir.Program, name string) (found *ir.Func) {
		for _, d := range p.Decls {
			if d, ok := d.(ir.DFuncs); ok {
				for _, f := range d.Funcs {
					if f.Sym.Name == name {
						found = f
					}
				}
			}
		}
		return found
	}
	impl := func(p *ir.Program, trait, target string) int {
		return slices.IndexFunc(p.Decls, func(d ir.Decl) bool {
			l, ok := d.(ir.DImpl)
			return ok && l.Decl.Trait.Name == trait && l.Decl.Target.String() == target
		})
	}
	dict := func(p *ir.Program, name string) (int, ir.DDict) {
		i := slices.IndexFunc(p.Decls, func(d ir.Decl) bool { x, ok := d.(ir.DDict); return ok && x.Sym.Name == name })
		return i, p.Decls[i].(ir.DDict)
	}
	// steps calls change for each step of a function, and replaces it
	var steps func(e ir.Expr, change func(ir.Expr) ir.Expr) ir.Expr
	steps = func(e ir.Expr, change func(ir.Expr) ir.Expr) ir.Expr {
		switch x := change(e).(type) {
		case ir.ELet:
			x.Body = steps(x.Body, change)
			return x
		case ir.ELetDict:
			x.Body = steps(x.Body, change)
			return x
		case ir.EComplex:
			switch c := x.C.(type) {
			case ir.CIf:
				c.Then, c.Else = steps(c.Then, change), steps(c.Else, change)
				x.C = c
			case ir.CMatch:
				for i, arm := range c.Arms {
					c.Arms[i].Body = steps(arm.Body, change)
				}
			}
			return x
		default:
			return x
		}
	}
	// ctors changes the only expression of a derived impl for Day that asks for constructors
	ctors := func(p *ir.Program, impl string, change func(ir.CExpr) ir.CExpr) {
		f := function(p, impl)
		f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
			if x, ok := e.(ir.ELet); ok {
				switch x.Bind.(type) {
				case ir.CPosition, ir.CSameCtor:
					x.Bind = change(x.Bind)
				}
				return x
			}
			return e
		})
	}
	for name, tt := range map[string]struct {
		breaks func(p *ir.Program)
		want   string
	}{
		"the position of a number": {func(p *ir.Program) {
			ctors(p, "Day:compare", func(ir.CExpr) ir.CExpr { return ir.CPosition{Value: ir.AInt{}} })
		}, "the values of type Int have no constructors"},
		"the constructors of two numbers": {func(p *ir.Program) {
			ctors(p, "Day:eq", func(ir.CExpr) ir.CExpr { return ir.CSameCtor{Left: ir.AInt{}, Right: ir.AInt{}} })
		}, "the values of type Int have no constructors"},
		"the constructors of values of two types": {func(p *ir.Program) {
			ctors(p, "Day:eq", func(c ir.CExpr) ir.CExpr { return ir.CSameCtor{Left: c.(ir.CSameCtor).Left, Right: ir.AInt{}} })
		}, "the right side"},
		"a constant comes before one that it mentions": {func(p *ir.Program) {
			i, a := constant(p, "a1")
			j, b := constant(p, "a2")
			p.Decls[i], p.Decls[j] = b, a
		}, "a2: it needs Main.a1, which comes later"},
		"a constant comes before one that only an impl needs": {func(p *ir.Program) {
			i, a := constant(p, "twos")
			j, b := constant(p, "late")
			p.Decls[i], p.Decls[j] = b, a
		}, "late: it needs Main.twos, which comes later"},
		"functions after constants": {func(p *ir.Program) { slices.Reverse(p.Decls) }, "comes too late"},
		"an impl that a dictionary is made of is gone": {func(p *ir.Program) {
			i := impl(p, "Show", "Int")
			p.Decls = slices.Delete(p.Decls, i, i+1)
		}, "the program has no impl Show Int"},
		"a dictionary that another one needs is gone": {func(p *ir.Program) {
			i, _ := dict(p, "Show_Int")
			p.Decls = slices.Delete(p.Decls, i, i+1)
		}, "needs Show_Int, which does not exist there"},
		"a dictionary is there twice": {func(p *ir.Program) {
			i, d := dict(p, "Show_Int")
			d.Sym = &symbol.Symbol{Name: "again", Kind: symbol.Dictionary}
			p.Decls = slices.Insert(p.Decls, i+1, ir.Decl(d))
		}, "again is the same as Show_Int"},
		"a dictionary is made for each call instead of once": {func(p *ir.Program) {
			_, d := dict(p, "Show_String")
			d.Sym = &symbol.Symbol{Name: "again", Kind: symbol.Dictionary}
			d.Impl = p.Decls[impl(p, "Show", "Place")].(ir.DImpl).Impl
			i, _ := dict(p, "Show_Place")
			p.Decls = slices.Delete(p.Decls, i, i+1)
			f := function(p, "list")
			f.Body = ir.ELetDict{DictDef: d.DictDef, Body: f.Body}
		}, "again depends on nothing, and would be made each time"},
		"a dictionary is made in each round instead of once": {func(p *ir.Program) {
			f := function(p, "rounds")
			f.Body = ir.ELetDict{DictDef: f.Entry[0], Body: f.Body}
			f.Entry = f.Entry[1:]
		}, "is made in each round, but stays the same"},
		"a dictionary is made in a function that does not get what it depends on": {func(p *ir.Program) {
			f := function(p, "nest")
			f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
				if d, ok := e.(ir.ELetDict); ok {
					s := symbol.NewLocal("f", diag.Span{})
					ty := types.TFun(types.TInt, types.TString)
					d.Body = ir.EAtom{A: ir.AString{}}
					return ir.ELet{Sym: s, Scheme: types.Scheme{Ty: ty}, Bind: ir.CLambda{Params: []ir.Param{{Sym: symbol.NewLocal("_", diag.Span{}), Ty: types.TInt}}, Body: d, Ty: ty}, Body: ir.EAtom{A: ir.AString{}}}
				}
				return e
			})
		}, "is made in a function that gets nothing of what it depends on"},
		"a dictionary that changes is made once": {func(p *ir.Program) {
			f := function(p, "nest")
			f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
				if d, ok := e.(ir.ELetDict); ok {
					f.Entry = append(f.Entry, d.DictDef)
					return d.Body
				}
				return e
			})
		}, "depends on what a jump changes"},
		"the methods of an impl are swapped": {func(p *ir.Program) {
			ms := p.Decls[impl(p, "Pair", "Int")].(ir.DImpl).Methods
			ms[0], ms[1] = ms[1], ms[0]
		}, "is not its"},
		"the methods of a trait are swapped": {func(p *ir.Program) {
			i := slices.IndexFunc(p.Decls, func(d ir.Decl) bool { x, ok := d.(ir.DTrait); return ok && x.Sym.Name == "Pair" })
			ms := p.Decls[i].(ir.DTrait).Methods
			ms[0], ms[1] = ms[1], ms[0]
		}, "stands where"},
		"a method of the wrong impl": {func(p *ir.Program) {
			wrong := function(p, "String:show")
			f := function(p, "Int:two")
			f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
				if let, ok := e.(ir.ELet); ok {
					if c, ok := let.Bind.(ir.CCall); ok && c.Sym.Name == "Int:show" {
						c.Sym = wrong.Sym
						let.Bind = c
						return let
					}
				}
				return e
			})
		}, "argument 1 of String:show"},
		"another method with the same type": {func(p *ir.Program) {
			f := function(p, "ones")
			f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
				if c, ok := e.(ir.EComplex); ok {
					call := c.C.(ir.CCall)
					call.Sym = call.Sym.Owner
					for _, d := range p.Decls {
						if d, ok := d.(ir.DTrait); ok && d.Sym == call.Sym {
							call.Sym = d.Methods[1].Sym
						}
					}
					return ir.EComplex{C: call}
				}
				return e
			})
		}, "it mentions other, which it does not in the typed tree"},
		"a tail call that is no jump": {func(p *ir.Program) {
			f := function(p, "back")
			f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
				if j, ok := e.(ir.EJump); ok {
					return ir.EComplex{C: ir.CCall{Callee: j.Callee, Args: j.Args, Ty: j.Ty}}
				}
				return e
			})
		}, "a tail call of forth is no jump"},
		"a circle of tail calls": {func(p *ir.Program) {
			f := function(p, "stepped")
			e := f.Body.(ir.EFuncs)
			step := e.Groups[0].Funcs[0]
			e.Groups = e.Groups[:1]
			e.Body = steps(e.Body, func(e ir.Expr) ir.Expr {
				if j, ok := e.(ir.EJump); ok && j.Sym.CopyOf == step.Sym {
					j.Sym = step.Sym
					return ir.EComplex{C: ir.CCall{Callee: j.Callee, Args: j.Args, Ty: j.Ty}}
				}
				return e
			})
			f.Body = e
			for i, d := range p.Decls { // now it has no jumps
				if d, ok := d.(ir.DFuncs); ok && d.Funcs[0] == f {
					d.Loop, f.Dicts[0].Fixed = false, false
					p.Decls[i] = d
				}
			}
		}, "tail calls lead from step back to it, but are no jumps"},
		"a jump out of the middle": {func(p *ir.Program) {
			f := function(p, "nest")
			f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
				if j, ok := e.(ir.EJump); ok {
					s := symbol.NewLocal("x", diag.Span{})
					return ir.ELet{Sym: s, Scheme: types.Scheme{Ty: types.TString}, Bind: ir.CBlock{Body: j}, Body: ir.EAtom{A: ir.AVar{Sym: s, Ty: types.TString}}}
				}
				return e
			})
		}, "not from the end of a function"},
		"a function that is joined is called": {func(p *ir.Program) {
			f := function(p, "total")
			e := f.Body.(ir.EFuncs)
			j := e.Body.(ir.EJump)
			s := symbol.NewLocal("x", diag.Span{})
			e.Body = ir.ELet{Sym: s, Scheme: types.Scheme{Ty: j.Ty}, Bind: ir.CCall{Callee: j.Callee, Args: j.Args, Ty: j.Ty}, Body: j}
			f.Body = e
		}, "go is joined to the function around it, but is used as a function"},
		"a joined function that only itself jumps to": {func(p *ir.Program) {
			f := function(p, "total")
			e := f.Body.(ir.EFuncs)
			e.Body = ir.EAtom{A: ir.AInt{}}
			f.Body = e
		}, "go is joined, but no jump leads to it"},
		"a joined function in a value": {func(p *ir.Program) {
			f := function(p, "total")
			s := symbol.NewLocal("x", diag.Span{})
			f.Body = ir.ELet{Sym: s, Scheme: types.Scheme{Ty: types.TInt}, Bind: ir.CBlock{Body: f.Body}, Body: ir.EAtom{A: ir.AVar{Sym: s, Ty: types.TInt}}}
		}, "go is joined to something that is no function"},
		"an impl gets arguments one by one that it could take at once": {func(p *ir.Program) {
			f := function(p, "Bool:sum")
			last := f.Params[2]
			f.Params = f.Params[:2]
			c := f.Body.(ir.EComplex).C.(ir.CCall)
			f.Body = ir.EComplex{C: ir.CPartial{Callee: c.Callee, Args: c.Args[:2], Ty: types.TFun(last.Ty, c.Ty)}}
		}, "Bool:sum has 2 parameters, and should have 3"},
		"an impl waits for an argument before it does something": {func(p *ir.Program) {
			f := function(p, "Int:sum")
			arg, rest := symbol.NewLocal("b", diag.Span{}), symbol.NewLocal("x", diag.Span{})
			_, ty, _ := types.SplitFun(f.Scheme.Ty)
			_, result, _ := types.SplitFun(ty)
			f.Params = append(f.Params, ir.Param{Sym: arg, Ty: types.TInt})
			f.Body = ir.ELet{Sym: rest, Scheme: types.Scheme{Ty: ty}, Bind: ir.CBlock{Body: f.Body}, Body: ir.EComplex{C: ir.CApp{
				Func: ir.AVar{Sym: rest, Ty: ty}, Arg: ir.AVar{Sym: arg, Ty: types.TInt}, Ty: result}}}
		}, "Int:sum has 2 parameters, and should have 1"},
		"a type is gone": {func(p *ir.Program) {
			i := slices.IndexFunc(p.Decls, func(d ir.Decl) bool { x, ok := d.(ir.DType); return ok && x.Sym.Name == "User" })
			p.Decls = slices.Delete(p.Decls, i, i+1)
		}, "User of the program"},
		"a definition twice": {func(p *ir.Program) { _, d := constant(p, "a1"); p.Decls = append(p.Decls, d) }, "Main.a1: it is defined twice"},
		"an impl twice": {func(p *ir.Program) {
			i := impl(p, "Show", "Int")
			p.Decls = slices.Insert(p.Decls, i, p.Decls[i])
		}, "impl Show Int: it is there twice"},
		"a match without its last arm": {func(p *ir.Program) {
			f := function(p, "kind")
			m := f.Body.(ir.EComplex).C.(ir.CMatch)
			m.Arms = m.Arms[:2]
			f.Body = ir.EComplex{C: m}
		}, "for which there may be no arm"},
		"a match without arms": {func(p *ir.Program) {
			f := function(p, "kind")
			m := f.Body.(ir.EComplex).C.(ir.CMatch)
			m.Arms = nil
			f.Body = ir.EComplex{C: m}
		}, "a match without arms"},
		"a field twice in a record": {func(p *ir.Program) {
			f := function(p, "make")
			steps(f.Body, func(e ir.Expr) ir.Expr {
				if x, ok := e.(ir.EComplex); ok {
					fields := x.C.(ir.CRecord).Fields
					fields[1] = fields[0]
				}
				return e
			})
		}, "is there twice"},
		"an operator where an impl has to compare": {func(p *ir.Program) {
			f := function(p, "label")
			f.Body = steps(f.Body, func(e ir.Expr) ir.Expr {
				if x, ok := e.(ir.ELet); ok {
					if call, ok := x.Bind.(ir.CCall); ok && call.Sym.Name == "Ordering:eq" {
						x.Bind = ir.CBinop{Op: "Eq", Left: call.Args[0], Right: call.Args[1], Ty: types.TBool}
						return x
					}
				}
				return e
			})
		}, "Eq compares values of type Ordering without their impl"},
		"it starts with something else": {func(p *ir.Program) { p.Start.Sym = function(p, "kind").Sym }, "starts with something else than the main"},
		"it starts with nothing":        {func(p *ir.Program) { p.Start = nil }, "starts with something else than the main"},
		"a definition that the typed tree does not have": {func(p *ir.Program) {
			p.Decls = append(p.Decls, ir.DConst{Sym: &symbol.Symbol{Name: "new", Kind: symbol.Value, Module: p.Start.Sym.Module}, Scheme: types.Scheme{Ty: types.TInt}, Body: ir.EAtom{A: ir.AInt{}}})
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
