package codegen_test

import (
	"fmt"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/diag"
)

// TestRandomPrograms makes random programs that use values of many types in many ways, and requires
// that both targets print the same.
//
// This is about the Go code. There a value has a certain type in one place and is an any in another,
// and a missing or wrong conversion between the two is either an error of go build, or stops the program
// when that code runs. JavaScript has no such types, so what it prints is right in this respect.
// The programs have everything that such a conversion depends on: types with and without
// parameters, with constructors of all kinds, records, functions in records, lists and other types,
// partial application, functions that take and return functions, companion functions and their types
// (host_test.go), general functions and local ones that are used with one type or with several, second
// names for such functions and for partial applications of them, loops, traits whose methods take and return different
// types, patterns in patterns, and general values. Local definitions with a signature and without one, which can go on
// with others that work for another type. And values of all types that a companion file keeps and gives back.
//
// In every second group, a function that many others use asks an actor. So most of the program may wait for a message,
// also the functions that companion files call, and ir.Waiting has to follow it through all these types.
//
// REX_SEEDS=1000-1500 tries other programs.
func TestRandomPrograms(t *testing.T) {
	first, last := 0, 80
	if seeds := os.Getenv("REX_SEEDS"); seeds != "" {
		from, to, _ := strings.Cut(seeds, "-")
		first, _ = strconv.Atoi(from)
		last, _ = strconv.Atoi(to)
	}
	// A program that does not compile would hide the others, so there are only some in each
	const together = 20
	dir := t.TempDir()
	for name, text := range hostFiles {
		if err := os.MkdirAll(filepath.Join(dir, "src"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	checkProgram := func(target, code string) (*compile.Result, error) {
		main := filepath.Join(dir, "src", "Main.rex")
		return compile.Check(compile.Options{Path: main, Target: target, For: compile.Program, Contents: map[string]string{main: code}})
	}
	for from := first; from < last; from += together {
		t.Run(fmt.Sprintf("from %d", from), func(t *testing.T) {
			var code, calls strings.Builder
			prelude := programPrelude
			waits := from/together%2 == 1
			if waits {
				prelude = strings.Replace(prelude, "    make n = n + 1\n", "    make n = asked (n + 1)\n", 1) + askingPrelude
			}
			with := func(prelude, code, calls string) string {
				return prelude + code + "export\nmain _ =\n    let\n        _ = 0\n" + calls + "    in 0\n"
			}
			complete := func(code, calls string) string { return with(prelude, code, calls) }
			rejected, rejectedForCall := 0, 0
			for seed := from; seed < min(from+together, last); seed++ {
				g := newProgramGen(int64(seed))
				own, show := g.program(), ""
				for i, result := range g.results {
					show += fmt.Sprintf("        _ = println \"%d.%d: ${%s}\"\n", seed, i, result)
				}
				// A program can leave a type open that a trait or a field needs to know. All others are right, but for what
				// uses call: that is not always general, because call can start actors. Then it is right without that
				leavesOpen := func(err error) bool {
					return err != nil && (strings.Contains(err.Error(), "cannot tell which impl") || strings.Contains(err.Error(), "of a value of unknown type"))
				}
				if _, err := checkProgram("native", complete(own, show)); err != nil {
					if !leavesOpen(err) {
						_, other := checkProgram("native", with(programPrelude, own, show))
						if !waits || diag.Of(err).Kind == "Compiler error" || other != nil && !leavesOpen(other) {
							t.Fatalf("%v\nin\n%s", err, own)
						}
						rejectedForCall++
					} else {
						rejected++
					}
					continue
				}
				code.WriteString(own)
				calls.WriteString(show)
			}
			if rejected > together/4 || rejectedForCall > together/5 {
				t.Errorf("%d of the programs are rejected, and %d more that only call makes wrong", rejected, rejectedForCall)
			}
			program := complete(code.String(), calls.String())
			if keep := os.Getenv("REX_KEEP"); keep != "" { // for a look at it
				os.WriteFile(fmt.Sprintf("%s/from%d.rex", keep, from), []byte(program), 0644)
			}
			run := func(target string, run func(*testing.T, *compile.Result) (int, string)) string {
				r, err := checkProgram(target, program)
				if err != nil {
					t.Fatal(err)
				}
				_, out := run(t, r)
				return out
			}
			native, browser := run("native", runNative), run("browser", runNode)
			got, want := strings.Split(native, "\n"), strings.Split(browser, "\n")
			for i := range max(len(got), len(want)) {
				a, b := "nothing", "nothing"
				if i < len(got) {
					a = got[i]
				}
				if i < len(want) {
					b = want[i]
				}
				if a != b {
					about, _, _ := strings.Cut(b, ".")
					t.Fatalf("native:  %s\nbrowser: %s\nin\n%s", a, b, ownDeclarations(code.String(), about))
				}
			}
		})
	}
}

// ownDeclarations returns the code of one of several programs.
func ownDeclarations(code, seed string) string {
	var found []string
	for _, decl := range strings.Split(code, "\n\n") {
		if strings.Contains(decl, "P"+seed+"T") || strings.Contains(decl, "p"+seed+"f") {
			found = append(found, decl)
		}
	}
	return strings.Join(found, "\n\n")
}

const askingPrelude = `import Std:Process (Pid, spawn, send, receive, call)

echo = spawn \me ->
    let rec loop _ =
        match receive me
            when (reply, n) ->
                let _ = send reply n
                in loop ()
    in loop ()

asked : Int -> Int
asked n = call echo (\reply -> (reply, n))

`

const programPrelude = `import Host (Named, Wide, Look, Near, Far, Many, Side, L, R, M, Only, same, pair, applied, firstOf, checked, halves, upTo, named, widen, look, sideOf, nothing, keep, kept, limit, ratio)
import Std:IO (println)
import Std:List (map, filter, foldl, append, reverse, zip, length, indexedMap)
import Std:Math (toFloat)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

trait Mix a where
    mix : a -> a -> a
    make : Int -> a
    weigh : Int -> a -> Float
    parts : a -> [a]

impl Mix Int where
    mix a b = (a * 3 + b) % 1009
    make n = n + 1
    weigh n a = toFloat (a + n) / 4.0
    parts a = [a, a % 10]

impl Mix Float where
    mix a b = a * 0.5 + b * 0.1
    make n = toFloat n * 0.3
    weigh n a = a + toFloat n
    parts a = [a]

impl Mix String where
    mix a b = if a < b then a ++ "," else b
    make n = "s${n}"
    weigh n a = toFloat n
    parts a = []

impl Mix Bool where
    mix a b = a && not b
    make n = n % 2 == 0
    weigh n a = if a then 1.5 else toFloat n
    parts a = [a, not a]

impl Mix (List a) where
    mix a b =
        match (a, b)
            when ([x|_], [y|rest]) ->
                mix x y :: rest
            when _ ->
                append b a
    make n = [make n, make (n + 1)]
    weigh n a = foldl (\sum x -> sum + weigh n x) 0.0 a
    parts = map (\x -> [x])

impl Mix (Maybe a) where
    mix a b =
        match a
            when Just x ->
                (match b
                    when Just y ->
                        Just (mix x y)
                    when Nothing ->
                        a)
            when Nothing ->
                b
    make n = if n % 3 == 0 then Nothing else Just (make n)
    weigh n a =
        match a
            when Just x ->
                weigh (n + 1) x
            when Nothing ->
                0.25
    parts a = [a, Nothing]

impl Mix (a, b) where
    mix p q =
        match (p, q)
            when ((a, b), (c, d)) ->
                (mix a c, mix d b)
    make n = (make n, make (n + 2))
    weigh n p =
        match p
            when (a, b) ->
                weigh n a * weigh 1 b
    parts p = [p, mix p p]

twice : (a -> a) -> a -> a
twice f x = f (f x)

compose : (b -> c) -> (a -> b) -> a -> c
compose f g x = f (g x)

flip : (a -> b -> c) -> b -> a -> c
flip f x y = f y x

nan = 0.0 / 0.0

swap pair =
    match pair
        when (a, b) ->
            (b, a)

choose : Bool -> a -> a -> a
choose b x y = if b then x else y

ignore : a -> ()
ignore _ = ()

-- these say what the right side of a <- is
aMaybe : Maybe a -> Maybe a
aMaybe x = x

aResult : Result a b -> Result a b
aResult x = x

orElse : a -> Maybe a -> a
orElse other x =
    match x
        when Just value ->
            value
        when Nothing ->
            other

larger : Ord a => a -> a -> a
larger x y = if x > y then x else y

text : Show a => a -> String
text x = "<${x}>"

double : Num a => a -> a
double x = x + x

addAll : Num a => a -> [a] -> a
addAll start xs =
    let rec go sum rest =
        match rest
            when [] ->
                sum
            when [x|more] ->
                go (sum + x) more
    in go start xs

-- make says nothing about its type itself
made : Mix a => a -> Int -> a
made like n = mix (make n) like

-- a result that is a function, after something was done
picked : Int -> (a -> b) -> (a -> b) -> a -> b
picked n f g = if n % 2 == 0 then f else g

`

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// rty is a type of Rex. of is its name, or that of a type parameter if decl, args and the
// first letter say so.
type rty struct {
	of   string
	args []*rty
	decl *rdecl
}

// rdecl is a type that a program declares.
type rdecl struct {
	name   string
	params int // called a, b, ...
	record bool
	ctors  []rctor
}

type rctor struct {
	name   string
	args   []*rty
	fields []string
}

func plain(name string) *rty { return &rty{of: name} }
func rlist(of *rty) *rty     { return &rty{of: "List", args: []*rty{of}} }
func rfun(args ...*rty) *rty { // the last one is the result
	ty := args[len(args)-1]
	for _, arg := range slices.Backward(args[:len(args)-1]) {
		ty = &rty{of: "Fun", args: []*rty{arg, ty}}
	}
	return ty
}

var rInt, rFloat, rString, rBool, rUnit = plain("Int"), plain("Float"), plain("String"), plain("Bool"), plain("()")

func (t *rty) isParam() bool { return t.decl == nil && t.of[0] >= 'a' && t.of[0] <= 'z' }

// rex returns the type as it is written.
func (t *rty) rex() string {
	switch t.of {
	case "List":
		return "[" + t.args[0].rex() + "]"
	case "Tuple":
		parts := make([]string, len(t.args))
		for i, a := range t.args {
			parts[i] = a.rex()
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case "Fun":
		return t.args[0].atom() + " -> " + t.args[1].rex()
	}
	out := t.of
	for _, a := range t.args {
		out += " " + a.atom()
	}
	return out
}

func (t *rty) atom() string {
	if t.of == "Fun" || len(t.args) > 0 && t.of != "List" && t.of != "Tuple" {
		return "(" + t.rex() + ")"
	}
	return t.rex()
}

func (t *rty) is(other *rty) bool { return t.rex() == other.rex() }

// general reports whether there is a type parameter in the type.
func (t *rty) general() bool {
	return t.isParam() || slices.ContainsFunc(t.args, (*rty).general)
}

// with replaces type parameters.
func (t *rty) with(is map[string]*rty) *rty {
	if t.isParam() {
		if ty := is[t.of]; ty != nil {
			return ty
		}
		return t
	}
	if len(t.args) == 0 {
		return t
	}
	out := &rty{of: t.of, decl: t.decl}
	for _, a := range t.args {
		out.args = append(out.args, a.with(is))
	}
	return out
}

// fits finds out what type parameters have to stand for so that t becomes another type.
func (t *rty) fits(other *rty, is map[string]*rty) bool {
	if t.isParam() && is != nil {
		if known, ok := is[t.of]; ok && known != nil {
			return known.is(other)
		} else if ok {
			is[t.of] = other
			return true
		}
	}
	if t.of != other.of || len(t.args) != len(other.args) {
		return false
	}
	for i, a := range t.args {
		if !a.fits(other.args[i], is) {
			return false
		}
	}
	return true
}

// inside returns the types of the arguments of a constructor, for a value of type t.
func (t *rty) inside(c rctor) []*rty {
	is := map[string]*rty{}
	for i, a := range t.args {
		is[string(rune('a'+i))] = a
	}
	out := make([]*rty, len(c.args))
	for i, a := range c.args {
		out[i] = a.with(is)
	}
	return out
}

// hasFun reports whether a value of the type can contain a function.
func (t *rty) hasFun(seen map[*rdecl]bool) bool {
	if t.of == "Fun" || slices.ContainsFunc(t.args, func(a *rty) bool { return a.hasFun(seen) }) {
		return true
	}
	if t.decl == nil || seen[t.decl] {
		return false
	}
	seen[t.decl] = true
	return slices.ContainsFunc(t.decl.ctors, func(c rctor) bool {
		return slices.ContainsFunc(c.args, func(a *rty) bool { return a.hasFun(seen) })
	})
}

// has reports whether the type has an impl of a trait, if its type parameters do.
func (t *rty) has(trait string) bool {
	if t.isParam() {
		return true
	}
	all := !slices.ContainsFunc(t.args, func(a *rty) bool { return !a.has(trait) })
	switch trait {
	case "Show": // a type that the program declares can show functions, but is no argument of another one then
		return all && t.of != "Fun"
	case "Eq", "Ord":
		return !t.hasFun(map[*rdecl]bool{})
	case "Num":
		return t.of == "Int" || t.of == "Float"
	case "Mix":
		return all && (slices.Contains([]string{"Int", "Float", "String", "Bool", "List", "Maybe"}, t.of) || t.of == "Tuple" && len(t.args) == 2)
	}
	return false
}

// ---------------------------------------------------------------------------
// Programs
// ---------------------------------------------------------------------------

// rfunc is a function that code can call. The types that its type parameters stand for have to have
// the traits in needs.
type rfunc struct {
	name   string
	params []*rty
	result *rty
	vars   []string
	needs  map[string][]string
}

// rvar is a variable. vars are its own type parameters, if it is a general value.
type rvar struct {
	name string
	ty   *rty
	vars []string
}

// rscope is what code can mention at one place.
type rscope struct {
	vars   []rvar
	funcs  []rfunc
	params []string // type parameters
	named  []string // those of them that signatures around it name, so that a local one can too
}

func (s rscope) with(vars ...rvar) rscope {
	s.vars = append(slices.Clone(s.vars), vars...)
	return s
}

type programGen struct {
	*rand.Rand
	prefix  string
	names   int
	decls   []*rdecl
	library []rfunc
	funcs   []rfunc // at top level
	results []string
	keepers []string // the types for which there are functions that keep and give back a value
	// What the functions that are being written need of their type parameters
	needs map[string]map[string]bool
	// The type parameter of a local function that goes on with others, if every call can choose it
	each map[string]string
}

func newProgramGen(seed int64) *programGen {
	g := &programGen{Rand: rand.New(rand.NewSource(seed)), prefix: fmt.Sprint(seed), needs: map[string]map[string]bool{}, each: map[string]string{}}
	if g.library = libraryFuncs; g.Intn(2) == 0 {
		g.decls, g.library = slices.Clone(hostTypes), slices.Concat(libraryFuncs, hostFuncs)
	}
	return g
}

var (
	rA, rB, rC = plain("a"), plain("b"), plain("c")
	rMaybe     = func(of *rty) *rty { return &rty{of: "Maybe", args: []*rty{of}} }
	rPair      = func(a, b *rty) *rty { return &rty{of: "Tuple", args: []*rty{a, b}} }
)

// libraryFuncs are those of the prelude above and of the standard library.
var libraryFuncs = []rfunc{
	{"map", []*rty{rfun(rA, rB), rlist(rA)}, rlist(rB), []string{"a", "b"}, nil},
	{"filter", []*rty{rfun(rA, rBool), rlist(rA)}, rlist(rA), []string{"a"}, nil},
	{"foldl", []*rty{rfun(rB, rA, rB), rB, rlist(rA)}, rB, []string{"a", "b"}, nil},
	{"append", []*rty{rlist(rA), rlist(rA)}, rlist(rA), []string{"a"}, nil},
	{"reverse", []*rty{rlist(rA)}, rlist(rA), []string{"a"}, nil},
	{"zip", []*rty{rlist(rA), rlist(rB)}, rlist(rPair(rA, rB)), []string{"a", "b"}, nil},
	{"length", []*rty{rlist(rA)}, rInt, []string{"a"}, nil},
	{"indexedMap", []*rty{rfun(rInt, rA, rB), rlist(rA)}, rlist(rB), []string{"a", "b"}, nil},
	{"toFloat", []*rty{rInt}, rFloat, nil, nil},
	{"mix", []*rty{rA, rA}, rA, []string{"a"}, map[string][]string{"a": {"Mix"}}},
	{"weigh", []*rty{rInt, rA}, rFloat, []string{"a"}, map[string][]string{"a": {"Mix"}}},
	{"parts", []*rty{rA}, rlist(rA), []string{"a"}, map[string][]string{"a": {"Mix"}}},
	{"twice", []*rty{rfun(rA, rA), rA}, rA, []string{"a"}, nil},
	{"compose", []*rty{rfun(rB, rC), rfun(rA, rB), rA}, rC, []string{"a", "b", "c"}, nil},
	{"flip", []*rty{rfun(rA, rB, rC), rB, rA}, rC, []string{"a", "b", "c"}, nil},
	{"swap", []*rty{rPair(rA, rB)}, rPair(rB, rA), []string{"a", "b"}, nil},
	{"choose", []*rty{rBool, rA, rA}, rA, []string{"a"}, nil},
	{"orElse", []*rty{rA, rMaybe(rA)}, rA, []string{"a"}, nil},
	{"larger", []*rty{rA, rA}, rA, []string{"a"}, map[string][]string{"a": {"Ord"}}},
	{"text", []*rty{rA}, rString, []string{"a"}, map[string][]string{"a": {"Show"}}},
	{"double", []*rty{rA}, rA, []string{"a"}, map[string][]string{"a": {"Num"}}},
	{"addAll", []*rty{rA, rlist(rA)}, rA, []string{"a"}, map[string][]string{"a": {"Num"}}},
	{"picked", []*rty{rInt, rfun(rA, rB), rfun(rA, rB), rA}, rB, []string{"a", "b"}, nil},
}

func (g *programGen) name(start string) string {
	g.names++
	return fmt.Sprintf("%s%d", start, g.names)
}

func pickOne[T any](g *programGen, from []T) T { return from[g.Intn(len(from))] }

// program returns declarations, and puts expressions that use them into results.
func (g *programGen) program() string {
	var b strings.Builder
	for range 2 + g.Intn(4) {
		b.WriteString(g.declare())
	}
	for range 4 + g.Intn(4) {
		if g.Intn(4) == 0 {
			b.WriteString(g.loop())
		} else {
			b.WriteString(g.function())
		}
	}
	for _, f := range g.funcs {
		for range 2 {
			is := g.choose(f, nil, rscope{})
			if is == nil {
				continue
			}
			call, ty := g.call(f, is, rscope{}, 2), f.result.with(is)
			for ty.of == "Fun" {
				call, ty = fmt.Sprintf("(%s) %s", call, g.atom(ty.args[0], rscope{}, 1)), ty.args[1]
			}
			if ty.has("Show") {
				g.results = append(g.results, call)
			}
		}
	}
	for i, ty := range g.keepers {
		fmt.Fprintf(&b, "p%sfk%d : %s -> Int\np%sfk%d x = keep x\n\np%sfg%d : Int -> %s\np%sfg%d n = kept n\n\n", g.prefix, i, ty, g.prefix, i, g.prefix, i, ty, g.prefix, i)
	}
	return b.String()
}

// declare returns a new type.
func (g *programGen) declare() string {
	d := &rdecl{name: fmt.Sprintf("P%sT%d", g.prefix, len(g.decls)), params: max(0, g.Intn(4)-1)}
	var params []string
	for i := range d.params {
		params = append(params, string(rune('a'+i)))
	}
	head := strings.Join(append([]string{"type " + d.name}, params...), " ")
	field := func(self bool) *rty {
		if self && g.Intn(4) == 0 {
			ty := &rty{of: d.name, decl: d}
			for _, p := range params {
				ty.args = append(ty.args, plain(p))
			}
			return ty
		}
		return g.someType(params, 2)
	}
	if g.Intn(3) == 0 {
		d.record = true
		c := rctor{name: d.name}
		var parts []string
		for i := range 1 + g.Intn(6) {
			c.fields = append(c.fields, fmt.Sprintf("%s%d_%st%d", pickOne(g, []string{"x", "name", "type", "func"}), i, g.prefix, len(g.decls)))
			c.args = append(c.args, field(false))
			parts = append(parts, c.fields[i]+" : "+c.args[i].rex())
		}
		d.ctors = []rctor{c}
		g.decls = append(g.decls, d)
		return fmt.Sprintf("%s = { %s }\n\n", head, strings.Join(parts, ", "))
	}
	count, isEnum := 1+g.Intn(5), g.Intn(4) == 0
	var parts []string
	for i := range count {
		c := rctor{name: fmt.Sprintf("P%sC%d%c", g.prefix, len(g.decls), 'a'+i)}
		if !isEnum && (i > 0 || count == 1) { // the first one ends values that contain themselves
			for range g.Intn(4) {
				c.args = append(c.args, field(count > 1))
			}
		}
		text := c.name
		for _, a := range c.args {
			text += " " + a.atom()
		}
		d.ctors, parts = append(d.ctors, c), append(parts, text)
	}
	g.decls = append(g.decls, d)
	return fmt.Sprintf("%s = %s\n\n", head, strings.Join(parts, " | "))
}

// someType returns a type that can have some type parameters in it.
func (g *programGen) someType(params []string, depth int) *rty {
	if len(params) > 0 && g.Intn(3) == 0 {
		return plain(pickOne(g, params))
	}
	kind := g.Intn(17)
	if depth <= 0 {
		kind = g.Intn(8)
	}
	inner := func() *rty { return g.someType(params, depth-1) }
	switch {
	case kind < 3:
		return rInt
	case kind < 5:
		return rFloat
	case kind == 5:
		return rString
	case kind == 6:
		return rBool
	case kind == 7:
		return pickOne(g, []*rty{rUnit, rInt, rFloat})
	case kind < 10:
		return rlist(inner())
	case kind == 10:
		return rMaybe(inner())
	case kind == 11:
		return &rty{of: "Result", args: []*rty{inner(), inner()}}
	case kind < 14:
		ty := &rty{of: "Tuple", args: []*rty{inner(), inner()}}
		for g.Intn(3) == 0 {
			ty.args = append(ty.args, inner())
		}
		return ty
	case kind == 14:
		return rfun(inner(), inner())
	}
	if len(g.decls) == 0 {
		return rInt
	}
	d := pickOne(g, g.decls)
	ty := &rty{of: d.name, decl: d}
	for range d.params {
		ty.args = append(ty.args, inner())
	}
	return ty
}

// function returns a new function at top level. Later ones can call it.
func (g *programGen) function() string {
	f := rfunc{name: fmt.Sprintf("p%sf%d", g.prefix, len(g.funcs))}
	for range g.Intn(3) {
		f.vars = append(f.vars, g.name("t"))
	}
	for range 1 + g.Intn(4) {
		f.params = append(f.params, g.someType(f.vars, 2))
	}
	for _, v := range f.vars { // so that there is always a value of these types
		f.params = append(f.params, plain(v))
	}
	f.result = g.someType(f.vars, 2)
	sc, hasSignature := rscope{params: f.vars}, g.Intn(3) > 0
	if hasSignature {
		sc.named = f.vars
	}
	body := g.body(&f, sc, 3, 1, g.Intn(3) == 0)
	signature := ""
	if hasSignature {
		var needs []string
		for _, v := range f.vars {
			for _, trait := range f.needs[v] {
				needs = append(needs, trait+" "+v)
			}
		}
		if len(needs) > 0 {
			signature = "(" + strings.Join(needs, ", ") + ") => "
		}
		signature = fmt.Sprintf("%s : %s%s\n", f.name, signature, strings.ReplaceAll(rfun(append(slices.Clone(f.params), f.result)...).rex(), "Rounds", "Int"))
	}
	g.funcs = append(g.funcs, f)
	return signature + body + "\n"
}

// signature returns the signature of a local definition in a line of its own, or "" if it has none. That is so if its
// type has type parameters that are not in named or in vars, which are its own: those have no name there.
func (g *programGen) signature(name string, ty *rty, vars []string, needs map[string][]string, named []string, indent int) string {
	if !ty.onlyMentions(slices.Concat(named, vars)) {
		return ""
	}
	var constraints []string
	for _, v := range vars {
		for _, trait := range needs[v] {
			constraints = append(constraints, trait+" "+v)
		}
	}
	for _, v := range named { // what the signature around it says too can be repeated
		for _, trait := range slices.Sorted(maps.Keys(g.needs[v])) {
			if ty.mentions(v) && g.Intn(3) == 0 {
				constraints = append(constraints, trait+" "+v)
			}
		}
	}
	text := ""
	if len(constraints) > 0 {
		text = "(" + strings.Join(constraints, ", ") + ") => "
	}
	return fmt.Sprintf("%s%s : %s%s\n", strings.Repeat("    ", indent), name, text, strings.ReplaceAll(ty.rex(), "Rounds", "Int"))
}

// maybeSigned returns the signature of a value, or "".
func (g *programGen) maybeSigned(v rvar, sc rscope, indent int) string {
	if g.Intn(3) > 0 {
		return ""
	}
	return g.signature(v.name, v.ty, v.vars, nil, sc.named, indent)
}

// onlyMentions reports whether all type parameters in the type are among some.
func (t *rty) onlyMentions(params []string) bool {
	if t.isParam() && t.of != "Rounds" && !slices.Contains(params, t.of) {
		return false
	}
	return !slices.ContainsFunc(t.args, func(a *rty) bool { return !a.onlyMentions(params) })
}

// loop returns functions at top level that call each other at their end, and have other parameters.
func (g *programGen) loop() string {
	var vars []string
	if g.Intn(2) == 0 {
		vars = append(vars, g.name("t"))
	}
	result := g.someType(vars, 2)
	group := make([]rfunc, 1+g.Intn(3))
	for i := range group {
		group[i] = rfunc{name: fmt.Sprintf("p%sf%d", g.prefix, len(g.funcs)+i), params: []*rty{plain("Rounds")}, result: result, vars: vars}
		for _, v := range vars {
			group[i].params = append(group[i].params, plain(v))
		}
		for range g.Intn(4) {
			group[i].params = append(group[i].params, g.someType(vars, 1))
		}
	}
	code := g.loopBodies(group, rscope{params: vars, named: vars}, nil, 1, "")
	signatures := ""
	for i := range group {
		needs := ""
		for _, v := range vars {
			group[i].needs = map[string][]string{v: slices.Sorted(maps.Keys(g.needs[v]))}
			for j, trait := range group[i].needs[v] {
				needs += []string{"(", ", "}[min(j, 1)] + trait + " " + v
			}
		}
		if needs != "" {
			needs += ") => "
		}
		signatures += fmt.Sprintf("%s : %s%s\n\n", group[i].name, needs, strings.ReplaceAll(rfun(append(slices.Clone(group[i].params), result)...).rex(), "Rounds", "Int"))
	}
	g.funcs = append(g.funcs, group...)
	// A signature stands in front of its definition
	for _, f := range group {
		signature, rest, _ := strings.Cut(signatures, "\n\n")
		signatures = rest
		code = strings.Replace(code, "\n"+f.name+" ", "\n"+signature+"\n"+f.name+" ", 1)
	}
	return strings.TrimPrefix(code, "\n")
}

// loopBodies returns the definitions of functions that can end in calls of each other, and of those
// in around. Each starts with the number of rounds that are left.
func (g *programGen) loopBodies(group []rfunc, sc rscope, around []rfunc, indent int, and string) string {
	code, pad := "", strings.Repeat("    ", indent)
	for i, f := range group {
		n := g.name("n")
		inside, head := sc, f.name+" "+n
		if own := g.each[f.name]; own != "" {
			inside.params, inside.named = append(slices.Clone(sc.params), own), append(slices.Clone(sc.named), own)
		}
		for _, ty := range f.params[1:] {
			param, vars := g.param(ty, 2)
			inside = inside.with(vars...)
			head += " " + param
		}
		if i > 0 && and != "" {
			head = and + head
		}
		code += fmt.Sprintf("\n%s%s =\n%sif %s <= 0 then\n%s%selse\n%s", strings.Repeat("    ", indent-1), head, pad, n,
			g.block(f.result, inside, 1, indent+1), pad, g.goOn(slices.Concat(group, around), f.result, inside, n, 3, indent+1))
	}
	return code
}

// goOn returns code that ends in calls of some functions, with one round less than n.
func (g *programGen) goOn(to []rfunc, t *rty, sc rscope, n string, depth, indent int) string {
	pad := strings.Repeat("    ", indent)
	kind := g.Intn(7)
	if depth <= 0 {
		kind = 0
	}
	switch kind {
	case 1, 2:
		return fmt.Sprintf("%sif %s then\n%s%selse\n%s", pad, g.expr(rBool, sc, 2), g.goOn(to, t, sc, n, depth-1, indent+1), pad, g.goOn(to, t, sc, n, depth-1, indent+1))
	case 3:
		v := rvar{name: g.name("v"), ty: g.someType(sc.params, 2)}
		if signature := g.maybeSigned(v, sc, indent+1); signature != "" {
			return fmt.Sprintf("%slet\n%s%s    %s = %s\n%sin\n%s", pad, signature, pad, v.name, g.expr(v.ty, sc, 2), pad, g.goOn(to, t, sc.with(v), n, depth-1, indent))
		}
		return fmt.Sprintf("%slet %s = %s\n%sin\n%s", pad, v.name, g.expr(v.ty, sc, 2), pad, g.goOn(to, t, sc.with(v), n, depth-1, indent))
	case 4:
		of := g.someType(sc.params, 2)
		pat, vars := g.pattern(of, 2)
		return fmt.Sprintf("%smatch %s\n%s    when %s ->\n%s%s    when _ ->\n%s", pad, g.expr(of, sc, 2), pad, pat,
			g.goOn(to, t, sc.with(vars...), n, depth-1, indent+2), pad, g.goOn(to, t, sc, n, depth-1, indent+2))
	case 5: // local functions that go on with those around them
		group := make([]rfunc, 1+g.Intn(2))
		for i := range group {
			group[i] = rfunc{name: g.name("h"), params: []*rty{plain("Rounds")}, result: t}
			for range 1 + g.Intn(3) {
				group[i].params = append(group[i].params, g.someType(sc.params, 1))
			}
		}
		first := strings.Repeat("    ", indent+1)
		signed := make([]bool, len(group))
		for i := range group {
			if signed[i] = g.Intn(2) == 0 && t.onlyMentions(sc.named); signed[i] && g.Intn(2) == 0 {
				own := g.name("t")
				group[i].vars, g.each[group[i].name] = []string{own}, own
				group[i].params = append(group[i].params, plain(own), g.someType([]string{own}, 1))
			}
			whole := rfun(append(slices.Clone(group[i].params), t)...)
			if signed[i] = signed[i] && whole.onlyMentions(slices.Concat(sc.named, group[i].vars)); !signed[i] && len(group[i].vars) > 0 {
				delete(g.each, group[i].name)
				group[i].params, group[i].vars = group[i].params[:len(group[i].params)-2], nil
			}
		}
		code := strings.TrimPrefix(g.loopBodies(group, sc, to, indent+2, "and "), "\n")
		for i, f := range group {
			if !signed[i] {
				continue
			}
			needs := map[string][]string{}
			for _, v := range f.vars {
				needs[v] = slices.Sorted(maps.Keys(g.needs[v]))
			}
			signature := g.signature(f.name, rfun(append(slices.Clone(f.params), t)...), f.vars, needs, sc.named, indent+1)
			start := first + f.name + " "
			if i > 0 {
				start = first + "and " + f.name + " "
			}
			if !strings.Contains(code, start) {
				panic("no " + start + "in\n" + code)
			}
			below := signature + first + f.name + " "
			if i > 0 {
				below = pad + strings.Repeat("    ", g.Intn(2)) + "and\n" + below
			}
			code = strings.Replace(code, start, below, 1)
		}
		return fmt.Sprintf("%slet rec\n%s%s%sin\n%s", pad, first, strings.TrimPrefix(code, first), pad, g.goOn(slices.Concat(group, group, to), t, sc, n, depth-1, indent))
	}
	f := pickOne(g, to)
	args := []string{f.name, "(" + n + " - 1)"}
	is := map[string]*rty{}
	if own := g.each[f.name]; own != "" { // types that have every trait, because nobody knows yet what it needs
		is[own] = pickOne(g, []*rty{rInt, rFloat})
	}
	for _, p := range f.params[1:] {
		p = p.with(is)
		args = append(args, g.atom(p, sc, 2))
	}
	return pad + strings.Join(args, " ") + "\n"
}

// body returns name params = ... for a function, and notes what it needs. If it repeats, it has one more
// parameter in front, and calls itself that many times.
func (g *programGen) body(f *rfunc, sc rscope, depth, indent int, repeats bool) string {
	pad := strings.Repeat("    ", indent)
	inside := sc
	head := f.name
	var again []string
	for _, ty := range f.params {
		param, vars := g.param(ty, 2)
		inside = inside.with(vars...)
		head += " " + param
	}
	code := ""
	if repeats {
		n := g.name("n")
		code = fmt.Sprintf("%s%s =\n%sif %s <= 0 then\n", strings.Repeat("    ", indent-1), strings.Replace(head, f.name, f.name+" "+n, 1), pad, n)
		code += g.block(f.result, inside, depth-1, indent+1) + pad + "else\n"
		for _, ty := range f.params {
			again = append(again, g.atom(ty, inside, 2))
		}
		call := fmt.Sprintf("%s (%s - 1) %s", f.name, n, strings.Join(again, " "))
		switch g.Intn(3) {
		case 0: // not at the end
			r := rvar{name: g.name("v"), ty: f.result}
			code += fmt.Sprintf("%s    let %s = %s\n%s    in\n%s", pad, r.name, call, pad, g.block(f.result, inside.with(r), depth-2, indent+1))
		case 1:
			code += fmt.Sprintf("%s    if %s then\n%s        %s\n%s    else\n%s", pad, g.expr(rBool, inside, 2), pad, call, pad, g.block(f.result, inside, depth-2, indent+2))
		default:
			code += pad + "    " + call + "\n"
		}
	} else {
		code = fmt.Sprintf("%s%s =\n%s", strings.Repeat("    ", indent-1), head, g.block(f.result, inside, depth, indent))
	}
	if repeats {
		f.params = append([]*rty{plain("Rounds")}, f.params...)
	}
	f.needs = map[string][]string{}
	for _, v := range f.vars {
		f.needs[v] = slices.Sorted(maps.Keys(g.needs[v]))
	}
	return code
}

// require notes that a type has to have a trait, for the type parameters in it.
func (g *programGen) require(t *rty, trait string) {
	if t.isParam() {
		if g.needs[t.of] == nil {
			g.needs[t.of] = map[string]bool{}
		}
		g.needs[t.of][trait] = true
	}
	for _, a := range t.args {
		g.require(a, trait)
	}
}

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

// choose decides what the type parameters of a function stand for, so that its result has a certain
// type, or any if that is nil. The result is nil if it cannot have that.
func (g *programGen) choose(f rfunc, result *rty, sc rscope) map[string]*rty {
	for range 5 {
		is := map[string]*rty{}
		for _, v := range f.vars {
			is[v] = nil
		}
		if result != nil && !f.result.fits(result, is) {
			return nil
		}
		ok := true
		for _, v := range f.vars {
			if is[v] == nil {
				if is[v] = g.someType(sc.params, 1); len(sc.vars) > 0 && g.Intn(2) == 0 {
					if v2 := pickOne(g, sc.vars); len(v2.vars) == 0 {
						is[v] = v2.ty
					}
				}
			}
			for _, trait := range f.needs[v] {
				ok = ok && is[v].has(trait)
			}
		}
		if ok {
			return is
		}
	}
	return nil
}

// call returns a call of a function.
func (g *programGen) call(f rfunc, is map[string]*rty, sc rscope, depth int) string {
	for _, v := range f.vars {
		for _, trait := range f.needs[v] {
			g.require(is[v], trait)
		}
	}
	args := make([]string, len(f.params))
	for i, p := range f.params {
		if slices.Contains(f.needs[p.of], "Mix") {
			args[i] = g.solid(p.with(is), sc)
		} else {
			args[i] = g.atom(p.with(is), sc, depth-1)
		}
	}
	if len(args) > 0 && g.Intn(6) == 0 {
		last := len(args) - 1
		return fmt.Sprintf("%s |> %s", args[last], strings.Join(append([]string{f.name}, args[:last]...), " "))
	}
	return strings.Join(append([]string{f.name}, args...), " ")
}

// callable returns a function whose result can have a certain type, and what its type parameters stand
// for then.
func (g *programGen) callable(t *rty, sc rscope) (rfunc, map[string]*rty) {
	all := [][]rfunc{g.library, g.funcs, sc.funcs, sc.funcs}
	for range 12 {
		funcs := pickOne(g, all)
		if len(funcs) == 0 {
			continue
		}
		f := pickOne(g, funcs)
		if is := g.choose(f, t, sc); is != nil {
			return f, is
		}
	}
	return rfunc{}, nil
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// atom returns an expression that can be an argument.
func (g *programGen) atom(t *rty, sc rscope, depth int) string {
	e := g.expr(t, sc, depth)
	if strings.Contains(e, " ") && !isClosed(e) || e[0] == '-' {
		return "(" + e + ")"
	}
	return e
}

// isClosed reports whether an expression is something in brackets or parentheses.
func isClosed(e string) bool {
	if e[0] != '(' && e[0] != '[' {
		return false
	}
	open := 0
	for i, c := range e {
		if open += strings.Count("([", string(c)) - strings.Count(")]", string(c)); open == 0 {
			return i == len(e)-1
		}
	}
	return false
}

// expr returns an expression of a type, in one line.
func (g *programGen) expr(t *rty, sc rscope, depth int) string {
	if t.of == "Rounds" {
		return fmt.Sprint(g.Intn(4))
	}
	if depth <= 0 || g.Intn(4) == 0 {
		if v := g.variable(t, sc); v != "" {
			return v
		}
	}
	if depth > 0 {
		switch g.Intn(10) {
		case 0, 1, 2:
			if f, is := g.callable(t, sc); is != nil {
				return g.call(f, is, sc, depth)
			}
		case 3:
			return fmt.Sprintf("if %s then %s else %s", g.expr(rBool, sc, depth-1), g.atom(t, sc, depth-1), g.atom(t, sc, depth-1))
		case 4: // a function value, which can come from anywhere
			arg := g.someType(sc.params, 1)
			return fmt.Sprintf("%s %s", g.atom(rfun(arg, t), sc, depth-1), g.atom(arg, sc, depth-1))
		case 5:
			if field := g.field(t, sc); field != "" {
				return field
			}
		case 6:
			if !t.general() {
				return g.kept(t, sc, depth)
			}
		}
	}
	return g.made(t, sc, depth)
}

// kept returns an expression of a value that a companion file keeps and gives back. Two functions say which type it has, because
// nobody else does.
func (g *programGen) kept(t *rty, sc rscope, depth int) string {
	i := slices.Index(g.keepers, t.atom())
	if i < 0 {
		i = len(g.keepers)
		g.keepers = append(g.keepers, t.atom())
	}
	return fmt.Sprintf("p%sfg%d (p%sfk%d %s)", g.prefix, i, g.prefix, i, g.atom(t, sc, depth-1))
}

// item returns an expression that a comma can follow.
func (g *programGen) item(t *rty, sc rscope, depth int) string {
	e := g.expr(t, sc, depth)
	if e[0] == '\\' || strings.HasPrefix(e, "if ") {
		return "(" + e + ")"
	}
	return e
}

// variable returns a variable of a type, or "".
func (g *programGen) variable(t *rty, sc rscope) string {
	var fit []string
	for _, v := range sc.vars {
		is := map[string]*rty{}
		for _, p := range v.vars {
			is[p] = nil
		}
		if v.ty.fits(t, is) {
			fit = append(fit, v.name)
		}
	}
	if len(fit) == 0 {
		return ""
	}
	return fit[len(fit)-1-min(g.Intn(len(fit)), g.Intn(len(fit)))] // more often a later one
}

// field returns a field of some record that has a certain type, or "".
func (g *programGen) field(t *rty, sc rscope) string {
	for _, i := range g.Perm(len(sc.vars)) {
		v := sc.vars[i]
		if v.ty.decl == nil || !v.ty.decl.record || len(v.vars) > 0 {
			continue
		}
		for j, ty := range v.ty.inside(v.ty.decl.ctors[0]) {
			if ty.is(t) {
				return v.name + "." + v.ty.decl.ctors[0].fields[j]
			}
		}
	}
	return ""
}

// made returns an expression that makes a value of a type.
func (g *programGen) made(t *rty, sc rscope, depth int) string {
	sub := func(ty *rty) string { return g.atom(ty, sc, depth-1) }
	kind := g.Intn(8)
	if depth <= 0 {
		kind = 0
	}
	switch t.of {
	case "Int":
		switch kind {
		case 1, 2:
			return fmt.Sprintf("(%s + %s) %% 1009", sub(rInt), sub(rInt))
		case 3:
			return fmt.Sprintf("%s * %d - %s", sub(rInt), g.Intn(5), sub(rInt))
		case 4:
			return fmt.Sprintf("%s / %d", sub(rInt), 1+g.Intn(5))
		case 5:
			return "-" + sub(rInt)
		}
		return fmt.Sprint(g.Intn(1200))
	case "Float":
		switch kind {
		case 1:
			return fmt.Sprintf("%s * %s + %s * %s", sub(rFloat), sub(rFloat), sub(rFloat), sub(rFloat))
		case 2:
			return fmt.Sprintf("%s - %s", sub(rFloat), sub(rFloat))
		case 3:
			return fmt.Sprintf("%s / %s", sub(rFloat), sub(rFloat))
		case 4:
			return "-" + sub(rFloat)
		}
		return pickOne(g, []string{"0.5", "1.0", "2.25", "0.1", "0.3", "10.0", "0.0", "nan"})
	case "String":
		switch kind {
		case 1:
			return fmt.Sprintf("%s ++ %s", sub(rString), sub(rString))
		case 2, 3, 4:
			ty := g.someType(sc.params, 1)
			if ty.has("Show") {
				g.require(ty, "Show")
				return fmt.Sprintf("\"${%s}.\"", g.expr(ty, sc, depth-1))
			}
		}
		return pickOne(g, []string{`""`, `"a"`, `"b"`, `"abc"`, `"x y"`})
	case "Bool":
		switch kind {
		case 1, 2, 3:
			ty := g.someType(sc.params, 1)
			op := pickOne(g, []string{"==", "!=", "<", ">", "<=", ">="})
			if ty.has("Ord") {
				g.require(ty, "Ord")
				g.require(ty, "Eq")
				return fmt.Sprintf("%s %s %s", sub(ty), op, sub(ty))
			}
		case 4:
			return fmt.Sprintf("%s %s %s", sub(rBool), pickOne(g, []string{"&&", "||"}), sub(rBool))
		case 5:
			return "not " + sub(rBool)
		}
		return pickOne(g, []string{"true", "false"})
	case "()":
		return "()"
	case "List":
		switch kind {
		case 1, 2, 3:
			return fmt.Sprintf("%s :: %s", sub(t.args[0]), sub(t))
		case 4, 5, 6:
			items := make([]string, 1+g.Intn(3))
			for i := range items {
				items[i] = g.item(t.args[0], sc, depth-1)
			}
			return "[" + strings.Join(items, ", ") + "]"
		}
		return "[]"
	case "Tuple":
		parts := make([]string, len(t.args))
		for i, a := range t.args {
			parts[i] = g.item(a, sc, depth-1)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case "Maybe":
		if kind < 2 {
			return "Nothing"
		}
		return "Just " + sub(t.args[0])
	case "Result":
		if kind%2 == 0 {
			return "Ok " + sub(t.args[0])
		}
		return "Err " + sub(t.args[1])
	case "Fun":
		return g.functionValue(t, sc, depth)
	}
	if t.isParam() {
		return g.parameter(t, sc, depth)
	}
	c := t.decl.ctors[0]
	if depth > 0 {
		c = pickOne(g, t.decl.ctors)
	}
	args := t.inside(c)
	if t.decl.record && depth > 0 {
		if kind < 4 {
			i, of := g.Intn(len(args)), g.variable(t, sc)
			if of == "" || kind == 0 {
				of = g.atom(t, sc, depth-1)
			}
			path, ty := c.fields[i], args[i]
			if ty.decl != nil && ty.decl.record && g.Intn(3) > 0 { // a field of the record in the field
				inner := ty.decl.ctors[0]
				j := g.Intn(len(inner.fields))
				path, ty = path+"."+inner.fields[j], ty.inside(inner)[j]
			}
			return fmt.Sprintf("{ %s | %s = %s }", of, path, g.item(ty, sc, depth-1))
		}
		if kind%2 == 0 {
			parts := make([]string, len(args))
			for j, i := range g.Perm(len(args)) {
				parts[j] = c.fields[i] + " = " + g.item(args[i], sc, depth-1)
			}
			return fmt.Sprintf("%s { %s }", c.name, strings.Join(parts, ", "))
		}
	}
	text := c.name
	for _, a := range args {
		text += " " + sub(a)
	}
	return text
}

// parameter returns a value of a type that nothing is known about. There always is a variable.
func (g *programGen) parameter(t *rty, sc rscope, depth int) string {
	v := g.variable(t, sc)
	if depth > 0 && g.Intn(3) == 0 {
		g.require(t, "Mix")
		return fmt.Sprintf("made %s %d", v, g.Intn(9))
	}
	return v
}

// solid returns an expression that decides all of its type, which has to be one that has Mix. In
// weigh 1 [], nothing says which impl is meant.
func (g *programGen) solid(t *rty, sc rscope) string {
	switch t.of {
	case "List":
		return "[" + g.solid(t.args[0], sc) + "]"
	case "Maybe":
		return "(Just " + g.solid(t.args[0], sc) + ")"
	case "Tuple":
		return "(" + g.solid(t.args[0], sc) + ", " + g.solid(t.args[1], sc) + ")"
	}
	if t.isParam() {
		return g.variable(t, sc)
	}
	return g.made(t, sc, 0)
}

// functionValue returns a function as a value.
func (g *programGen) functionValue(t *rty, sc rscope, depth int) string {
	if depth > 0 && g.Intn(3) == 0 { // a known one that lacks arguments
		if f := g.lacking(t, sc, depth); f != "" {
			return f
		}
	}
	param, vars := g.param(t.args[0], 2)
	return fmt.Sprintf("\\%s -> %s", param, g.expr(t.args[1], sc.with(vars...), depth-1))
}

// param returns a parameter for values of a type, and its variables. If it is a pattern, that matches every value.
func (g *programGen) param(t *rty, depth int) (string, []rvar) {
	var parts []*rty
	switch {
	case t.of == "()" && g.Intn(2) == 0:
		return "()", nil
	case t.of == "Tuple":
		parts = t.args
	case t.decl != nil && len(t.decl.ctors) == 1:
		parts = t.inside(t.decl.ctors[0])
	}
	if len(parts) == 0 || depth <= 0 || g.Intn(2) == 0 {
		v := rvar{name: g.name("v"), ty: t}
		return v.name, []rvar{v}
	}
	texts := make([]string, len(parts))
	var vars []rvar
	for i, part := range parts {
		var more []rvar
		texts[i], more = g.param(part, depth-1)
		if g.Intn(6) == 0 && !part.isParam() {
			texts[i], more = "_", nil
		}
		vars = append(vars, more...)
	}
	switch {
	case t.of == "Tuple":
		return "(" + strings.Join(texts, ", ") + ")", vars
	case t.decl.record:
		for i, field := range t.decl.ctors[0].fields {
			texts[i] = field + " = " + texts[i]
		}
		g.Shuffle(len(texts), func(i, j int) { texts[i], texts[j] = texts[j], texts[i] })
		return "(" + t.decl.ctors[0].name + " { " + strings.Join(texts, ", ") + " })", vars
	}
	return "(" + t.decl.ctors[0].name + " " + strings.Join(texts, " ") + ")", vars
}

// lacking returns a known function with only so many arguments that a certain function type is left.
func (g *programGen) lacking(t *rty, sc rscope, depth int) string {
	funcs := slices.Concat(g.library, g.funcs, sc.funcs, sc.funcs)
	for _, i := range g.Perm(len(funcs)) {
		f := funcs[i]
		if slices.ContainsFunc(f.vars, func(v string) bool { return slices.Contains(f.needs[v], "Mix") }) {
			continue // the types of the arguments may not be decided
		}
		for given := range f.params {
			partly := f
			partly.params, partly.result = f.params[:given], rfun(append(slices.Clone(f.params[given:]), f.result)...)
			if is := g.choose(partly, t, sc); is != nil {
				for _, v := range f.vars {
					for _, trait := range f.needs[v] {
						g.require(is[v], trait)
					}
				}
				text := f.name
				for _, p := range partly.params {
					text += " " + g.atom(p.with(is), sc, depth-1)
				}
				return text
			}
		}
	}
	return ""
}

// secondName returns a definition that says that a name is a function that there is already, mostly a local
// one, with no argument or with some. What these do not decide is still general. The definition is empty if
// that is not possible.
func (g *programGen) secondName(sc rscope) (string, rfunc) {
	funcs := sc.funcs
	if len(funcs) == 0 || g.Intn(5) == 0 {
		funcs = slices.Concat(g.library, g.funcs)
	}
	f := pickOne(g, funcs)
	if len(f.params) == 0 {
		return "", rfunc{}
	}
	given := g.Intn(len(f.params))
	is := map[string]*rty{}
	text := f.name
	for _, p := range f.params[:given] {
		for _, v := range f.vars {
			if is[v] != nil || !p.mentions(v) {
				continue
			}
			for is[v] == nil || slices.ContainsFunc(f.needs[v], func(trait string) bool { return !is[v].has(trait) }) {
				is[v] = g.someType(sc.params, 1)
			}
			for _, trait := range f.needs[v] {
				g.require(is[v], trait)
			}
		}
		arg := g.ready(p.with(is), sc)
		if arg == "" {
			return "", rfunc{}
		}
		text += " " + arg
	}
	name := rfunc{name: g.name("h"), result: f.result.with(is), needs: map[string][]string{}}
	own := map[string]*rty{}
	for _, v := range f.vars {
		if is[v] == nil {
			own[v] = plain(g.name("t"))
			name.vars = append(name.vars, own[v].of)
			name.needs[own[v].of] = f.needs[v]
		}
	}
	for _, p := range f.params[given:] {
		name.params = append(name.params, p.with(is).with(own))
	}
	name.result = name.result.with(own)
	return name.name + " = " + text, name
}

// mentions reports whether a type parameter is in the type.
func (t *rty) mentions(param string) bool {
	return t.of == param || slices.ContainsFunc(t.args, func(a *rty) bool { return a.mentions(param) })
}

// ready returns an argument that decides all of its type, and that is there without anything that has to
// be worked out: otherwise a name with a constraint has only one type. It is empty if there is none.
func (g *programGen) ready(t *rty, sc rscope) string {
	if t.of == "Rounds" {
		return fmt.Sprint(g.Intn(4))
	}
	if i := slices.IndexFunc(sc.vars, func(v rvar) bool { return len(v.vars) == 0 && v.ty.is(t) }); i >= 0 {
		return sc.vars[i].name
	}
	parts := make([]string, len(t.args))
	for i, a := range t.args {
		if parts[i] = g.ready(a, sc); parts[i] == "" {
			return ""
		}
	}
	switch t.of {
	case "Int", "Float", "String", "Bool", "()":
		return g.made(t, sc, 0)
	case "List":
		return "[" + parts[0] + "]"
	case "Maybe":
		return "(Just " + parts[0] + ")"
	case "Tuple":
		return "(" + strings.Join(parts, ", ") + ")"
	}
	return ""
}

// ---------------------------------------------------------------------------
// Code in several lines
// ---------------------------------------------------------------------------

// block returns code for a value of a type that stands in lines of its own.
func (g *programGen) block(t *rty, sc rscope, depth, indent int) string {
	pad := strings.Repeat("    ", indent)
	if depth <= 0 {
		return pad + g.expr(t, sc, 2) + "\n"
	}
	let := func(binding string, rest rscope) string {
		return fmt.Sprintf("%slet\n%s%sin\n%s", pad, binding, pad, g.block(t, rest, depth-1, indent))
	}
	if (t.of == "Maybe" || t.of == "Result") && g.Intn(3) == 0 { // a let that can end here
		of := *t
		of.args = slices.Clone(t.args)
		of.args[0] = g.someType(sc.params, 2)
		pat, vars := "_", []rvar(nil)
		if g.Intn(4) > 0 {
			v := rvar{name: g.name("v"), ty: of.args[0]}
			pat, vars = v.name, []rvar{v}
		}
		value := g.expr(&of, sc, 2)
		if start, _, _ := strings.Cut(value, " "); !slices.Contains([]string{"Just", "Nothing", "Ok", "Err"}, start) {
			value = "a" + of.of + " (" + value + ")" // it may come from a parameter without a type
		}
		return let(fmt.Sprintf("%s    %s <- %s\n", pad, pat, value), sc.with(vars...))
	}
	switch g.Intn(15) {
	case 14: // a line that only does something
		return let(fmt.Sprintf("%s    ignore (%s)\n", pad, g.expr(g.someType(sc.params, 2), sc, 2)), sc)
	case 11, 12: // a second name
		if binding, f := g.secondName(sc); binding != "" {
			rest := sc
			rest.funcs = append(slices.Clone(sc.funcs), f)
			signature := ""
			if g.Intn(2) == 0 {
				signature = g.signature(f.name, rfun(append(slices.Clone(f.params), f.result)...), f.vars, f.needs, sc.named, indent+1)
			}
			return let(signature+pad+"    "+binding+"\n", rest)
		}
	case 0: // a value
		v := rvar{name: g.name("v"), ty: g.someType(sc.params, 2)}
		return let(g.maybeSigned(v, sc, indent+1)+fmt.Sprintf("%s    %s = %s\n", pad, v.name, g.expr(v.ty, sc, 2)), sc.with(v))
	case 1: // one that takes several steps
		v := rvar{name: g.name("v"), ty: g.someType(sc.params, 2)}
		return let(g.maybeSigned(v, sc, indent+1)+fmt.Sprintf("%s    %s =\n%s", pad, v.name, g.block(v.ty, sc, depth-1, indent+2)), sc.with(v))
	case 2: // a general one
		p := g.name("t")
		of := plain(p)
		v := rvar{name: g.name("v"), ty: of, vars: []string{p}}
		code := ""
		switch g.Intn(4) {
		case 0:
			v.ty, code = rlist(of), "[]"
		case 1:
			v.ty, code = rMaybe(of), "Nothing"
		case 2:
			v.ty, code = rlist(rlist(of)), "[[], []]"
		default:
			v.ty, code = rfun(of, rlist(of)), "\\x -> [x, x]"
		}
		return let(g.maybeSigned(v, sc, indent+1)+fmt.Sprintf("%s    %s = %s\n", pad, v.name, code), sc.with(v))
	case 3, 4, 5: // a function, with one type or with several
		f := rfunc{name: g.name("h"), result: nil}
		inner := rscope{vars: sc.vars, funcs: sc.funcs, params: slices.Clone(sc.params), named: sc.named}
		for range g.Intn(3) {
			f.vars = append(f.vars, g.name("t"))
		}
		inner.params = append(inner.params, f.vars...)
		for _, v := range f.vars {
			f.params = append(f.params, plain(v))
		}
		for len(f.params) == 0 || g.Intn(2) == 0 && len(f.params) < 4 {
			f.params = append(f.params, g.someType(inner.params, 1))
		}
		g.Shuffle(len(f.params), func(i, j int) { f.params[i], f.params[j] = f.params[j], f.params[i] })
		f.result = g.someType(inner.params, 1)
		repeats, whole := g.Intn(2) == 0, rfun(append(slices.Clone(f.params), f.result)...)
		hasSignature := g.Intn(2) == 0 && whole.onlyMentions(slices.Concat(sc.named, f.vars))
		if hasSignature {
			inner.named = slices.Concat(sc.named, f.vars)
		}
		code, signature := g.body(&f, inner, depth-1, indent+2, repeats), ""
		if hasSignature {
			signature = g.signature(f.name, rfun(append(slices.Clone(f.params), f.result)...), f.vars, f.needs, sc.named, indent+1)
		}
		rest := sc
		rest.funcs = append(slices.Clone(sc.funcs), f)
		if repeats && hasSignature {
			return fmt.Sprintf("%slet rec\n%s%s%sin\n%s", pad, signature, code, pad, g.block(t, rest, depth-1, indent))
		}
		if repeats {
			code = strings.Replace(code, strings.Repeat("    ", indent+1), pad+"let rec ", 1)
			return fmt.Sprintf("%s%sin\n%s", code, pad, g.block(t, rest, depth-1, indent))
		}
		return let(signature+code, rest)
	case 6:
		return fmt.Sprintf("%sif %s then\n%s%selse\n%s", pad, g.expr(rBool, sc, 2), g.block(t, sc, depth-1, indent+1), pad, g.block(t, sc, depth-1, indent+1))
	case 7, 8, 9, 10:
		return g.match(t, sc, depth, indent)
	}
	return pad + g.expr(t, sc, 3) + "\n"
}

// match returns a match on some value.
func (g *programGen) match(t *rty, sc rscope, depth, indent int) string {
	pad := strings.Repeat("    ", indent)
	var of *rty
	value := ""
	if len(sc.vars) > 0 && g.Intn(3) > 0 {
		if v := pickOne(g, sc.vars); len(v.vars) == 0 {
			of, value = v.ty, v.name
		}
	}
	if of == nil {
		of = g.someType(sc.params, 2)
		value = g.expr(of, sc, 2)
	}
	code := fmt.Sprintf("%smatch %s\n", pad, value)
	arm := func(pat string, vars []rvar) {
		code += fmt.Sprintf("%s    when %s ->\n%s", pad, pat, g.block(t, sc.with(vars...), depth-1, indent+2))
	}
	if of.decl != nil && !of.decl.record && g.Intn(2) == 0 { // one arm for each constructor
		for _, c := range of.decl.ctors {
			var vars []rvar
			pat := c.name
			for _, a := range of.inside(c) {
				p := "_"
				if g.Intn(3) > 0 {
					v := rvar{name: g.name("v"), ty: a}
					p, vars = v.name, append(vars, v)
				}
				pat += " " + p
			}
			arm(pat, vars)
		}
		return code
	}
	arms := 1 + g.Intn(4)
	if of.decl != nil && len(of.decl.ctors) > 2 || slices.Contains([]string{"Int", "String"}, of.of) {
		arms += g.Intn(6) // so that it can become a switch
	}
	for range arms {
		pat, vars := g.pattern(of, 3)
		arm(pat, vars)
		if pat == "_" || len(vars) == 1 && pat == vars[0].name {
			return code
		}
	}
	if g.Intn(2) == 0 {
		v := rvar{name: g.name("v"), ty: of}
		arm(v.name, []rvar{v})
	} else {
		arm("_", nil)
	}
	return code
}

// pattern returns a pattern for values of a type, and its variables.
func (g *programGen) pattern(t *rty, depth int) (string, []rvar) {
	first, vars := g.onePattern(t, depth)
	if depth <= 0 || g.Intn(5) > 0 {
		return first, vars
	}
	// Another one with the same variables, if there is one soon
	for range 8 {
		other, own := g.onePattern(t, depth)
		if len(own) != len(vars) {
			continue
		}
		rename, left := []string{}, slices.Clone(vars)
		for _, v := range own {
			i := slices.IndexFunc(left, func(w rvar) bool { return w.ty.is(v.ty) })
			if i < 0 {
				break
			}
			rename = append(rename, v.name, left[i].name)
			left = slices.Delete(left, i, i+1)
		}
		if len(left) > 0 {
			continue
		}
		for i := len(rename) - 2; i >= 0; i -= 2 { // the later one first: v1 is the start of v12
			other = strings.ReplaceAll(other, rename[i], rename[i+1])
		}
		return "(" + first + " | " + other + ")", vars
	}
	return first, vars
}

func (g *programGen) onePattern(t *rty, depth int) (string, []rvar) {
	var vars []rvar
	part := func(ty *rty) string {
		pat, more := g.pattern(ty, depth-1)
		vars = append(vars, more...)
		if strings.Contains(pat, " ") && pat[0] != '(' && pat[0] != '[' || pat[0] == '-' {
			return "(" + pat + ")"
		}
		return pat
	}
	anything := func() (string, []rvar) {
		if g.Intn(4) == 0 {
			return "_", nil
		}
		v := rvar{name: g.name("v"), ty: t}
		return v.name, []rvar{v}
	}
	if depth <= 0 || g.Intn(4) == 0 {
		return anything()
	}
	switch t.of {
	case "Int":
		return fmt.Sprint(g.Intn(6) - 2), nil
	case "Float":
		return pickOne(g, []string{"0.5", "-1.0", "-0.0", "1e0", "2.25"}), nil
	case "String":
		return pickOne(g, []string{`""`, `"a"`, `"b"`}), nil
	case "Bool":
		return pickOne(g, []string{"true", "false"}), nil
	case "()":
		return "()", nil
	case "List":
		if g.Intn(4) == 0 {
			return "[]", nil
		}
		items := make([]string, 1+g.Intn(2))
		for i := range items {
			items[i] = part(t.args[0])
		}
		rest := ""
		if g.Intn(2) == 0 {
			v := rvar{name: g.name("v"), ty: t}
			rest, vars = "|"+v.name, append(vars, v)
		}
		return "[" + strings.Join(items, ", ") + rest + "]", vars
	case "Tuple":
		parts := make([]string, len(t.args))
		for i, a := range t.args {
			parts[i] = part(a)
		}
		return "(" + strings.Join(parts, ", ") + ")", vars
	case "Maybe":
		if g.Intn(3) == 0 {
			return "Nothing", nil
		}
		return "Just " + part(t.args[0]), vars
	case "Result":
		if g.Intn(2) == 0 {
			return "Ok " + part(t.args[0]), vars
		}
		return "Err " + part(t.args[1]), vars
	}
	if t.decl == nil {
		return anything()
	}
	c := pickOne(g, t.decl.ctors)
	args := t.inside(c)
	if t.decl.record {
		var fields []string
		for _, i := range g.Perm(len(args))[:1+g.Intn(len(args))] {
			fields = append(fields, c.fields[i]+" = "+part(args[i]))
		}
		return fmt.Sprintf("%s { %s }", c.name, strings.Join(fields, ", ")), vars
	}
	text := c.name
	for _, a := range args {
		text += " " + part(a)
	}
	return text, vars
}
