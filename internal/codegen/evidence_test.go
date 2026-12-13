package codegen_test

import (
	"fmt"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/programtest"
)

// TestRandomEvidence runs random programs that compute something through traits. The
// generator knows the type of every expression, and works out with these types what the
// program has to print: which impl a method is from only depends on them. The compiler has to
// find the same, and to get it to where it is needed, on both targets.
//
// The programs have functions that use each other and need the same traits in different
// orders, calls of a function at another type than its own, local functions with constraints
// of their own, constants that are worked out for each use, methods that only the result
// decides, and impls that need each other.
func TestRandomEvidence(t *testing.T) {
	const programs = 300
	var code, calls strings.Builder
	var want []string
	accepted := 0
	for seed := range int64(programs) {
		unit := randomUnit(seed)
		// Nothing decides some of the types. Then it is an error, and has to be one
		_, err := compile.Check(compile.Options{
			Path:     programtest.Path("Main"),
			Target:   "native",
			For:      compile.Program,
			Contents: programtest.Contents(map[string]string{"Main": evidencePrelude + unit.code + "export\nmain _ =\n    let\n" + unit.calls + "    in 0\n"}),
		})
		if err != nil {
			if !strings.Contains(err.Error(), "cannot tell which impl") {
				t.Errorf("seed %d: %v\n%s", seed, err, unit.code)
			}
			continue
		}
		accepted++
		code.WriteString(unit.code)
		fmt.Fprintf(&calls, "        _ = println \"program %d\"\n%s", seed, unit.calls)
		want = append(append(want, fmt.Sprintf("program %d", seed)), unit.want...)
	}
	if accepted < programs/2 {
		t.Errorf("only %d of %d programs are right", accepted, programs)
	}
	t.Logf("%d of %d programs are right", accepted, programs)
	program := evidencePrelude + code.String() + "export\nmain _ =\n    let\n" + calls.String() + "    in 0\n"
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		t.Run(target, func(t *testing.T) {
			exit, out := run(t, program)
			got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			name := ""
			for i, line := range want {
				if strings.HasPrefix(line, "program ") {
					name = line
				}
				if i >= len(got) || got[i] != line {
					t.Fatalf("%s, line %d: want %q, got exit code %d and\n%s", name, i+1, line, exit, strings.Join(got[min(i, len(got)):min(i+5, len(got))], "\n"))
				}
			}
		})
	}
}

const evidencePrelude = `import Std:IO (println)

type Box a = Box a

type Rose a = Rose a [Rose a]

-- a value that only depends on the type and a number
trait Made a where
    made : Int -> a

trait Text a where
    text : a -> String

-- needs two traits of another type
trait Mix a where
    mix : (Made b, Text b) => a -> b -> Int -> (b, String)

impl Made Int where
    made n = n

impl Made String where
    made n = "s" ++ showInt n

impl Made Bool where
    made n = n % 2 == 0

impl Made [a] where
    made n = [made n]

impl Made (a, b) where
    made n = (made n, made (n + 2))

impl Made (Box a) where
    made n = Box (made (n + 1))

impl Made (Rose a) where
    made n = Rose (made n) [Rose (made (n + 3)) []]

impl Text Int where
    text n = showInt n

impl Text String where
    text s = s

impl Text Bool where
    text b = if b then "T" else "F"

impl Text [a] where
    text xs = "[" ++ items xs ++ "]"

items xs =
    match xs
        when [] ->
            ""
        when [x|rest] ->
            text x ++ ";" ++ items rest

impl Text (a, b) where
    text p =
        let (x, y) = p
        in "(" ++ text x ++ "," ++ text y ++ ")"

impl Text (Box a) where
    text b =
        match b
            when Box x ->
                "B<" ++ text x ++ ">"

impl Text (Rose a) where
    text r =
        match r
            when Rose x rest ->
                "R<" ++ text x ++ text rest ++ ">"

impl Mix Int where
    mix x y n = (made (n + x % 3), text y ++ text x)

impl Mix String where
    mix x y n = (y, x ++ text (listOf y (made n)))

listOf : a -> [a] -> [a]
listOf _ xs = xs

impl Mix Bool where
    mix x y n = (if x then made n else y, "b")

impl Mix (Box a) where
    mix b y n =
        match b
            when Box x ->
                let (r, s) = mix x [y] n
                in (y, s ++ text r ++ text x)

impl Mix (a, b) where
    mix p y n =
        let
            (x1, x2) = p
            (r, s) = mix x1 y n
            (r2, s2) = mix x2 (r, n) n
            (r3, _) = r2
        in (r3, s ++ s2)

impl Mix [a] where
    mix xs y n =
        match xs
            when [] ->
                (made n, "nil")
            when [x|_] ->
                mix x y (n + 1)

impl Mix (Rose a) where
    mix r y n =
        match r
            when Rose _ [] ->
                (y, text r)
            when Rose _ rest ->
                mix rest (made n) n

same : a -> a -> a
same _ x = x

hd xs =
    match xs
        when [x|_] ->
            x
        when [] ->
            made 7

unbox b =
    match b
        when Box x ->
            x

one p =
    let (x, _) = p
    in x

two p =
    let (_, y) = p
    in y

`

// ---------------------------------------------------------------------------
// Types and values
// ---------------------------------------------------------------------------

// rexType is Int, String or Bool, List, Pair, Box or Rose with arguments, a variable such as
// a, or ? for what nothing decides.
type rexType struct {
	name string
	args []rexType
}

func of(name string, args ...rexType) rexType { return rexType{name, args} }

func (t rexType) isVar() bool { return t.name[0] >= 'a' && t.name[0] <= 'z' }

func (t rexType) String() string {
	switch t.name {
	case "List":
		return "[" + t.args[0].String() + "]"
	case "Pair":
		return "(" + t.args[0].String() + ", " + t.args[1].String() + ")"
	case "Box", "Rose":
		return "(" + t.name + " " + t.args[0].String() + ")"
	}
	return t.name
}

func (t rexType) equal(u rexType) bool {
	return t.name == u.name && slices.EqualFunc(t.args, u.args, rexType.equal)
}

func (t rexType) with(m map[string]rexType) rexType {
	if u, ok := m[t.name]; ok {
		return u
	}
	args := make([]rexType, len(t.args))
	for i, a := range t.args {
		args[i] = a.with(m)
	}
	return rexType{t.name, args}
}

// vars adds the variables of a type to a list.
func (t rexType) vars(list []string) []string {
	if t.isVar() && !slices.Contains(list, t.name) {
		return append(list, t.name)
	}
	for _, a := range t.args {
		list = a.vars(list)
	}
	return list
}

func (t rexType) has(name string) bool {
	return t.name == name || slices.ContainsFunc(t.args, func(a rexType) bool { return a.has(name) })
}

// fits finds out what some variables stand for if a type is like another one.
func (t rexType) fits(u rexType, vars []string, m map[string]rexType) bool {
	if slices.Contains(vars, t.name) {
		if known, ok := m[t.name]; ok {
			return known.equal(u)
		}
		m[t.name] = u
		return true
	}
	if t.name != u.name || len(t.args) != len(u.args) {
		return false
	}
	for i := range t.args {
		if !t.args[i].fits(u.args[i], vars, m) {
			return false
		}
	}
	return true
}

type (
	list []any
	pair [2]any
	box  struct{ of any }
	rose struct {
		of   any
		rest list
	}
)

// madeOf is what the impls of Made do.
func madeOf(t rexType, n int) any {
	switch t.name {
	case "Int":
		return n
	case "String":
		return fmt.Sprintf("s%d", n)
	case "Bool":
		return n%2 == 0
	case "List":
		return list{madeOf(t.args[0], n)}
	case "Pair":
		return pair{madeOf(t.args[0], n), madeOf(t.args[1], n+2)}
	case "Box":
		return box{madeOf(t.args[0], n+1)}
	case "Rose":
		return rose{madeOf(t.args[0], n), list{rose{madeOf(t.args[0], n+3), nil}}}
	}
	panic(giveUp{})
}

// textOf is what the impls of Text do.
func textOf(t rexType, v any) string {
	switch t.name {
	case "Int":
		return fmt.Sprint(v)
	case "String":
		return v.(string)
	case "Bool":
		if v.(bool) {
			return "T"
		}
		return "F"
	case "List":
		text := "["
		for _, x := range v.(list) {
			text += textOf(t.args[0], x) + ";"
		}
		return text + "]"
	case "Pair":
		return "(" + textOf(t.args[0], v.(pair)[0]) + "," + textOf(t.args[1], v.(pair)[1]) + ")"
	case "Box":
		return "B<" + textOf(t.args[0], v.(box).of) + ">"
	case "Rose":
		return "R<" + textOf(t.args[0], v.(rose).of) + textOf(of("List", t), v.(rose).rest) + ">"
	}
	panic(giveUp{})
}

// mixOf is what the impls of Mix do. u is the type of y.
func mixOf(t rexType, x any, u rexType, y any, n int) (any, string) {
	switch t.name {
	case "Int":
		return madeOf(u, n+x.(int)%3), textOf(u, y) + textOf(t, x)
	case "String":
		return y, x.(string) + textOf(of("List", u), madeOf(of("List", u), n))
	case "Bool":
		if x.(bool) {
			return madeOf(u, n), "b"
		}
		return y, "b"
	case "Box":
		inner := x.(box).of
		r, s := mixOf(t.args[0], inner, of("List", u), list{y}, n)
		return y, s + textOf(of("List", u), r) + textOf(t.args[0], inner)
	case "Pair":
		r, s := mixOf(t.args[0], x.(pair)[0], u, y, n)
		r2, s2 := mixOf(t.args[1], x.(pair)[1], of("Pair", u, of("Int")), pair{r, n}, n)
		return r2.(pair)[0], s + s2
	case "List":
		if len(x.(list)) == 0 {
			return madeOf(u, n), "nil"
		}
		return mixOf(t.args[0], x.(list)[0], u, y, n+1)
	case "Rose":
		if rest := x.(rose).rest; len(rest) > 0 {
			return mixOf(of("List", t), rest, u, madeOf(u, n), n)
		}
		return y, textOf(t, x)
	}
	panic(giveUp{})
}

// ---------------------------------------------------------------------------
// Programs
// ---------------------------------------------------------------------------

// giveUp is thrown where there is no way to go on with a program.
type giveUp struct{}

// values has the local variables of a function, and what its type variables stand for.
type values struct {
	locals map[string]any
	types  map[string]rexType
	// For each local function, where it was defined
	scopes map[string]*values
}

type rexExpr struct {
	code string
	eval func(*values) any
}

type rexParam struct {
	name string
	ty   rexType
}

type rexFunc struct {
	name   string
	vars   []string
	params []rexParam // if it counts, the first is n, which gets smaller with each call
	result rexType
	counts bool
	signed bool
	group  int
	run    func(args []any, types map[string]rexType, from *values) any
}

// callable is a function that can be used. In a group without signatures, shared has the type
// variables that all its functions have in common.
type callable struct {
	*rexFunc
	shared []string
}

type generator struct {
	*rand.Rand
	prefix string
	names  int
	calls  int
}

type unit struct {
	code, calls string
	want        []string
}

func (g *generator) name(kind string) string {
	g.names++
	return fmt.Sprintf("%s%s_%d", kind, g.prefix, g.names)
}

func (g *generator) chance(p float64) bool { return g.Float64() < p }

func pick[T any](g *generator, from ...T) T { return from[g.Intn(len(from))] }

func (g *generator) someType(vars []string, depth int) rexType {
	if len(vars) > 0 && g.chance(0.45) {
		return of(pick(g, vars...))
	}
	k := g.Intn(9)
	inside := func() rexType { return g.someType(vars, depth-1) }
	switch {
	case k < 3 || depth <= 0:
		return of(pick(g, "Int", "String", "Bool"))
	case k < 5:
		return of("List", inside())
	case k == 5:
		return of("Pair", inside(), inside())
	case k < 8:
		return of("Box", inside())
	}
	return of("Rose", inside())
}

// atom returns code that can stand as an argument.
func atom(code string) string {
	if !strings.ContainsAny(code, " -") || code[0] == '[' || code[0] == '(' && code[len(code)-1] == ')' && strings.Count(code, "(") == 1 {
		return code
	}
	return "(" + code + ")"
}

func madeExpr(t rexType, n int) rexExpr {
	return rexExpr{fmt.Sprintf("made %d", n), func(v *values) any { return madeOf(t.with(v.types), n) }}
}

// small returns a small expression of a type. If it is decided, its type follows from the
// expression alone.
func (g *generator) small(t rexType, scope []rexParam, decided bool) rexExpr {
	for _, i := range g.Perm(len(scope)) {
		if p := scope[i]; p.ty.equal(t) && g.chance(0.6) {
			return rexExpr{p.name, func(v *values) any { return v.locals[p.name] }}
		}
	}
	if !decided && g.chance(0.5) {
		return madeExpr(t, g.Intn(4))
	}
	literal := func(code string, value any) rexExpr { return rexExpr{code, func(*values) any { return value }} }
	switch t.name {
	case "Int":
		k := g.Intn(5)
		return literal(fmt.Sprint(k), k)
	case "String":
		s := pick(g, "x", "y", "z")
		return literal(fmt.Sprintf("%q", s), s)
	case "Bool":
		b := g.chance(0.5)
		return literal(fmt.Sprint(b), b)
	case "List":
		a := g.small(t.args[0], scope, decided)
		return rexExpr{"[" + a.code + "]", func(v *values) any { return list{a.eval(v)} }}
	case "Pair":
		a, b := g.small(t.args[0], scope, decided), g.small(t.args[1], scope, decided)
		return rexExpr{"(" + a.code + ", " + b.code + ")", func(v *values) any { return pair{a.eval(v), b.eval(v)} }}
	case "Box":
		a := g.small(t.args[0], scope, decided)
		return rexExpr{"Box " + atom(a.code), func(v *values) any { return box{a.eval(v)} }}
	case "Rose":
		a := g.small(t.args[0], scope, decided)
		return rexExpr{"Rose " + atom(a.code) + " []", func(v *values) any { return rose{a.eval(v), nil} }}
	}
	// A type variable: something of it has to be there already
	for _, p := range scope {
		get := func(code string, from func(any, rexType) any) rexExpr {
			return rexExpr{code + " " + p.name, func(v *values) any { return from(v.locals[p.name], t.with(v.types)) }}
		}
		switch {
		case p.ty.equal(t) && g.chance(0.5):
			k := g.Intn(4)
			return rexExpr{fmt.Sprintf("same %s (made %d)", p.name, k), func(v *values) any { return madeOf(t.with(v.types), k) }}
		case p.ty.equal(t):
			return rexExpr{p.name, func(v *values) any { return v.locals[p.name] }}
		case p.ty.equal(of("List", t)):
			return get("hd", func(x any, ty rexType) any {
				if xs := x.(list); len(xs) > 0 {
					return xs[0]
				}
				return madeOf(ty, 7)
			})
		case p.ty.equal(of("Box", t)):
			return get("unbox", func(x any, _ rexType) any { return x.(box).of })
		case p.ty.name == "Pair" && p.ty.args[0].equal(t):
			return get("one", func(x any, _ rexType) any { return x.(pair)[0] })
		case p.ty.name == "Pair" && p.ty.args[1].equal(t):
			return get("two", func(x any, _ rexType) any { return x.(pair)[1] })
		}
	}
	if decided {
		panic(giveUp{})
	}
	return madeExpr(t, g.Intn(4))
}

// expr returns an expression of a type. vars are the type variables in scope.
func (g *generator) expr(t rexType, scope []rexParam, vars []string, funcs []callable, size int, decided bool) rexExpr {
	if size <= 0 {
		return g.small(t, scope, decided)
	}
	part := func(t rexType, decided bool) rexExpr { return g.expr(t, scope, vars, funcs, size-1, decided) }
	switch k := g.Intn(14); {
	case k < 4:
		if call, ok := g.call(t, scope, vars, funcs, size, decided); ok {
			return call
		}
	case k == 4:
		x := rexParam{g.name("x"), g.someType(vars, 1)}
		value := part(x.ty, true)
		rest := g.expr(t, append(slices.Clone(scope), x), vars, funcs, size-1, decided)
		return rexExpr{fmt.Sprintf("(let %s = %s in %s)", x.name, value.code, rest.code), func(v *values) any {
			inner := *v
			inner.locals = maps.Clone(v.locals)
			inner.locals[x.name] = value.eval(v)
			return rest.eval(&inner)
		}}
	case k == 5:
		c, a, b := part(of("Bool"), decided), part(t, decided), part(t, decided)
		return rexExpr{fmt.Sprintf("(if %s then %s else %s)", c.code, a.code, b.code), func(v *values) any {
			if c.eval(v).(bool) {
				return a.eval(v)
			}
			return b.eval(v)
		}}
	case k == 6:
		u, n := g.someType(vars, 1), g.Intn(3)
		x, y := part(u, true), part(t, true)
		return rexExpr{fmt.Sprintf("(one (mix %s %s %d))", atom(x.code), atom(y.code), n), func(v *values) any {
			r, _ := mixOf(u.with(v.types), x.eval(v), t.with(v.types), y.eval(v), n)
			return r
		}}
	case k < 9:
		return g.localFunction(t, scope, vars, funcs, size, decided)
	}
	switch t.name {
	case "String":
		if g.chance(0.6) {
			u := g.someType(vars, 1)
			x := part(u, true)
			return rexExpr{"text " + atom(x.code), func(v *values) any { return textOf(u.with(v.types), x.eval(v)) }}
		}
		a, b := part(t, decided), part(t, decided)
		return rexExpr{"(" + a.code + " ++ " + b.code + ")", func(v *values) any { return a.eval(v).(string) + b.eval(v).(string) }}
	case "List":
		a := part(t.args[0], decided)
		return rexExpr{"[" + a.code + "]", func(v *values) any { return list{a.eval(v)} }}
	case "Box":
		a := part(t.args[0], decided)
		return rexExpr{"Box " + atom(a.code), func(v *values) any { return box{a.eval(v)} }}
	case "Pair":
		a, b := part(t.args[0], decided), part(t.args[1], decided)
		return rexExpr{"(" + a.code + ", " + b.code + ")", func(v *values) any { return pair{a.eval(v), b.eval(v)} }}
	}
	return g.small(t, scope, decided)
}

// call returns a call of a function that results in the type.
func (g *generator) call(t rexType, scope []rexParam, vars []string, funcs []callable, size int, decided bool) (rexExpr, bool) {
	if len(funcs) == 0 || g.calls >= 3 {
		return rexExpr{}, false
	}
	f := pick(g, funcs...)
	m := map[string]rexType{}
	if !f.result.fits(t, f.vars, m) {
		return rexExpr{}, false
	}
	given := []string{}
	for _, p := range f.params {
		given = p.ty.vars(given)
	}
	for _, name := range f.vars {
		if slices.Contains(f.shared, name) {
			// The functions of the group are inferred together, so it is the same type
			want := of("?")
			if slices.Contains(vars, name) {
				want = of(name)
			}
			if known, ok := m[name]; ok && !known.equal(want) {
				return rexExpr{}, false
			}
			m[name] = want
		} else if _, ok := m[name]; !ok {
			m[name] = g.someType(vars, 1)
		}
		if decided && f.result.has(name) && !slices.Contains(given, name) {
			return rexExpr{}, false
		}
	}
	g.calls++
	args := make([]rexExpr, len(f.params))
	code := f.name
	for i, p := range f.params {
		switch ty := p.ty.with(m); {
		case i == 0 && f.counts && slices.ContainsFunc(scope, func(p rexParam) bool { return p.name == "n" }):
			args[i] = rexExpr{"n - 1", func(v *values) any { return v.locals["n"].(int) - 1 }}
		case i == 0 && f.counts:
			args[i] = rexExpr{"2", func(*values) any { return 2 }}
		case ty.equal(of("List", of("?"))):
			args[i] = rexExpr{"[]", func(*values) any { return list(nil) }}
		case ty.has("?"):
			panic(giveUp{})
		default:
			args[i] = g.expr(ty, scope, vars, funcs, size-1, true)
		}
		code += " " + atom(args[i].code)
	}
	return rexExpr{code, func(v *values) any {
		evaluated := make([]any, len(args))
		for i, a := range args {
			evaluated[i] = a.eval(v)
		}
		types := map[string]rexType{}
		for name, ty := range m {
			types[name] = ty.with(v.types)
		}
		return f.run(evaluated, types, v)
	}}, true
}

// localFunction returns an expression with a local function that is general in a type of its
// own.
func (g *generator) localFunction(t rexType, scope []rexParam, vars []string, funcs []callable, size int, decided bool) rexExpr {
	own := g.name("t")
	inside := append(slices.Clone(vars), own)
	f := &rexFunc{name: g.name("h"), vars: []string{own}, counts: g.chance(0.5)}
	f.params = []rexParam{{g.name("p"), pick(g, of(own), of("List", of(own)), of("Box", of(own)))}, {g.name("q"), g.someType(inside, 1)}}
	if g.chance(0.5) {
		slices.Reverse(f.params)
	}
	f.result = pick(g, of("String"), of(own), of("Pair", of(own), g.someType(vars, 0)), g.someType(inside, 1))
	if f.counts {
		f.params = slices.Insert(f.params, 0, rexParam{"n", of("Int")})
	}
	names := append(slices.Clone(scope), f.params...)
	body, keyword := rexExpr{}, ""
	if f.counts {
		keyword = "rec "
		itself := callable{f, []string{own}}
		last := g.expr(f.result, names, inside, funcs, 0, false)
		step := g.expr(f.result, names, inside, append(slices.Clone(funcs), itself, itself, itself), size-1, false)
		body = countsDown(last, step)
	} else {
		body = g.expr(f.result, names, inside, funcs, size-1, false)
	}
	f.run = func(args []any, types map[string]rexType, from *values) any {
		scope := from.scopes[f.name]
		v := &values{locals: maps.Clone(scope.locals), types: maps.Clone(scope.types), scopes: scope.scopes}
		for i, p := range f.params {
			v.locals[p.name] = args[i]
		}
		maps.Copy(v.types, types)
		return body.eval(v)
	}
	general := callable{f, nil}
	rest := g.expr(t, scope, vars, append(slices.Clone(funcs), general, general, general, general), size-1, decided)
	code := f.name
	for _, p := range f.params {
		code += " " + p.name
	}
	return rexExpr{fmt.Sprintf("(let %s%s = %s in %s)", keyword, code, body.code, rest.code), func(v *values) any {
		inner := *v
		inner.scopes = maps.Clone(v.scopes)
		if inner.scopes == nil {
			inner.scopes = map[string]*values{}
		}
		inner.scopes[f.name] = &inner
		return rest.eval(&inner)
	}}
}

func countsDown(last, step rexExpr) rexExpr {
	return rexExpr{fmt.Sprintf("if n <= 0 then %s else %s", last.code, step.code), func(v *values) any {
		if v.locals["n"].(int) <= 0 {
			return last.eval(v)
		}
		return step.eval(v)
	}}
}

// signature returns the type of a function, with its constraints in any order.
func (g *generator) signature(f *rexFunc) string {
	var constraints, types []string
	for _, trait := range []string{"Made", "Text", "Mix"} {
		for _, v := range f.vars {
			constraints = append(constraints, trait+" "+v)
		}
	}
	g.Shuffle(len(constraints), func(i, j int) { constraints[i], constraints[j] = constraints[j], constraints[i] })
	for _, p := range f.params {
		types = append(types, p.ty.String())
	}
	text := f.name + " : "
	if len(constraints) > 0 {
		text += "(" + strings.Join(constraints, ", ") + ") => "
	}
	return text + strings.Join(append(types, f.result.String()), " -> ") + "\n"
}

// randomUnit returns a few definitions, and calls of them with what they have to print.
func randomUnit(seed int64) unit {
	for try := int64(0); ; try++ {
		g := &generator{Rand: rand.New(rand.NewSource(seed*1000 + try)), prefix: fmt.Sprint(seed)}
		if u, ok := g.tryUnit(); ok {
			return u
		}
	}
}

func (g *generator) tryUnit() (u unit, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, gaveUp := r.(giveUp); !gaveUp {
				panic(r)
			}
		}
	}()
	// Groups of functions that use each other, also at other types
	var funcs []*rexFunc
	groupVars := [][]string{}
	for group := range 1 + g.Intn(3) {
		vars := []string{"a", "b", "c"}[:1+g.Intn(3)]
		groupVars = append(groupVars, vars)
		for range 1 + g.Intn(3) {
			f := &rexFunc{name: g.name("f"), counts: true, signed: g.chance(0.3), group: group}
			given := []string{}
			for _, v := range vars {
				if g.chance(0.8) {
					ty := pick(g, of(v), of(v), of("List", of(v)), of("Box", of(v)), of("Pair", of(v), of("Int")))
					f.params = append(f.params, rexParam{g.name("p"), ty})
				}
			}
			g.Shuffle(len(f.params), func(i, j int) { f.params[i], f.params[j] = f.params[j], f.params[i] })
			for _, p := range f.params {
				given = p.ty.vars(given)
			}
			f.params = slices.Insert(f.params, 0, rexParam{"n", of("Int")})
			f.result = pick(g, of("String"), g.someType(given, 1), g.someType(given, 1), g.someType(vars, 1))
			f.vars = f.result.vars(given)
			funcs = append(funcs, f)
		}
	}
	// Constants: some with a signature, and some that lack arguments
	var constants []*rexFunc
	for range g.Intn(3) {
		k := &rexFunc{name: g.name("k"), signed: true, result: g.someType([]string{"a", "b"}, 2)}
		if k.vars = k.result.vars(nil); len(k.vars) > 0 {
			constants = append(constants, k)
		}
	}
	partial := map[*rexFunc]*rexFunc{}
	for range g.Intn(3) {
		if f := pick(g, funcs...); len(f.params) > 1 {
			k := &rexFunc{name: g.name("k"), params: f.params[1:], result: f.result, vars: f.vars}
			k.run = func(args []any, types map[string]rexType, from *values) any {
				return f.run(append([]any{1}, args...), types, from)
			}
			partial[k] = f
			constants = append(constants, k)
		}
	}

	var decls []string
	define := func(f *rexFunc, usable []callable, size int) {
		g.calls = 0
		var body rexExpr
		if f.counts {
			last := g.expr(f.result, f.params, f.vars, nil, g.Intn(2), false)
			g.calls = 0
			body = countsDown(last, g.expr(f.result, f.params, f.vars, usable, size, false))
		} else {
			body = g.expr(f.result, nil, f.vars, usable, size, false)
		}
		f.run = func(args []any, types map[string]rexType, _ *values) any {
			v := &values{locals: map[string]any{}, types: types}
			for i, p := range f.params {
				v.locals[p.name] = args[i]
			}
			return body.eval(v)
		}
		code := f.name
		for _, p := range f.params {
			code += " " + p.name
		}
		if f.signed {
			code = g.signature(f) + code
		}
		decls = append(decls, code+" = "+body.code+"\n\n")
	}
	for _, f := range funcs {
		var usable []callable
		for _, other := range funcs {
			if other.group < f.group || other.signed {
				usable = append(usable, callable{other, nil})
			} else if other.group == f.group && !f.signed {
				c := callable{other, groupVars[f.group]}
				usable = append(usable, c, c, c)
			}
		}
		for _, k := range constants {
			if k.signed {
				usable = append(usable, callable{k, nil})
			}
		}
		define(f, usable, 3)
	}
	var usable []callable
	for _, f := range append(slices.Clone(funcs), constants...) {
		usable = append(usable, callable{f, nil}, callable{f, nil})
	}
	for _, k := range constants {
		if f := partial[k]; f != nil {
			decls = append(decls, k.name+" = "+f.name+" 1\n\n")
		} else {
			define(k, nil, 2)
		}
	}
	g.Shuffle(len(decls), func(i, j int) { decls[i], decls[j] = decls[j], decls[i] })
	u.code = strings.Join(decls, "")
	for range 6 {
		g.calls = 0
		t := g.someType(nil, 2)
		e := g.expr(t, nil, nil, usable, 3, true)
		u.calls += "        _ = println (text " + atom(e.code) + ")\n"
		u.want = append(u.want, textOf(t, e.eval(&values{locals: map[string]any{}, types: map[string]rexType{}})))
	}
	return u, true
}

// TestDictionariesAreMadeOnce counts how many dictionaries a program makes while it runs.
// Those that depend on nothing are made before that, and are not counted. Every other one is
// made at most once in each call of the function that gets what it depends on, and not at all
// if the function only has to call a method, or takes a path that does not need it.
func TestDictionariesAreMadeOnce(t *testing.T) {
	const start = `
type Rose a = Rose a [Rose a]

impl Show (Rose a) where
    show r =
        match r
            when Rose x rest ->
                show x ++ showAll rest

-- needs Show (Rose a) only to call its method, for which Show a will do
showAll : Show a => [Rose a] -> String
showAll rs =
    match rs
        when [] ->
            ""
        when [r|rest] ->
            show r ++ showAll rest

tree : Int -> Rose Int
tree n = if n == 0 then Rose 1 [] else Rose n [tree (n - 1), tree (n - 1)]

text : Show a => a -> String
text x = show x

same : (Show a, Show b) => a -> b -> Bool
same x y = show x == show y

each : (a -> b) -> [a] -> [b]
each f xs =
    match xs
        when [] ->
            []
        when [x|rest] ->
            f x :: each f rest

count n f = if n == 0 then 0 else let _ = f n in count (n - 1) f

`
	for _, tt := range []struct {
		name, code string
		want       int
	}{
		{"known types", "x = count 100 (\\n -> text [(n, [n])])", 0},
		{"a method of a known impl", "g : Show a => a -> String\ng x = show [x] ++ show (x, 1)\n\nx = count 100 (\\n -> g n)", 0},
		{"a tree whose impl calls itself", "g : Show a => Rose a -> String\ng r = show r\n\nx = g (tree 8)", 0},
		{"a tree whose impl passes itself on", "type Bush a = Bush a [Bush a]\n\nimpl Show (Bush a) where\n    show b =\n        match b\n            when Bush x rest ->\n                show x ++ show rest\n\nx = show (Bush 1 [Bush 2 [], Bush 3 [Bush 4 []]])", 4},
		{"passed on once for each call", "g : Show a => a -> String\ng x = text [x] ++ text [x, x] ++ (if same [x] [x] then \"\" else text [x])\n\nx = count 100 (\\n -> g n)", 100},
		{"passed on in a function that runs many times", "g : Show a => a -> [String]\ng x = each (\\n -> text (x, n)) [1, 2, 3, 4, 5]\n\nx = count 100 (\\n -> g n)", 100},
		{"and in a local one", "g : Show a => a -> Int\ng x =\n    let rec go n = if n == 0 then 0 else let _ = text [x] in go (n - 1)\n    in go 50 + go 50\n\nx = count 100 (\\n -> g n)", 100},
		{"only on one path", "g : Show a => Int -> a -> String\ng n x = if n == 1 then text [x] else if n == 2 then text (x, x) else show x\n\nx = count 100 (\\n -> g n n)", 2},
		{"in a loop that keeps its impls", "g : Show a => Int -> a -> String\ng n x = if n == 0 then \"\" else let _ = text [x] in g (n - 1) x\n\nx = g 100 1", 1},
		{"in a loop that does not", "g : Show a => Int -> a -> String\ng n x = if n == 0 then show x else g (n - 1) [x]\n\nx = g 10 1", 10},
		{"in a local loop with a constraint of its own", "g xs =\n    let rec go ys n =\n        match ys\n            when [] ->\n                n\n            when [y|rest] ->\n                if text [y] == \"\" then 0 else go rest (n + 1)\n    in go xs 0 + go [\"\"] 0\n\nx = g [1, 2, 3, 4, 5]", 2},
		// go only works with what g gets, so it has no constraint of its own
		{"in one that a loop starts again", "g i xs =\n    let rec go ys n =\n        match ys\n            when [] ->\n                if i == 0 then n else g (i - 1) xs\n            when [y|rest] ->\n                if text [y] == \"\" then 0 else go rest (n + 1)\n    in go xs 0\n\nx = g 9 [1, 2, 3, 4, 5]", 1},
		{"in one for two types that a loop starts again", "g i xs =\n    let rec go ys n =\n        match ys\n            when [] ->\n                if i == 0 then n else g (i - 1) xs\n            when [y|rest] ->\n                if text [y] == \"\" then 0 else go rest (n + 1)\n    in if i == 100 then go [xs] 0 else go xs 0\n\nx = g 9 [1, 2, 3, 4, 5]", 11}, // one is for [xs]
		{"parts that two of them need", "g : Show a => a -> String\ng x = text [(x, x)] ++ text ([(x, x)], (x, x))\n\nx = count 10 (\\n -> g n)", 30},
	} {
		js := compileJSCode(t, start+tt.code+"\n\nused _ = 0\n\nmain _ = used x\n")
		// Each class of dictionaries that needs something counts its objects
		counting := regexp.MustCompile(`(constructor\(n0[^)]*\)) \{`).ReplaceAllString(js, "$1 { count.made++;")
		// The constants come after the dictionaries of the program
		at := strings.Index(counting, "const Main$x = ")
		if at < 0 {
			t.Fatalf("%s: no x in\n%s", tt.name, counting)
		}
		counting = "const count = { made: 0 };\n" + counting[:at] + "count.made = 0;\n" + counting[at:] + "\nconsole.log(count.made);\n"
		file := filepath.Join(t.TempDir(), "main.js")
		if err := os.WriteFile(file, []byte(counting), 0644); err != nil {
			t.Fatal(err)
		}
		if _, out := runProgram(t, "node", file); strings.TrimSpace(out) != fmt.Sprint(tt.want) {
			t.Errorf("%s: made %s, want %d", tt.name, strings.TrimSpace(out), tt.want)
		}
	}
}
