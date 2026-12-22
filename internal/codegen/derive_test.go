package codegen_test

import (
	"cmp"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// TestRandomDerivedImpls makes random types and values, and compares what compiled programs say
// about them with what the test knows, on both targets: the text of a value, whether two values
// are equal, and which one comes first. It asks with the operators and the methods, where the type
// is known and in functions for any type. It also checks that the answers follow the laws: the order
// is one, and it agrees with equality.
//
// The types are records and types with constructors. They have parameters, contain themselves, each
// other, built-in types and functions, and use their parameters at other types. Some have impls
// that the test wrote, which show or compare less than everything (see impls). What a program has
// to say is worked out by text, equal and compared below, which know the spec and nothing about
// package derive.
func TestRandomDerivedImpls(t *testing.T) {
	testRandomDerivedImpls(t, 0, 120)
}

func testRandomDerivedImpls(t *testing.T, first, programs int64) {
	var code, calls strings.Builder
	var want []string
	compared := 0
	for seed := first; seed < first+programs; seed++ {
		g := newDeriveGen(seed, false)
		code.WriteString(g.declarations())
		for i := range 4 {
			ty := g.concrete(2)
			values := g.pool(ty)
			name := fmt.Sprintf("p%dv%d", seed, i)
			codes, texts := make([]string, len(values)), make([]string, len(values))
			for j, v := range values {
				codes[j], texts[j] = v.code(), v.text()
			}
			fmt.Fprintf(&code, "%s : [%s]\n%s =\n    [ %s\n    ]\n\n", name, ty.rex(), name, strings.Join(codes, "\n    , "))
			fmt.Fprintf(&calls, "        _ = println \"%s\"\n        _ = println %s\n        _ = println (texts %s)\n", name, name, name)
			want = append(want, name, "["+strings.Join(texts, ", ")+"]", strings.Join(texts, ";")+";")
			if !g.comparable(ty) {
				continue
			}
			compared++
			fmt.Fprintf(&code, "%sknown : %s -> %s -> String\n%sknown x y =\n    %s\n\n", name, ty.atom(), ty.atom(), name, answersCode)
			fmt.Fprintf(&calls, "        _ = println (pairs %sknown %s)\n        _ = println (pairs general %s)\n", name, name, name)
			answers := ""
			for _, x := range values {
				for _, y := range values {
					answers += answersFor(x, y) + " "
				}
			}
			want = append(want, answers, answers)
			checkLaws(t, name, values)
		}
	}
	if compared < int(programs) {
		t.Errorf("only %d types were compared", compared)
	}
	program := derivePrelude + code.String() + "export\nmain _ =\n    let\n" + calls.String() + "    in 0\n"
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		t.Run(target, func(t *testing.T) {
			exit, out := run(t, program)
			got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			name := ""
			for i, line := range want {
				if strings.HasPrefix(line, "p") {
					name = line
				}
				if i >= len(got) || got[i] != line {
					t.Fatalf("%s: want\n%s\ngot exit code %d and\n%s\n%s", name, line, exit, strings.Join(got[min(i, len(got)):min(i+1, len(got))], "\n"), aboutProgram(code.String(), name))
				}
			}
		})
	}
}

// aboutProgram returns the declarations of one program.
func aboutProgram(code, name string) string {
	prefix, _, _ := strings.Cut(strings.ToUpper(name), "V")
	var found []string
	for _, decl := range strings.Split(code, "\n\n") {
		if strings.Contains(decl, prefix+"T") || strings.HasPrefix(decl, name) {
			found = append(found, decl)
		}
	}
	return strings.Join(found, "\n\n")
}

const answersCode = `"${flag (x == y)}${flag (x != y)}${flag (x < y)}${flag (x > y)}${flag (x <= y)}${flag (x >= y)}${flag (eq x y)}${compare x y}"`

const derivePrelude = `import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

flag b = if b then "T" else "F"

general : (Eq a, Ord a) => a -> a -> String
general x y =
    ` + answersCode + `

texts : Show a => [a] -> String
texts xs =
    match xs
        when [] ->
            ""
        when [x|rest] ->
            "${x};" ++ texts rest

pairs f xs = rows f xs xs

rows f all xs =
    match xs
        when [] ->
            ""
        when [x|rest] ->
            row f x all ++ rows f all rest

row f x ys =
    match ys
        when [] ->
            ""
        when [y|rest] ->
            f x y ++ " " ++ row f x rest

`

func answersFor(x, y *deriveValue) string {
	eq, order := x.equal(y), x.compared(y)
	out := ""
	for _, b := range []bool{eq, !eq, order < 0, order > 0, order <= 0, order >= 0, eq} {
		out += map[bool]string{true: "T", false: "F"}[b]
	}
	return out + []string{"LT", "EQ", "GT"}[order+1]
}

// checkLaws makes sure that the test itself asks for something that makes sense.
func checkLaws(t *testing.T, name string, values []*deriveValue) {
	for _, x := range values {
		for _, y := range values {
			if x.compared(y) != -y.compared(x) || x.equal(y) != y.equal(x) || x.equal(y) != (x.compared(y) == 0) {
				t.Errorf("%s: %s and %s", name, x.text(), y.text())
			}
			for _, z := range values {
				if x.compared(y) <= 0 && y.compared(z) <= 0 && x.compared(z) > 0 {
					t.Errorf("%s: %s, %s and %s", name, x.text(), y.text(), z.text())
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// deriveType is a type with its arguments. A type parameter is called a or b.
type deriveType struct {
	name string // [] for lists, (,) for tuples and -> for functions from Int to Int
	args []deriveType
	decl *deriveDecl // of a type with constructors
}

func (ty deriveType) rex() string {
	switch ty.name {
	case "[]":
		return "[" + ty.args[0].rex() + "]"
	case "(,)":
		parts := make([]string, len(ty.args))
		for i, arg := range ty.args {
			parts[i] = arg.rex()
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case "->":
		return "Int -> Int"
	}
	out := ty.name
	for _, arg := range ty.args {
		out += " " + arg.atom()
	}
	return out
}

// atom returns the type as an argument of another one.
func (ty deriveType) atom() string {
	if text := ty.rex(); !strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "(") && strings.Contains(text, " ") {
		return "(" + text + ")"
	}
	return ty.rex()
}

// with replaces the type parameters.
func (ty deriveType) with(params map[string]deriveType) deriveType {
	if known, ok := params[ty.name]; ok {
		return known
	}
	args := make([]deriveType, len(ty.args))
	for i, arg := range ty.args {
		args[i] = arg.with(params)
	}
	return deriveType{ty.name, args, ty.decl}
}

type deriveDecl struct {
	name    string
	params  []string
	record  bool
	ctors   []*deriveCtor
	builtIn bool
	rank    int // how deep the smallest value is. It is large if there is none
	// The test has an impl of Show, or of Eq and Ord. The first only shows which constructor it
	// is or the first field. The others only compare this, and the other way round
	ownShow, ownOrder bool
	comparable        bool
}

type deriveCtor struct {
	name   string
	args   []deriveType
	fields []string
}

var deriveMaybe = &deriveDecl{name: "Maybe", params: []string{"a"}, builtIn: true, comparable: true,
	ctors: []*deriveCtor{{name: "Nothing"}, {name: "Just", args: []deriveType{{name: "a"}}}}}
var deriveResult = &deriveDecl{name: "Result", params: []string{"a", "b"}, builtIn: true, rank: 1, comparable: true,
	ctors: []*deriveCtor{{name: "Ok", args: []deriveType{{name: "a"}}}, {name: "Err", args: []deriveType{{name: "b"}}}}}

// deriveNoted is a type with an impl that somebody wrote. The fields are those of its JSON.
var deriveNoted = &deriveDecl{name: "Noted", params: []string{"a"}, record: true, builtIn: true, rank: 1, comparable: true,
	ctors: []*deriveCtor{{name: "Noted", args: []deriveType{{name: "Int"}, {name: "a"}}, fields: []string{"n", "x"}}}}
var deriveOrdering = &deriveDecl{name: "Ordering", builtIn: true, comparable: true, ctors: []*deriveCtor{{name: "LT"}, {name: "EQ"}, {name: "GT"}}}

type deriveGen struct {
	*rand.Rand
	json   bool // also Map and Noted, for which there are written impls of Encode and Decode
	prefix string
	decls  []*deriveDecl
}

const noRank = 1000

func newDeriveGen(seed int64, json bool) *deriveGen {
	g := &deriveGen{json: json, Rand: rand.New(rand.NewSource(seed)), prefix: fmt.Sprintf("P%dT", seed)}
	for i := range 1 + g.Intn(5) {
		g.decls = append(g.decls, &deriveDecl{name: fmt.Sprintf("%s%d", g.prefix, i), params: []string{"a", "b"}[:g.Intn(3)], record: g.Intn(3) == 0,
			ownShow: g.Intn(6) == 0, ownOrder: g.Intn(6) == 0, comparable: true, rank: noRank})
	}
	for _, d := range g.decls {
		n := 1
		if !d.record {
			n = 1 + g.Intn(6)
		}
		for i := range n {
			c := &deriveCtor{name: fmt.Sprintf("%sc%d", strings.Replace(d.name, "P", "C", 1), i)}
			args := g.Intn(4)
			if d.record {
				c.name, args = d.name, args+1
			}
			for j := range args {
				c.args = append(c.args, g.randomType(d.params, 2))
				if d.record {
					c.fields = append(c.fields, fmt.Sprintf("f%d", j))
				}
			}
			d.ctors = append(d.ctors, c)
		}
		if d.record && strings.Contains(d.ctors[0].args[0].rex(), "->") { // its impl could not show that
			d.ownShow = false
		}
	}
	// Every type has to have values
	for g.findRanks(); ; g.findRanks() {
		i := slices.IndexFunc(g.decls, func(d *deriveDecl) bool { return d.rank >= noRank })
		if i < 0 {
			break
		}
		if d := g.decls[i]; d.record {
			for j, arg := range d.ctors[0].args {
				if rankOf(arg) >= noRank {
					d.ctors[0].args[j] = deriveType{"Maybe", []deriveType{arg}, deriveMaybe}
				}
			}
		} else {
			d.ctors = slices.Insert(d.ctors, g.Intn(len(d.ctors)+1), &deriveCtor{name: strings.Replace(d.name, "P", "C", 1) + "end"})
		}
	}
	for changed := true; changed; {
		changed = false
		for _, d := range g.decls {
			for _, c := range d.ctors {
				// An impl that only looks at the constructor needs nothing
				if d.comparable && (!d.ownOrder || d.record) && slices.ContainsFunc(c.args, func(arg deriveType) bool { return !g.comparable(arg) }) {
					d.comparable, changed = false, true
				}
			}
		}
	}
	return g
}

// comparable reports whether values of a type can be compared. Sometimes they can be although it
// says no.
func (g *deriveGen) comparable(ty deriveType) bool {
	return ty.name != "->" && ty.name != "Map.Map" && (ty.decl == nil || ty.decl.comparable) && !slices.ContainsFunc(ty.args, func(arg deriveType) bool { return !g.comparable(arg) })
}

// rankOf returns the rank of a type. A type argument counts as if it was in every value.
func rankOf(ty deriveType) int {
	rank := 0
	if ty.name != "[]" && ty.decl != deriveMaybe {
		for _, arg := range ty.args {
			rank = max(rank, rankOf(arg))
		}
	}
	if ty.decl != nil {
		rank = max(rank, ty.decl.rank)
	}
	return rank
}

func (c *deriveCtor) rank() int {
	rank := 0
	for _, arg := range c.args {
		rank = max(rank, rankOf(arg))
	}
	return min(rank+1, noRank)
}

func (g *deriveGen) findRanks() {
	for changed := true; changed; {
		changed = false
		for _, d := range g.decls {
			for _, c := range d.ctors {
				if r := c.rank(); r < d.rank {
					d.rank, changed = r, true
				}
			}
		}
	}
}

// randomType returns a type that can have some type parameters in it.
func (g *deriveGen) randomType(params []string, depth int) deriveType {
	inside := func() deriveType { return g.randomType(params, depth-1) }
	if g.json && depth > 0 && g.Intn(6) == 0 {
		if g.Intn(2) == 0 {
			return deriveType{"Noted", []deriveType{inside()}, deriveNoted}
		}
		key := deriveType{name: []string{"Int", "String"}[g.Intn(2)]}
		return deriveType{"Map.Map", []deriveType{key, inside()}, nil}
	}
	n := g.Intn(20)
	if depth <= 0 {
		n = g.Intn(9)
	}
	switch {
	case n < 4 && len(params) > 0:
		return deriveType{name: params[g.Intn(len(params))]}
	case n < 8:
		return deriveType{name: []string{"Int", "Float", "String", "Bool", "()"}[g.Intn(5)]}
	case n < 9:
		return deriveType{name: "Ordering", decl: deriveOrdering}
	case n < 10:
		if len(params) == 0 && depth == 2 {
			return deriveType{name: "->"}
		}
		return inside()
	case n < 12:
		return deriveType{"[]", []deriveType{inside()}, nil}
	case n < 13:
		return deriveType{"Maybe", []deriveType{inside()}, deriveMaybe}
	case n < 14:
		return deriveType{"Result", []deriveType{inside(), inside()}, deriveResult}
	case n < 15:
		args := make([]deriveType, 2+g.Intn(6))
		for i := range args {
			args[i] = g.randomType(params, 0)
		}
		return deriveType{"(,)", args, nil}
	}
	d := g.decls[g.Intn(len(g.decls))]
	ty := deriveType{name: d.name, decl: d}
	for range d.params {
		ty.args = append(ty.args, g.randomType(params, depth-1))
	}
	return ty
}

// concrete returns a type without parameters, mostly one of the declared ones.
func (g *deriveGen) concrete(depth int) deriveType {
	for range 20 {
		if ty := g.randomType(nil, depth); ty.decl != nil && !ty.decl.builtIn || g.Intn(6) == 0 && ty.name != "->" {
			return ty
		}
	}
	return deriveType{name: "Int"}
}

// declarations returns the types and impls of a program.
func (g *deriveGen) declarations() string {
	var b strings.Builder
	for _, d := range g.decls {
		head := strings.TrimSpace(d.name + " " + strings.Join(d.params, " "))
		target := head
		if len(d.params) > 0 {
			target = "(" + head + ")"
		}
		if d.record {
			fields := make([]string, len(d.ctors[0].args))
			for i, arg := range d.ctors[0].args {
				fields[i] = fmt.Sprintf("f%d : %s", i, arg.rex())
			}
			fmt.Fprintf(&b, "type %s = { %s }\n\n", head, strings.Join(fields, ", "))
		} else {
			ctors := make([]string, len(d.ctors))
			for i, c := range d.ctors {
				ctors[i] = c.name
				for _, arg := range c.args {
					ctors[i] += " " + arg.atom()
				}
			}
			fmt.Fprintf(&b, "type %s = %s\n\n", head, strings.Join(ctors, " | "))
		}
		function := strings.Replace(d.name, "P", "n", 1)
		part := function + " %s"
		if d.record {
			part = "%s.f0"
		} else if d.ownShow || d.ownOrder {
			fmt.Fprintf(&b, "%s x =\n    match x\n", function)
			for i, c := range d.ctors {
				fmt.Fprintf(&b, "        when %s ->\n            %d\n", strings.TrimSpace(c.name+strings.Repeat(" _", len(c.args))), i)
			}
			b.WriteString("\n")
		}
		x, y := fmt.Sprintf(part, "x"), fmt.Sprintf(part, "y")
		if d.ownShow {
			fmt.Fprintf(&b, "impl Show %s where\n    show x = \"~${%s}\"\n\n", target, x)
		}
		if d.ownOrder && d.comparable {
			fmt.Fprintf(&b, "impl Eq %s where\n    eq x y = %s == %s\n\nimpl Ord %s where\n    compare x y = compare (%s) (%s)\n\n", target, x, y, target, y, x)
		}
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Values
// ---------------------------------------------------------------------------

// deriveValue is a value. Numbers, strings, Bools, () and functions have no args.
type deriveValue struct {
	ty     deriveType
	ctor   int
	args   []*deriveValue // also the elements of a list or tuple, and the pairs of a Map in their order
	number float64
	str    string
}

var deriveStrings = []string{"", "a", "b", "ab", "Z z", "$", "[", "\"\\"}
var deriveFloats = []float64{0, -1 / inf, 1.5, -2, 100, 1e21, 0.25}
var inf = func() float64 { x := 1e300; return x * x }()

// value returns a random value of a type without parameters. What is deeper than depth is as
// small as possible.
func (g *deriveGen) value(ty deriveType, depth int) *deriveValue {
	v := &deriveValue{ty: ty}
	switch ty.name {
	case "Int":
		v.number = float64(g.Intn(5) - 2)
	case "Float":
		v.number = deriveFloats[g.Intn(len(deriveFloats))]
	case "Bool":
		v.number = float64(g.Intn(2))
	case "String":
		v.str = deriveStrings[g.Intn(len(deriveStrings))]
	case "[]":
		if depth > 0 {
			for range g.Intn(4) {
				v.args = append(v.args, g.value(ty.args[0], depth-1))
			}
		}
	case "(,)":
		for _, arg := range ty.args {
			v.args = append(v.args, g.value(arg, depth-1))
		}
	case "Map.Map":
		if depth > 0 {
			for range g.Intn(4) {
				v.args = append(v.args, g.value(deriveType{name: "(,)", args: ty.args}, depth-1))
			}
			v.sortKeys()
		}
	}
	if ty.decl == nil {
		return v
	}
	if v.ctor = g.Intn(len(ty.decl.ctors)); depth <= 0 {
		best := 0
		for i, c := range ty.decl.ctors {
			size, args := 0, (&deriveValue{ty: ty, ctor: i}).argTypes()
			for _, arg := range args {
				size = max(size, 10*rankOf(arg)+len(args))
			}
			size += c.rank() * 100000 // the rest is only for those that have the same rank
			if i == 0 || size < best {
				v.ctor, best = i, size
			}
		}
	}
	for _, arg := range v.argTypes() {
		v.args = append(v.args, g.value(arg, depth-1))
	}
	return v
}

// argTypes returns the types of the arguments of a constructor.
func (v *deriveValue) argTypes() []deriveType {
	params := map[string]deriveType{}
	for i, p := range v.ty.decl.params {
		params[p] = v.ty.args[i]
	}
	var out []deriveType
	for _, arg := range v.ty.decl.ctors[v.ctor].args {
		out = append(out, arg.with(params))
	}
	return out
}

// pool returns some values of a type. Some are equal and some nearly.
func (g *deriveGen) pool(ty deriveType) []*deriveValue {
	random := func(depth int) *deriveValue {
		for {
			if v := g.value(ty, depth); depth == 0 || len(v.text()) < 300 {
				return v
			}
			depth--
		}
	}
	first := random(4)
	return []*deriveValue{first, random(3), g.nearly(first, 1), random(2), g.nearly(first, 0.3)}
}

// nearly returns a copy with a change somewhere, or no change.
func (g *deriveGen) nearly(v *deriveValue, chance float64) *deriveValue {
	if g.Float64() > chance {
		return v
	}
	if len(v.args) == 0 || g.Intn(8) == 0 {
		return g.value(v.ty, 1)
	}
	copied := *v
	copied.args = slices.Clone(v.args)
	i := g.Intn(len(v.args))
	copied.args[i] = g.nearly(v.args[i], 1)
	if v.ty.name == "Map.Map" {
		copied.sortKeys()
	}
	return &copied
}

// sortKeys puts the pairs of a Map in order, with one for each key.
func (v *deriveValue) sortKeys() {
	key := func(x, y *deriveValue) int { return x.args[0].compared(y.args[0]) }
	slices.SortStableFunc(v.args, key)
	v.args = slices.CompactFunc(v.args, func(x, y *deriveValue) bool { return key(x, y) == 0 })
}

// code returns the value as an argument in Rex.
func (v *deriveValue) code() string {
	parts := make([]string, len(v.args))
	for i, arg := range v.args {
		parts[i] = arg.code()
	}
	switch v.ty.name {
	case "Int", "Float", "Bool":
		if text := v.text(); strings.HasPrefix(text, "-") {
			return "(" + text + ")"
		} else if text == "1e+21" {
			return "1000000000000000000000.0"
		}
		return v.text()
	case "String":
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(v.str) + `"`
	case "()":
		return "()"
	case "->":
		return `(\x -> x)`
	case "[]":
		return "[" + strings.Join(parts, ", ") + "]"
	case "(,)":
		return "(" + strings.Join(parts, ", ") + ")"
	case "Map.Map":
		slices.Reverse(parts)
		return "(Map.fromList [" + strings.Join(parts, ", ") + "])"
	}
	c := v.ty.decl.ctors[v.ctor]
	if v.ty.decl.record && !v.ty.decl.builtIn && len(parts)%2 == 0 { // and otherwise by position
		for i := range parts {
			parts[i] = c.fields[i] + " = " + parts[i]
		}
		return "(" + c.name + " { " + strings.Join(parts, ", ") + " })"
	}
	if len(parts) == 0 {
		return c.name
	}
	return "(" + c.name + " " + strings.Join(parts, " ") + ")"
}

// text returns what show has to give.
func (v *deriveValue) text() string {
	parts := make([]string, len(v.args))
	for i, arg := range v.args {
		parts[i] = arg.text()
	}
	switch v.ty.name {
	case "Int":
		return fmt.Sprint(int(v.number))
	case "Float":
		if text := fmt.Sprint(v.number); strings.ContainsAny(text, ".e") {
			return text
		}
		return fmt.Sprint(v.number) + ".0"
	case "Bool":
		return fmt.Sprint(v.number == 1)
	case "String":
		return v.str
	case "()":
		return "()"
	case "->":
		return "<function>"
	case "[]", "Map.Map":
		return "[" + strings.Join(parts, ", ") + "]"
	case "(,)":
		return "(" + strings.Join(parts, ", ") + ")"
	}
	d := v.ty.decl
	switch {
	case d.ownShow && d.record:
		return "~" + parts[0]
	case d.ownShow:
		return fmt.Sprintf("~%d", v.ctor)
	case d.record:
		for i := range parts {
			parts[i] = fmt.Sprintf("f%d = %s", i, parts[i])
		}
		return d.name + " { " + strings.Join(parts, ", ") + " }"
	}
	return strings.Join(append([]string{d.ctors[v.ctor].name}, parts...), " ")
}

// equal says whether two values of one type are equal.
func (v *deriveValue) equal(w *deriveValue) bool {
	if d := v.ty.decl; d != nil && d.ownOrder {
		if d.record {
			return v.args[0].equal(w.args[0])
		}
		return v.ctor == w.ctor
	}
	return v.number == w.number && v.str == w.str && v.ctor == w.ctor && slices.EqualFunc(v.args, w.args, (*deriveValue).equal)
}

// compared returns a negative number, 0 or a positive one.
func (v *deriveValue) compared(w *deriveValue) int {
	if d := v.ty.decl; d != nil && d.ownOrder {
		if d.record {
			return w.args[0].compared(v.args[0])
		}
		return cmp.Compare(w.ctor, v.ctor)
	}
	if order := cmp.Or(cmp.Compare(v.number, w.number), cmp.Compare(v.str, w.str), cmp.Compare(v.ctor, w.ctor)); order != 0 {
		return order
	}
	return slices.CompareFunc(v.args, w.args, (*deriveValue).compared)
}
