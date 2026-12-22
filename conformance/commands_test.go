package conformance

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The checks in this file need more than compiling one program and looking at
// its output. They use known_failures.txt in the same way as the cases.

// command runs rex in a directory with the given files.
func command(t *testing.T, files map[string]string, args ...string) (dir string, r result) {
	t.Helper()
	dir = t.TempDir()
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	return dir, run(t, dir, compileTimeout, rexBinary(t), args...)
}

func TestProgramArguments(t *testing.T) {
	t.Parallel()
	_, r := command(t, map[string]string{"main.rex": `import Std:IO (println)
import Std:String (join)

export
main args =
    let _ = println (join "," args)
    in 0
`}, "main.rex", "one", "two words")
	problem := ""
	if r.exit != 0 || r.stdout != "one,two words\n" {
		problem = "main should get the arguments after the file name: " + r.String()
	}
	check(t, "commands/program-arguments", "native", problem)
}

// TestTwoProgramsInOneDirectory runs different programs at the same time in the
// same directory. Each has to run its own code.
func TestTwoProgramsInOneDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	names := []string{"a", "b", "c", "d"}
	for _, name := range names {
		writeFile(t, filepath.Join(dir, name+".rex"), fmt.Sprintf(`import Std:IO (println)

export
main _ =
    let _ = println "this is %s"
    in 0
`, name))
	}
	rex := rexBinary(t)
	problem := ""
	// One round can come out right by luck.
	for round := 0; round < 10 && problem == ""; round++ {
		results := make([]result, len(names))
		var wg sync.WaitGroup
		for i, name := range names {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i] = run(t, dir, compileTimeout, rex, name+".rex")
			}()
		}
		wg.Wait()
		for i, name := range names {
			if want := "this is " + name + "\n"; results[i].stdout != want {
				problem = fmt.Sprintf("running %s.rex: %s", name, results[i])
			}
		}
	}
	check(t, "commands/two-programs-in-one-directory", "native", problem)
}

// TestOneProgramAtTheSameTime starts the same program several times at once, while
// its source changes in between. Each has to run the version that it read.
func TestOneProgramAtTheSameTime(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rex := rexBinary(t)
	source := func(version int) string {
		return fmt.Sprintf("import Std:IO (println)\n\nexport\nmain _ =\n    let _ = println \"version %d\"\n    in 0\n", version)
	}
	problem := ""
	for version := 0; version < 4 && problem == ""; version++ {
		writeFile(t, filepath.Join(dir, "main.rex"), source(version))
		results := make([]result, 4)
		var wg sync.WaitGroup
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i] = run(t, dir, compileTimeout, rex, "main.rex")
			}()
		}
		wg.Wait()
		for _, r := range results {
			if want := fmt.Sprintf("version %d\n", version); r.exit != 0 || r.stdout != want || r.stderr != "" {
				problem = fmt.Sprintf("want %q: %s", want, r)
			}
		}
	}
	check(t, "commands/one-program-at-the-same-time", "native", problem)
}

// TestCommandsAgreeAboutMain runs every command that makes a program on a file
// without a main that fits. All have to say the same.
func TestCommandsAgreeAboutMain(t *testing.T) {
	t.Parallel()
	problem := ""
	for source, want := range map[string]string{
		"x = 1\n":                      "no main function",
		"export\nmain _ = \"done\"\n":  "main must have type",
		"export\nmain = error \"x\"\n": "main has to be a function",
	} {
		first := ""
		for _, args := range [][]string{
			{"main.rex"}, {"build", "main.rex"}, {"--compile-go", "main.rex"}, {"--compile", "--target=browser", "main.rex"},
		} {
			_, r := command(t, map[string]string{"main.rex": source}, args...)
			if r.exit != 1 || !strings.Contains(r.stderr, want) {
				problem += fmt.Sprintf("rex %s: want %q\n%s\n", strings.Join(args, " "), want, r)
			}
			if first == "" {
				first = r.stderr
			} else if r.stderr != first {
				problem += fmt.Sprintf("rex %s says something else than rex main.rex:\n%s\n%s\n", strings.Join(args, " "), r.stderr, first)
			}
		}
	}
	check(t, "commands/agree-about-main", "native", problem)
}

// TestReproducibleOutput compiles one program several times. The generated code
// has to be the same each time, or builds are never served from a cache.
func TestReproducibleOutput(t *testing.T) {
	source := `import Std:IO (println)
import Std:Json (stringify, JNull)
import Std:Map as M

type Shape = Circle Int | Square Int

type Point = { x : Int, y : Int }

type Size = { w : Int, h : Int }

impl Show Shape where
    show s =
        match s
            when Circle r ->
                "circle ${r}"
            when Square a ->
                "square ${a}"

export
main _ =
    let
        point = Point 1 2
        _ = println "${M.size (M.fromList [(1, 2)])}${stringify JNull}"
        _ = println (show (Circle point.x))
    in 0
`
	tests := []struct {
		target string
		args   []string
		output string
		builds int // enough that equal output is never luck
	}{
		{"native", []string{"--compile-go", "main.rex"}, "main_go/main.go", 10},
		{"browser", []string{"--compile", "--target=browser", "main.rex"}, "dist/Main.mjs", 60},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()
			problem, first := "", ""
			for i := 0; i < tt.builds && problem == ""; i++ {
				dir, r := command(t, map[string]string{"main.rex": source}, tt.args...)
				if r.exit != 0 {
					t.Fatalf("does not compile: %s", r)
				}
				code, err := os.ReadFile(filepath.Join(dir, tt.output))
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					first = string(code)
				} else if string(code) != first {
					problem = fmt.Sprintf("build %d differs from the first one", i+1)
				}
			}
			check(t, "commands/reproducible-output", tt.target, problem)
		})
	}
}

// TestHelperThatEndsWithAssert runs tests that share a helper function whose
// last expression is an assert.
func TestHelperThatEndsWithAssert(t *testing.T) {
	files := map[string]string{"a.rex": `isPositive x =
    assert (x > 0)

test "helper" =
    isPositive 1
`}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			if _, r := command(t, files, "--test", "--target="+target, "a.rex"); r.exit != 0 || r.stdout != "1 passed, 0 failed\n" {
				problem = r.String()
			}
			check(t, "commands/test-helper-that-ends-with-assert", target, problem)
		})
	}
}

// TestTestThatEndsWithDefinition runs tests of which the last line defines
// something. What that line does still counts.
func TestTestThatEndsWithDefinition(t *testing.T) {
	files := map[string]string{"a.rex": `import Std:IO (println)

check x =
    let _ = assert (x == 1)
    in ()

test "value" =
    let x = println "value"

test "ignored" =
    assert true
    let _ = check 1

test "fails" =
    let _ = check 2

test "pattern" =
    let (a, b) = (1, println "pattern")

test "function" =
    let twice n = n * 2

test "recursive function" =
    let rec down n = if n == 0 then 0 else down (n - 1)

test "expression" =
    let _ = (1, 2)
`}

	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			_, r := command(t, files, "--test", "--target="+target, "a.rex")
			if r.exit != 1 || r.stdout != "value\npattern\n6 passed, 1 failed\n" || !strings.Contains(r.stderr, "FAIL: fails") {
				problem = r.String()
			}
			check(t, "commands/test-that-ends-with-definition", target, problem)
		})
	}
}

// TestFileNames runs programs in files with all kinds of names. Those end up in
// the names of the generated code and of the files around it.
func TestFileNames(t *testing.T) {
	source := `import Std:IO (println)

type Shape = Circle | Square

impl Show Shape where
    show s =
        match s
            when Circle ->
                "circle"
            when Square ->
                "square"

three = 3

double x = x * 2

export
main _ =
    let _ = println "${double three} ${show Circle}"
    in 0
`
	for _, name := range []string{"01_intro", "2", "new", "old", "main_test", "x_windows", "two words", "größe", "class", "a-b", "Std"} {
		for _, target := range targets {
			t.Run(name+"/"+target, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				writeFile(t, filepath.Join(dir, name+".rex"), source)
				compiled, program := compile(t, dir, target, name+".rex")
				problem := ""
				if compiled.exit != 0 {
					problem = "does not compile: " + compiled.String()
				} else if r := run(t, dir, runTimeout, program[0], program[1:]...); r.exit != 0 || r.stdout != "6 circle\n" {
					problem = r.String()
				}
				check(t, "commands/file-names", target, problem)
			})
		}
	}
}

// packageWithCompanions is a project whose dependency implements an external
// in Go and in JavaScript.
var packageWithCompanions = map[string]string{
	"app/rex.toml":       "[package]\nname = \"app\"\nversion = \"0.1.0\"\n\n[dependencies]\nlib = { path = \"../lib\" }\n",
	"lib/rex.toml":       "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
	"lib/src/Native.rex": "export external twice : Int -> Int\n",
	"lib/src/Native.go":  "package lib\n\nfunc lib_Native_twice(n int64) int64 {\n\treturn n * 2\n}\n",
	"lib/src/Native.mjs": "export function twice(n) {\n    return n * 2;\n}\n",
	"app/src/Main.rex": `import Std:IO (println)
import lib:Native (twice)

export
main _ =
    let _ = println "${twice 21}"
    in 0

test "twice" =
    assert (twice 2 == 4)
`,
	"app/src/Other.rex": `import lib:Native (twice)

test "twice of twice" =
    assert (twice (twice 2) == 8)
`,
}

func TestPackageWithCompanions(t *testing.T) {
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, content := range packageWithCompanions {
				writeFile(t, filepath.Join(dir, name), content)
			}
			app := filepath.Join(dir, "app")

			compiled, program := compile(t, app, target, "src/Main.rex")
			problem := ""
			if compiled.exit != 0 {
				problem = "does not compile: " + compiled.String()
			} else if r := run(t, app, runTimeout, program[0], program[1:]...); r.exit != 0 || r.stdout != "42\n" {
				problem = "expected 42: " + r.String()
			}
			check(t, "commands/package-with-companion-files", target, problem)

			problem = ""
			r := run(t, app, compileTimeout, rexBinary(t), "--test", "--target="+target, "src/Main.rex")
			if r.exit != 0 || r.stdout != "1 passed, 0 failed\n" {
				problem = r.String()
			}
			check(t, "commands/test-package-with-companion-files", target, problem)

			problem = ""
			r = run(t, app, compileTimeout, rexBinary(t), "--test", "--target="+target, "src/Main.rex", "src/Other.rex")
			if r.exit != 0 || r.stdout != "1 passed, 0 failed\n1 passed, 0 failed\n" {
				problem = r.String()
			}
			check(t, "commands/test-several-files-with-companion-files", target, problem)
		})
	}
}

// TestCompanionFiles covers what companion files and the rest of a program know
// about each other. The companion file of a module calls its types by their bare
// names, so the app and other packages must be able to have types of that name.
func TestCompanionFiles(t *testing.T) {
	value := `export type Value = Number Int | Nothing

export external parse : String -> Value
`
	goFile := func(prefix string) string {
		return "package " + prefix + `

import "strconv"

func ` + prefix + `_Value_parse(s string) any {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return Rex_Value_Nothing{}
	}
	return Rex_Value_Number{F0: n}
}
`
	}
	jsFile := `import { Number as number, Nothing } from "./Value.types.mjs";

export function parse(s) {
    const n = globalThis.Number(s);
    return Number.isInteger(n) ? number(n) : Nothing;
}
`
	jsFile = strings.Replace(jsFile, "Number.isInteger", "globalThis.Number.isInteger", 1)
	base := map[string]string{
		"app/rex.toml":      "[package]\nname = \"app\"\n\n[dependencies]\nlib = { path = \"../lib\" }\nother = { path = \"../other\" }\n",
		"lib/rex.toml":      "[package]\nname = \"lib\"\n",
		"lib/src/Value.rex": value,
		"lib/src/Value.go":  goFile("lib"),
		"lib/src/Value.mjs": jsFile,
	}
	show := `
import Std:IO (println)
import lib:Value as V

text v =
    match v
        when V.Number n ->
            "${n}"
        when V.Nothing ->
            "nothing"
`
	tests := []struct {
		id    string
		files map[string]string
		out   string
		want  []string // of the error. With out, it is only one in Go
	}{
		{id: "companion-files-create-types", files: map[string]string{
			"app/src/Main.rex": show + `
export
main _ =
    let _ = println "${text (V.parse "12")} ${text (V.parse "x")}"
    in 0
`,
		}, out: "12 nothing\n"},
		{id: "app-has-a-type-like-one-with-a-companion-file", files: map[string]string{
			"app/src/Main.rex": show + `
type Value = Number String

impl Show Value where
    show v =
        match v
            when Number s ->
                "own " ++ s

export
main _ =
    let _ = println "${text (V.parse "12")} ${show (Number "x")}"
    in 0
`,
		}, out: "12 own x\n"},
		{id: "lists-from-a-companion-file", files: map[string]string{
			"app/src/Nums.rex": "export external upTo : Int -> [Int]\n\nexport external with : Int -> [Int] -> [Int]\n",
			"app/src/Nums.go": `package app

func app_Nums_upTo(n int64) *RexList {
	var list *RexList
	for i := n; i > 0; i-- {
		list = &RexList{Head: i, Tail: list}
	}
	return list
}

func app_Nums_with(n int64, rest *RexList) *RexList { return &RexList{Head: n, Tail: rest} }
`,
			"app/src/Nums.mjs": `import { arrayToList, cons } from "./rex_prelude.mjs";

export function upTo(n) { return arrayToList(Array.from({ length: n }, (_, i) => i + 1)); }
const add = (n, rest) => cons(n, rest);
export { add as with };
`,
			"app/src/Main.rex": `import Std:IO (println)
import Nums (upTo, with)

type Own = Nil | Cons Int Own

trait Describe a where
    describe : a -> String

impl Describe Own where
    describe _ = "own"

impl Describe (List a) where
    describe _ = "list"

export
main _ =
    let
        _ = println "${upTo 3} ${Cons 1 Nil}"
        _ = println (show (with 0 (upTo 2)))
        _ = println "${describe (upTo 1)} ${describe (with 1 [])} ${describe (Cons 1 Nil)}"
    in 0
`,
		}, out: "[1, 2, 3] Cons 1 Nil\n[0, 1, 2]\nlist list own\n"},
		// A field of a struct that Go code does not set is an empty list
		{id: "empty-lists-that-a-companion-file-leaves-out", files: map[string]string{
			"app/src/Page.rex": "export type Page = { title : String, tags : [String], links : [Int], size : (Int, Float), next : Next }\n\nexport type Next = End | More Int [Page]\n\nexport external page : String -> Page\n\nexport external about : Page -> String\n",
			"app/src/Page.go": `package app

func app_Page_page(title string) any {
	return Rex_Page{Title: title, Size: Tuple2{F0: int64(1), F1: 2.5}, Next: Rex_Next_More{F0: int64(3)}}
}

func app_Page_about(page any) string {
	p := page.(Rex_Page)
	text := p.Title.(string)
	for tags := p.Tags.(*RexList); tags != nil; tags = tags.Tail {
		text += " " + tags.Head.(string)
	}
	if p.Size.(Tuple2).F1.(float64) > 1.0 && p.Next.(Rex_Next_More).F0.(int64) == 3 {
		text += "!"
	}
	return text
}
`,
			"app/src/Page.mjs": `import { listToArray } from "./rex_prelude.mjs";

export function page(title) { return { title, tags: null, links: null, size: [1, 2.5], next: { $tag: "More", _0: 3, _1: null } }; }
export function about(p) { return [p.title, ...listToArray(p.tags)].join(" ") + (p.size[1] > 1 && p.next._0 === 3 ? "!" : ""); }
`,
			"app/src/Main.rex": `import Std:IO (println)
import Page (Page, End, More, page, about)

links p =
    match p
        when Page { links = [], next = More n [] } ->
            n
        when Page { links = [x|_] } ->
            x
        when _ ->
            0

export
main _ =
    let
        p = page "a"
        q = { p | tags = "t" :: p.tags, links = [7] }
        _ = println p
        _ = println "${about { p | tags = [] }} ${about q} ${links p} ${links q} ${p == page "a"} ${p < q}"
    in 0
`,
		}, out: "Page { title = a, tags = [], links = [], size = (1, 2.5), next = More 3 [] }\na! a t! 3 7 true true\n"},
		// The function can return anything, or nothing at all: Rex sees ()
		{id: "nothing-from-a-companion-file", files: map[string]string{
			"app/src/Log.rex": "export external log : Int -> ()\n\nexport external logBoth : Int -> Int -> ()\n\nexport external isNothing : a -> Bool\n",
			"app/src/Log.go":  "package app\n\nfunc app_Log_log(n int64) any { return n }\n\nfunc app_Log_logBoth(a, b int64) {}\n\nfunc app_Log_isNothing(x any) bool { return x == nil }\n",
			"app/src/Log.mjs": "export function log(n) { return n; }\n\nexport function logBoth(a, b) { return a + b; }\n\nexport function isNothing(x) { return x === undefined; }\n",
			"app/src/Main.rex": `import Std:IO (println)
import Std:List (map)
import Log (isNothing, log, logBoth)

ignored f =
    let _ = f 1
    in "ignored"

export
main _ =
    let
        _ = println "${log 1} ${logBoth 1 2} ${[log 1, logBoth 1 2]}"
        _ = println (show (map log [1, 2]) ++ show (map (logBoth 3) [1]))
        _ = println "${log 1 == ()} ${logBoth 1 2 == log 3} ${(log 1, 1)} ${ignored log}"
        _ = println "${map log [1] == [()]} ${map (logBoth 3) [1] == map log [2]}"
        _ = println "${isNothing (log 1)} ${map log [1] |> map isNothing} ${isNothing (logBoth 1 2)} ${isNothing 1}"
    in 0
`,
		}, out: "() () [(), ()]\n[(), ()][()]\ntrue true ((), 1) ignored\ntrue true\ntrue [true] true false\n"},
		// 0.1 * 0.3 is a little more than 0.03 before it is rounded. Go may add to it without rounding it, also
		// if the product is worked out in another function (see numbers/products-are-rounded)
		{id: "products-from-a-companion-file", files: map[string]string{
			"app/src/Calc.rex": "import Std:Maybe (Maybe)\n\nexport external mul : Float -> Float -> Float\n\nexport external pair : Float -> Float -> (Float, Float)\n\nexport external some : Float -> Float -> Maybe Float\n\nexport external whole : Float -> Float -> a\n",
			"app/src/Calc.go": `package app

func app_Calc_mul(a, b float64) float64 { return a * b }

func app_Calc_pair(a, b float64) any { return Tuple2{a * b, a} }

func app_Calc_some(a, b float64) *float64 { x := a * b; return &x }

func app_Calc_whole(a, b float64) any { return a * b }
`,
			"app/src/Calc.mjs": "export const mul = (a, b) => a * b;\nexport const pair = (a, b) => [a * b, a];\nexport const some = (a, b) => ({ $tag: \"Just\", _0: a * b });\nexport const whole = mul;\n",
			"app/src/Main.rex": `import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Calc (mul, pair, some, whole)

first : (Float, Float) -> Float
first p =
    match p
        when (x, _) ->
            x

orZero : Maybe Float -> Float
orZero m =
    match m
        when Just x ->
            x
        when Nothing ->
            0.0

sums : Float -> Float -> Float -> [Float]
sums a b c = [mul a b + c, first (pair a b) + c, orZero (some a b) + c, whole a b + c]

export
main _ =
    let _ = println "${sums 0.1 0.3 (-0.03)} ${mul 0.1 0.3}"
    in 0
`,
		}, out: "[0.0, 0.0, 0.0, 0.0] 0.03\n"},
		// The program itself only passes these on, or does not mention them at all
		{id: "large-tuples-from-a-companion-file", files: map[string]string{
			"app/src/Many.rex": `import Std:Maybe (Maybe)

export type Row = Row (Int, Int, Int, Int, Int, Int)

export external five : Int -> (Int, Int, Int, Int, Int)

export external row : Int -> Row

export external unused : Int -> Maybe [(Int, Int, Int, Int, Int, Int, Int)]
`,
			"app/src/Many.go": `package app

func app_Many_five(n int64) any { return Tuple5{n, n, n, n, n + 1} }

func app_Many_row(n int64) any { return Rex_Row_Row{F0: Tuple6{n, n, n, n, n, n}} }

func app_Many_unused(n int64) **RexList {
	list := &RexList{Head: Tuple7{n, n, n, n, n, n, n}}
	return &list
}
`,
			"app/src/Many.mjs": `import { Row } from "./Many.types.mjs";

export function five(n) { return [n, n, n, n, n + 1]; }
export function row(n) { return Row([n, n, n, n, n, n]); }
export function unused(n) { return null; }
`,
			"app/src/Main.rex": `import Std:IO (println)
import Many (five, row)

export
main _ =
    let
        _ = println "${five 1 == five 1} ${five 1 == five 2} ${show (five 3)}"
        _ = println "${row 4 == row 4}"
    in 0
`,
		}, out: "true false (3, 3, 3, 3, 4)\ntrue\n"},
		{id: "companion-files-with-one-file-name", files: map[string]string{
			"app/src/Foo/Util.rex": "export type Shape = Circle Int | Dot\n\nimpl Show Shape where\n    show s =\n        match s\n            when Circle n ->\n                \"circle ${n}\"\n            when Dot ->\n                \"dot\"\n\nexport external make : Int -> Shape\n",
			"app/src/Foo/Util.go":  "package app\n\nfunc app_Foo_Util_make(n int64) any { return Rex_Shape_Circle{F0: n} }\n",
			"app/src/Foo/Util.mjs": "import { Circle } from \"./Util.types.mjs\";\nimport { cons } from \"./rex_prelude.mjs\";\n\nexport function make(n) { return Circle(n); }\n",
			"app/src/Bar/Util.rex": "export type Color = Red Int | Blue\n\nimpl Show Color where\n    show c =\n        match c\n            when Red n ->\n                \"red ${n}\"\n            when Blue ->\n                \"blue\"\n\nexport external make : Int -> Color\n",
			"app/src/Bar/Util.go":  "package app\n\nfunc app_Bar_Util_make(n int64) any { return Rex_Color_Red{F0: n} }\n",
			"app/src/Bar/Util.mjs": "import { cons, listToArray } from \"./rex_prelude.mjs\";\nimport { Red } from \"./Util.types.mjs\";\n\nexport function make(n) { return Red(listToArray(cons(n, null))[0]); }\n",
			"app/src/Sub/Main.rex": "export external twice : Int -> Int\n",
			"app/src/Sub/Main.go":  "package app\n\nfunc app_Sub_Main_twice(n int64) int64 { return n * 2 }\n",
			"app/src/Sub/Main.mjs": "export function twice(n) { return n * 2; }\n",
			"app/src/Main.rex": `import Std:IO (println)
import Foo.Util as F
import Bar.Util as B
import Sub.Main (twice)

export
main _ =
    let _ = println "${show (F.make 1)} ${show (B.make (twice 1))}"
    in 0
`,
		}, out: "circle 1 red 2\n"},
		{id: "two-companion-files-with-one-type-name", files: map[string]string{
			"other/rex.toml":      "[package]\nname = \"other\"\n",
			"other/src/Value.rex": value,
			"other/src/Value.go":  goFile("other"),
			"other/src/Value.mjs": jsFile,
			"app/src/Main.rex": show + `
import other:Value as O

export
main _ =
    let
        _ = O.parse "1"
        _ = println (text (V.parse "12"))
    in 0
`,
		}, want: []string{"lib:Value and other:Value", "type called Value", "Rename one"}, out: "12\n"},
	}
	for _, tt := range tests {
		for _, target := range targets {
			t.Run(tt.id+"/"+target, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				for _, files := range []map[string]string{base, tt.files} {
					for name, content := range files {
						writeFile(t, filepath.Join(dir, name), content)
					}
				}
				app := filepath.Join(dir, "app")
				compiled, program := compile(t, app, target, "src/Main.rex")
				problem := ""
				if tt.want != nil && (target == "native" || tt.out == "") {
					want := expectation{rejects: tt.want}
					problem = want.checkRejection(compiled)
				} else if compiled.exit != 0 {
					problem = "does not compile: " + compiled.String()
				} else if r := run(t, app, runTimeout, program[0], program[1:]...); r.exit != 0 || r.stdout != tt.out {
					problem = fmt.Sprintf("want %q: %s", tt.out, r)
				}
				check(t, "commands/"+tt.id, target, problem)
			})
		}
	}
}

// TestLinesOfTests runs tests with lines that only do something, and a let that can end with an Err.
func TestLinesOfTests(t *testing.T) {
	files := map[string]string{"a.rex": `import Std:IO (println)
import Std:Maybe (Just, Nothing)
import Std:Result (Ok, Err)

positive x = assert (x > 0)

test "lines" =
    println "first"
    [1, 2]
        |> println
    let x = -5
    assert x<-1
    assert (x)<-1
    if x<-1 then
        positive 1
    else
        println "never"
    match x
        when 1 ->
            println "never"
        when _ ->
            println "last"

test "a line that fails" =
    positive 1
    positive 0
    println "never"

test "arrow" =
    let r =
            let
                a <- Ok 1
                println "a is ${a}"
                b <- Err "no b"
                println "never"
            in Ok (a + b)
    assert r == Err "no b"
    let
        println "a let in a test"
        m = let x <- Nothing in Just (x + 1)
    in assert m == Nothing
`}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			_, r := command(t, files, "--test", "--target="+target, "a.rex")
			if r.exit != 1 || r.stdout != "first\n[1, 2]\nlast\na is 1\na let in a test\n2 passed, 1 failed\n" || !strings.Contains(r.stderr, "FAIL: a line that fails") {
				problem = r.String()
			}
			check(t, "commands/lines-of-tests", target, problem)
		})
	}
}

// TestBlocksThatIgnoreAValue has tests whose last step is no assertion. In JavaScript,
// some of these values would mean something else as a statement.
func TestBlocksThatIgnoreAValue(t *testing.T) {
	code := "import Std:Maybe (Just, Nothing)\n\ntype State = Loading | Done Int\n\ntype User = { name : String, age : Int }\n\nann = User { name = \"Ann\", age = 1 }\n"
	values := []string{
		"[1, 2]", "[]", "User { name = \"Ann\", age = 1 }", "{ ann | age = 2 }", "ann", "ann.age",
		"Loading", "Done", "Done 1", "Nothing", "Just 1", "(1, 2)", "()", "1", "-1", "1 + 1", "\"a\"", "\"${1}\"", "true", "1 :: []",
		"\\x -> x", "if true then [1] else []", "let x = [1] in x", "let x = 1 in Loading",
		"match 1\n        when 1 ->\n            [1]\n        when _ ->\n            []",
	}
	for i, v := range values {
		code += fmt.Sprintf("\ntest \"%d\" =\n    let _ = %s\n", i, v)
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			if _, r := command(t, map[string]string{"a.rex": code}, "--test", "--target="+target, "a.rex"); r.exit != 0 || r.stdout != fmt.Sprintf("%d passed, 0 failed\n", len(values)) {
				problem = r.String()
			}
			check(t, "commands/tests-that-ignore-a-value", target, problem)
		})
	}
}

// TestLibraryTestsItsCompanionFile runs the tests of a module with externals in
// the library itself.
func TestLibraryTestsItsCompanionFile(t *testing.T) {
	files := map[string]string{
		"rex.toml":       packageWithCompanions["lib/rex.toml"],
		"src/Native.rex": packageWithCompanions["lib/src/Native.rex"] + "\ntest \"twice\" =\n    assert (twice 2 == 4)\n",
		"src/Native.go":  packageWithCompanions["lib/src/Native.go"],
		"src/Native.mjs": packageWithCompanions["lib/src/Native.mjs"],
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			if _, r := command(t, files, "--test", "--target="+target, "src/Native.rex"); r.exit != 0 || r.stdout != "1 passed, 0 failed\n" {
				problem = r.String()
			}
			check(t, "commands/test-module-with-companion-file", target, problem)
		})
	}
}

// TestCheckPackageThatImportsItself is what tea-rex does: its modules refer to
// each other by the name of the package.
func TestCheckPackageThatImportsItself(t *testing.T) {
	files := map[string]string{
		"rex.toml":       "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Greet.rex":  "import lib:Names (name)\n\nexport\ngreeting : String\ngreeting = \"hi \" ++ name\n",
		"src/Names.rex":  "export\nname : String\nname = \"Ann\"\n",
		"src/Native.rex": "export external twice : Int -> Int\n",
		"src/Native.go":  "package lib\n\nfunc lib_Native_twice(n int64) int64 {\n\treturn n * 2\n}\n",
		"src/Native.mjs": "export function twice(n) {\n    return n * 2;\n}\n",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			if _, r := command(t, files, "check", "--target="+target); r.exit != 0 {
				problem = r.String()
			}
			check(t, "commands/check-package-that-imports-itself", target, problem)
		})
	}
}

// TestCheckKnowsAllTuples checks a library whose companion file makes tuples of any size. They
// can be in the types that the library declares and in those of its externals.
func TestCheckKnowsAllTuples(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"rex.toml":     "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Many.rex": "export type Row = { cells : (Int, Int, Int, Int, Int, Int) }\n\nexport external five : Int -> [(Int, Int, Int, Int, Int)]\n\nexport external row : Int -> Row\n",
		"src/Many.go": `package lib

func lib_Many_five(n int64) *RexList { return &RexList{Head: Tuple5{n, n, n, n, n}} }

func lib_Many_row(n int64) any { return Rex_Row{Cells: Tuple6{n, n, n, n, n, n}} }
`,
	}
	problem := ""
	if _, r := command(t, files, "check", "--target=native"); r.exit != 0 {
		problem = r.String()
	}
	check(t, "commands/check-knows-all-tuples", "native", problem)
}

// Nor would it know the types that every companion file can use.
func TestCheckKnowsTypesOfTheLibrary(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"rex.toml":     "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Find.rex": "import Std:Maybe (Maybe)\nimport Std:Result (Result)\n\nexport type Failure = NotThere Int\n\nexport external find : (a -> Bool) -> [a] -> Result (Maybe a) Failure\n\nexport external order : Int -> Int -> Ordering\n",
		"src/Find.go": `package lib

func lib_Find_find(fits any, list *RexList) any {
	for n := int64(0); list != nil; list, n = list.Tail, n+1 {
		if rex__apply(fits, list.Head).(bool) {
			return Rex_Result_Ok{F0: Rex_Maybe_Just{F0: list.Head}}
		} else if n > 9 {
			return Rex_Result_Err{F0: Rex_Failure_NotThere{F0: n}}
		}
	}
	return Rex_Result_Ok{F0: Rex_Maybe_Nothing{}}
}

func lib_Find_order(a, b int64) any {
	if a < b {
		return Rex_Ordering_LT{}
	}
	return Rex_Ordering_GT{}
}
`,
		"src/Main.rex": `import Std:IO (println)
import Find (find, order)

export
main _ =
    let _ = println "${find (\x -> x > 1) [1, 2, 3]} ${find (\x -> x > 1) []} ${order 1 2}"
    in 0
`,
	}
	problem := ""
	dir, r := command(t, files, "check", "--target=native")
	if r.exit != 0 {
		problem = r.String()
	} else if r := run(t, dir, compileTimeout, rexBinary(t), "src/Main.rex"); r.stdout != "Ok Just 2 Ok Nothing LT\n" {
		problem = "the program: " + r.String()
	}
	check(t, "commands/check-knows-types-of-the-library", "native", problem)
}

// TestLibraryWithMain covers a library in which main is a function like any
// other, as the one for <main> in an HTML library. Only a program starts with
// main.
// If Go itself does not work, that is no mistake of the compiler, and the suite does not take it for one.
func TestGoThatDoesNotWork(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Main.rex"), "export\nmain _ = 0\n")
	for setting, want := range map[string]string{"GOFLAGS=-bogus": "unknown flag -bogus", "GOOS=plan9001": "unsupported GOOS/GOARCH pair plan9001/"} {
		r := run(t, dir, compileTimeout, "env", setting, rexBinary(t), "Main.rex")
		if r.exit == 0 || compilerBroke(r) || !strings.Contains(r.stderr, "go build failed") || !strings.Contains(r.stderr, want) {
			t.Errorf("%s\n%s", setting, r)
		}
	}
}

// Go files in another directory are another Go package. So rex check only writes the types of a module
// for its companion file: those of other modules have fields of types that this package does not know.
func TestCheckLibraryInSeveralDirectories(t *testing.T) {
	t.Parallel()
	// What earlier versions wrote for the modules without a companion file
	color := `package lib

type Rex_lib__Model__Types__Color uint8

const (
	Rex_lib__Model__Types__Color__Red Rex_lib__Model__Types__Color = 0
	Rex_lib__Model__Types__Color__Green Rex_lib__Model__Types__Color = 1
)

type Rex_lib__Model__Types__Grid struct {
	cells_0 *RexList
	at_1 Tuple2
}

`
	tagged := `package lib

type Rex_lib__Old__Kind interface{ tagRex_lib__Old__Kind() int }

type Rex_lib__Old__Kind__New struct{}
func (Rex_lib__Old__Kind__New) tagRex_lib__Old__Kind() int { return 0 }

type Rex_lib__Old__Kind__Named struct {
	F0 any
}
func (Rex_lib__Old__Kind__Named) tagRex_lib__Old__Kind() int { return 1 }

`
	// These are not from rex
	own := map[string]string{
		"src/Help.types.go":  "package lib\n\n// Rex_Help is written by hand.\ntype Rex_Help struct{}\n",
		"src/Tools.types.go": "package lib\n\nfunc tool() int { return 1 }\n",
		"src/Other.types.go": "package lib\n\ntype Rex_Other struct{}\n\ntype other struct{}\n",
	}
	files := map[string]string{
		"rex.toml":            "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Db.rex":          "import Model.Types (Grid, Color)\n\nexport type Row = { color : Color, grid : Grid }\n\nexport external count : Grid -> Int\n\nexport external first : Int -> Row\n",
		"src/Db.go":           "package lib\n\nfunc lib_Db_count(grid any) int64 { return 1 }\n\nfunc lib_Db_first(n int64) any { return Rex_Row{} }\n",
		"src/Page.rex":        "import Model.Types (Color)\n\nexport type Page = { color : Color }\n",
		"src/Model/Types.rex": "export type Color = Red | Green\n\nexport type Grid = { cells : [Int], at : (Int, Int) }\n",
		"src/Model/Store.rex": "export type Entry = Entry String\n\nexport external load : String -> [Entry]\n",
		"src/Model/Store.go":  "package lib\n\nfunc lib_Model_Store_load(name string) *RexList { return &RexList{Head: Rex_Entry_Entry{F0: name}} }\n",
		"src/Old.rex":         "export type Kind = New | Named String\n",
		"src/Help.rex":        "export type Help = Help\n",
		"src/Tools.rex":       "export type Tool = Tool\n",
		"src/Other.rex":       "export type Other = Other\n",

		"src/Model/Types.types.go": color,
		"src/Old.types.go":         tagged,
	}
	maps.Copy(files, own)
	dir, r := command(t, files, "check")
	if r.exit != 0 || !strings.Contains(r.stdout, "Go compilation passed") {
		t.Errorf("a correct library fails the check\n%s", r)
	}
	for _, name := range []string{"src/Db.types.go", "src/Model/Store.types.go", "src/rex_runtime.go", "src/Model/rex_runtime.go"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s is missing", name)
		}
	}
	for _, name := range []string{"src/Page.types.go", "src/Model/Types.types.go", "src/Old.types.go"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Errorf("there is a %s", name)
		}
	}
	for name, text := range own {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != text {
			t.Errorf("%s is changed or gone", name)
		}
	}
}

func TestLibraryWithMain(t *testing.T) {
	t.Parallel()
	library := `%s
main : [String] -> String -> String
main children footer =
    match children
        when [child|_] ->
            "<main>" ++ child ++ "</main>" ++ footer
        when [] ->
            footer

test "main" =
    assert main ["text"] "!" == "<main>text</main>!"
`
	files := map[string]string{
		"rex.toml":        "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Html.rex":    fmt.Sprintf(library, "export"),
		"src/Private.rex": fmt.Sprintf(library, ""),
		"src/Main.rex": `import Html as H
import Std:IO (println)

export
main _ =
    let _ = println (H.main ["text"] "!")
    in 0
`,
	}
	const wrong = "main must have type"
	tests := []struct {
		args   string
		exit   int
		output string
	}{
		{"--test src/Html.rex", 0, "1 passed"},
		{"check", 0, ""},
		{"--types src/Private.rex", 0, "main : [String] -> String -> String"},
		{"src/Main.rex", 0, "<main>text</main>!"},
		{"--types src/Html.rex", 1, wrong},
		{"src/Html.rex", 1, wrong},
		{"build src/Html.rex", 1, wrong},
		{"--compile --target=browser src/Html.rex", 1, wrong},
	}
	problem := ""
	for _, tt := range tests {
		if _, r := command(t, files, strings.Fields(tt.args)...); r.exit != tt.exit || !strings.Contains(r.stdout+r.stderr, tt.output) {
			problem += fmt.Sprintf("rex %s: want exit %d and %q\n%s\n", tt.args, tt.exit, tt.output, r)
		}
	}
	check(t, "commands/library-with-main", "native", problem)
}

func TestFormatKeepsMultilineStrings(t *testing.T) {
	t.Parallel()
	source := "text =\n    \"\"\"\nimport b\nimport a\n\n\n\n\ttabbed   \n\"\"\"\n"
	dir, r := command(t, map[string]string{"a.rex": source}, "fmt", "a.rex")
	if r.exit != 0 {
		t.Fatal(r)
	}
	formatted, err := os.ReadFile(filepath.Join(dir, "a.rex"))
	if err != nil {
		t.Fatal(err)
	}
	problem := ""
	if string(formatted) != source {
		problem = fmt.Sprintf("the string changed.\nbefore: %q\nafter:  %q", source, formatted)
	}
	check(t, "commands/format-keeps-multiline-strings", "native", problem)
}

// TestEditorDiagnostics opens valid files in the language server, which should
// find nothing wrong with them.
func TestEditorDiagnostics(t *testing.T) {
	tests := []struct{ id, source string }{
		{"commands/editor-file-without-imports", "x = 1\n"},
		{"commands/editor-file-that-imports-a-module", "import Names (name)\n\ngreeting = \"hi \" ++ name\n"},
		{"commands/editor-file-that-imports-a-package", "import lib:Names (name)\n\ngreeting = \"hi \" ++ name\n"},
	}
	for _, tt := range tests {
		t.Run(filepath.Base(tt.id), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			names := "export\nname : String\nname = \"Ann\"\n"
			writeFile(t, filepath.Join(dir, "app/rex.toml"), packageWithCompanions["app/rex.toml"])
			writeFile(t, filepath.Join(dir, "lib/rex.toml"), packageWithCompanions["lib/rex.toml"])
			writeFile(t, filepath.Join(dir, "app/src/Names.rex"), names)
			writeFile(t, filepath.Join(dir, "lib/src/Names.rex"), names)
			file := filepath.Join(dir, "app/src/Open.rex")
			writeFile(t, file, tt.source)

			problem := ""
			messages, err := diagnose(rexBinary(t), filepath.Join(dir, "app"), file, tt.source)
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) > 0 {
				problem = "reported on a correct file: " + strings.Join(messages, "; ")
			}
			check(t, tt.id, "native", problem)
		})
	}
}

// TestEditorErrors opens files that are not saved, or that use one with an error.
func TestEditorErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "rex.toml"), "[package]\nname = \"app\"\n")
	writeFile(t, filepath.Join(dir, "src/Names.rex"), "export\nname : Int\nname = \"Ann\"\n")
	problem := ""
	for source, want := range map[string]string{
		"import Names (name)\n": "Names.rex, line 3: ",
		"x : Int\nx = \"a\"\n":  "type annotation mismatch for 'x'",
		"x = y\n":               "unbound variable: y",
	} {
		messages, err := diagnose(rexBinary(t), dir, filepath.Join(dir, "src/New.rex"), source)
		if err != nil {
			t.Fatal(err)
		}
		if len(messages) != 1 || !strings.Contains(messages[0], want) {
			problem += fmt.Sprintf("%q: want %q, got %q\n", source, want, messages)
		}
	}
	check(t, "commands/editor-errors", "native", problem)
}

// diagnose opens one file in the language server and returns what it reports.
func diagnose(rex, dir, file, source string) ([]string, error) {
	cmd := exec.Command(rex, "lsp")
	cmd.Dir = dir
	var in strings.Builder
	send := func(message any) {
		body, _ := json.Marshal(message)
		fmt.Fprintf(&in, "Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	root := "file://" + filepath.ToSlash(dir)
	send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"rootUri": root}})
	send(map[string]any{"jsonrpc": "2.0", "method": "initialized", "params": map[string]any{}})
	send(map[string]any{"jsonrpc": "2.0", "method": "textDocument/didOpen", "params": map[string]any{
		"textDocument": map[string]any{"uri": "file://" + filepath.ToSlash(file), "languageId": "rex", "version": 1, "text": source},
	}})
	cmd.Stdin = strings.NewReader(in.String())
	timer := time.AfterFunc(30*time.Second, func() { cmd.Process.Kill() })
	defer timer.Stop()
	out, err := cmd.Output() // the server stops when its input ends
	if err != nil {
		return nil, fmt.Errorf("rex lsp: %w", err)
	}

	for _, part := range strings.Split(string(out), "Content-Length: ")[1:] {
		_, body, _ := strings.Cut(part, "\r\n\r\n")
		var message struct {
			Method string
			Params struct {
				Diagnostics []struct{ Message string }
			}
		}
		if err := json.Unmarshal([]byte(body), &message); err != nil {
			return nil, fmt.Errorf("rex lsp sent %q: %w", body, err)
		}
		if message.Method != "textDocument/publishDiagnostics" {
			continue
		}
		var messages []string
		for _, d := range message.Params.Diagnostics {
			messages = append(messages, d.Message)
		}
		return messages, nil
	}
	return nil, errors.New("rex lsp sent no diagnostics")
}
