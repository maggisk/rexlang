package codegen_test

// hostFiles is a module with companion files for both targets. What is in its types has the type any
// in Go, and the functions get and return values as companion files see them.
var hostFiles = map[string]string{
	"rex.toml": "[package]\nname = \"app\"\n",
	"src/Host.rex": `import Std:Maybe (Maybe)
import Std:Result (Result)

export type Named = { name : String, size : Int, more : Maybe Float }

export type Wide a = { one : Int, two : Float, three : a, four : [a], five : Named, six : Int -> Int }

export type Look = Near | Far Int Named | Many Int Float String Bool (Int, Float) [Int]

export type Side = L | R | M

export type Only a = Only a Int

export external same : a -> a

export external pair : a -> b -> (a, b)

export external applied : (a -> b) -> a -> b

export external firstOf : [a] -> Maybe a

export external checked : Int -> a -> Result a String

export external halves : Float -> (Float, Float)

export external upTo : Int -> [Int]

export external named : String -> Int -> Named

export external widen : a -> Named -> (Int -> Int) -> Wide a

export external look : Int -> Named -> Look

export external sideOf : Look -> Side

export external nothing : a -> ()

export external keep : a -> Int

export external kept : Int -> a

export external limit : Int

export external ratio : Float
`,
	"src/Host.go": `package app

import "errors"

func app_Host_same(x any) any { return x }

func app_Host_pair(a, b any) any { return Tuple2{a, b} }

func app_Host_applied(f any, x any) any { return rex__apply(f, x) }

func app_Host_firstOf(xs *RexList) *any {
	if xs == nil {
		return nil
	}
	return &xs.Head
}

func app_Host_checked(n int64, x any) (any, error) {
	if n%2 == 0 {
		return x, nil
	}
	return nil, errors.New("odd")
}

func app_Host_halves(x float64) Tuple2 { return Tuple2{F0: x / 2, F1: x / 4} }

func app_Host_upTo(n int64) *RexList {
	var list *RexList
	for i := n % 5; i > 0; i-- {
		list = &RexList{Head: i, Tail: list}
	}
	return list
}

func app_Host_named(name string, size int64) Rex_Named {
	return Rex_Named{Name: name, Size: size, More: Rex_Maybe_Just{F0: 1.5}}
}

func app_Host_widen(x, named, f any) any {
	n := named.(Rex_Named)
	return Rex_Wide{One: n.Size.(int64), Two: 2.5, Three: x, Four: &RexList{Head: x}, Five: n, Six: f}
}

func app_Host_look(n int64, named any) any {
	switch n % 3 {
	case 0:
		return Rex_Look_Near{}
	case 1:
		return Rex_Look_Far{F0: n, F1: named.(Rex_Named)}
	}
	// Without the last field, which is a list
	return Rex_Look_Many{F0: n, F1: 0.5, F2: named.(Rex_Named).Name, F3: true, F4: Tuple2{n, 1.5}}
}

func app_Host_sideOf(look any) any {
	switch look := look.(type) {
	case Rex_Look_Far:
		if look.F0.(int64) > 100 {
			return Rex_Side_M{}
		}
		return Rex_Side_R{}
	case Rex_Look_Many:
		if look.F3.(bool) && look.F4.(Tuple2).F1.(float64) > 1.0 {
			return Rex_Side_L{}
		}
	}
	return Rex_Side_M{}
}

func app_Host_nothing(x any) any { return x }

var things []any

func app_Host_keep(x any) int64 {
	things = append(things, x)
	return int64(len(things) - 1)
}

func app_Host_kept(n int64) any { return things[n] }

var app_Host_limit int64 = 12

var app_Host_ratio = 0.75
`,
	"src/Host.mjs": `export function same(x) { return x; }
export function pair(a, b) { return [a, b]; }
export function applied(f, x) { return f(x); }
export function firstOf(xs) { return xs === null ? { $tag: "Nothing" } : { $tag: "Just", _0: xs.head }; }
export function checked(n, x) { return n % 2 === 0 ? { $tag: "Ok", _0: x } : { $tag: "Err", _0: "odd" }; }
export function halves(x) { return [x / 2, x / 4]; }
export function upTo(n) {
    let list = null;
    for (let i = n % 5; i > 0; i--) list = { $tag: "Cons", head: i, tail: list };
    return list;
}
export function named(name, size) { return { name, size, more: { $tag: "Just", _0: 1.5 } }; }
export function widen(x, n, f) {
    return { one: n.size, two: 2.5, three: x, four: { $tag: "Cons", head: x, tail: null }, five: n, six: f };
}
export function look(n, named) {
    if (n % 3 === 0) return { $tag: "Near" };
    if (n % 3 === 1) return { $tag: "Far", _0: n, _1: named };
    return { $tag: "Many", _0: n, _1: 0.5, _2: named.name, _3: true, _4: [n, 1.5], _5: null };
}
export function sideOf(look) {
    if (look.$tag === "Far") return { $tag: look._0 > 100 ? "M" : "R" };
    if (look.$tag === "Many" && look._3 && look._4[1] > 1) return { $tag: "L" };
    return { $tag: "M" };
}
export function nothing(x) { return x; }
const things = [];
export function keep(x) { return things.push(x) - 1; }
export function kept(n) { return things[n]; }
export const limit = 12;
export const ratio = 0.75;
`,
}

// hostTypes and hostFuncs describe the module for generators of programs. They do not have keep and kept, because not every Int is
// the number of something that was kept.
var (
	rNamed = &rdecl{name: "Named", record: true, ctors: []rctor{{"Named", []*rty{rString, rInt, rMaybe(rFloat)}, []string{"name", "size", "more"}}}}
	rWide  = &rdecl{name: "Wide", params: 1, record: true, ctors: []rctor{{"Wide", []*rty{rInt, rFloat, rA, rlist(rA), declared(rNamed), rfun(rInt, rInt)},
		[]string{"one", "two", "three", "four", "five", "six"}}}}
	rLook = &rdecl{name: "Look", ctors: []rctor{{name: "Near"}, {name: "Far", args: []*rty{rInt, declared(rNamed)}},
		{name: "Many", args: []*rty{rInt, rFloat, rString, rBool, rPair(rInt, rFloat), rlist(rInt)}}}}
	rSide = &rdecl{name: "Side", ctors: []rctor{{name: "L"}, {name: "R"}, {name: "M"}}}
	rOnly = &rdecl{name: "Only", params: 1, ctors: []rctor{{name: "Only", args: []*rty{rA, rInt}}}}

	hostTypes = []*rdecl{rNamed, rWide, rLook, rSide, rOnly}
	hostFuncs = []rfunc{
		{"same", []*rty{rA}, rA, []string{"a"}, nil},
		{"pair", []*rty{rA, rB}, rPair(rA, rB), []string{"a", "b"}, nil},
		{"applied", []*rty{rfun(rA, rB), rA}, rB, []string{"a", "b"}, nil},
		{"firstOf", []*rty{rlist(rA)}, rMaybe(rA), []string{"a"}, nil},
		{"checked", []*rty{rInt, rA}, &rty{of: "Result", args: []*rty{rA, rString}}, []string{"a"}, nil},
		{"halves", []*rty{rFloat}, rPair(rFloat, rFloat), nil, nil},
		{"upTo", []*rty{rInt}, rlist(rInt), nil, nil},
		{"named", []*rty{rString, rInt}, declared(rNamed), nil, nil},
		{"widen", []*rty{rA, declared(rNamed), rfun(rInt, rInt)}, declared(rWide, rA), []string{"a"}, nil},
		{"look", []*rty{rInt, declared(rNamed)}, declared(rLook), nil, nil},
		{"sideOf", []*rty{declared(rLook)}, declared(rSide), nil, nil},
		{"nothing", []*rty{rA}, rUnit, []string{"a"}, nil},
		{"limit", nil, rInt, nil, nil},
		{"ratio", nil, rFloat, nil, nil},
	}
)

func declared(d *rdecl, args ...*rty) *rty { return &rty{of: d.name, decl: d, args: args} }
