package codegen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/compile"
)

// compileJSCode compiles a program of one file to a single JavaScript file.
func compileJSCode(t *testing.T, code string) string {
	t.Helper()
	return jsCodeOf(t, compileCode(t, "browser", code))
}

func jsCodeOf(t *testing.T, r *compile.Result) string {
	t.Helper()
	files, err := r.JavaScript("global:Rex")
	if err != nil {
		t.Fatal(err)
	}
	return files["Main.mjs"]
}

// runJS compiles Rex source to JS and runs it with Node.js, returning the exit code and what it printed.
func runJS(t *testing.T, code string) (int, string) {
	t.Helper()
	return runNode(t, compileCode(t, "browser", code))
}

func runNode(t *testing.T, r *compile.Result) (int, string) {
	t.Helper()
	dir := t.TempDir()
	if err := r.BuildJavaScript(dir, "esm"); err != nil {
		t.Fatal(err)
	}
	return runProgram(t, "node", filepath.Join(dir, "Main.mjs"))
}

func runJSSource(t *testing.T, js string) (int, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "main.js")
	if err := os.WriteFile(file, []byte(js), 0644); err != nil {
		t.Fatal(err)
	}
	return runProgram(t, "node", file)
}

// An Int can be -0 in JavaScript, and no host function may see that in a Float that is made
// of it. conformance/cases/numbers/zero-without-a-sign.rex has the other ways.
func TestJSIntLosesItsSign(t *testing.T) {
	_, out := runJS(t, `import Std:IO (println)
import Std:Js (jsFromInt, jsToFloat)
import Std:Result (withDefault)

main _ =
    let
        zero = 0
        _ = println (show (withDefault 1.0 (jsToFloat (jsFromInt (-zero)))))
    in 0
`)
	if out != "0.0\n" {
		t.Errorf("got %q", out)
	}
}

// ---------------------------------------------------------------------------
// Step 1: Scaffold + Hello World
// ---------------------------------------------------------------------------

func TestJSMainZero(t *testing.T) {
	code, _ := runJS(t, "main _ = 0\n")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}
}

func TestJSMainNonZero(t *testing.T) {
	code, _ := runJS(t, "main _ = 42\n")
	if code != 42 {
		t.Errorf("expected exit 42, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// Step 2: Primitives + Arithmetic
// ---------------------------------------------------------------------------

func TestJSArithmetic(t *testing.T) {
	code, _ := runJS(t, "main _ = 1 + 2 + 3\n")
	if code != 6 {
		t.Errorf("expected 6, got %d", code)
	}
}

func TestJSSubtract(t *testing.T) {
	code, _ := runJS(t, "main _ = 10 - 3\n")
	if code != 7 {
		t.Errorf("expected 7, got %d", code)
	}
}

func TestJSMultiply(t *testing.T) {
	code, _ := runJS(t, "main _ = 6 * 7\n")
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSDivide(t *testing.T) {
	code, _ := runJS(t, "main _ = 100 / 10\n")
	if code != 10 {
		t.Errorf("expected 10, got %d", code)
	}
}

func TestJSModulo(t *testing.T) {
	code, _ := runJS(t, "main _ = 17 % 5\n")
	if code != 2 {
		t.Errorf("expected 2, got %d", code)
	}
}

func TestJSLetBinding(t *testing.T) {
	code, _ := runJS(t, `
main _ =
    let x = 10
    in let y = 20
    in x + y
`)
	if code != 30 {
		t.Errorf("expected 30, got %d", code)
	}
}

func TestJSIfThenElse(t *testing.T) {
	code, _ := runJS(t, `
main _ =
    if 1 == 1 then
        10
    else
        20
`)
	if code != 10 {
		t.Errorf("expected 10, got %d", code)
	}
}

func TestJSPrintln(t *testing.T) {
	code, stdout := runJS(t, `
import Std:IO (println)

main _ =
    let _ = println "hello world"
    in 0
`)
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}
	if stdout != "hello world\n" {
		t.Errorf("expected 'hello world\\n', got %q", stdout)
	}
}

func TestJSComparisons(t *testing.T) {
	code, _ := runJS(t, `
main _ =
    if 5 > 3 then
        if 2 < 4 then
            if 3 >= 3 then
                if 3 <= 3 then
                    1
                else 0
            else 0
        else 0
    else 0
`)
	if code != 1 {
		t.Errorf("expected 1, got %d", code)
	}
}

func TestJSLogicalOps(t *testing.T) {
	code, _ := runJS(t, `
main _ =
    if true && true then
        if not (true && false) then
            if true || false then
                1
            else 0
        else 0
    else 0
`)
	if code != 1 {
		t.Errorf("expected 1, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// Step 3: Functions + Closures
// ---------------------------------------------------------------------------

func TestJSSimpleFunction(t *testing.T) {
	code, _ := runJS(t, `
add x y = x + y

main _ = add 20 22
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSRecursiveFunction(t *testing.T) {
	code, _ := runJS(t, `
factorial n =
    if n == 0 then
        1
    else
        n * factorial (n - 1)

main _ = factorial 5
`)
	if code != 120 {
		t.Errorf("expected 120, got %d", code)
	}
}

func TestJSHigherOrderFunction(t *testing.T) {
	code, _ := runJS(t, `
apply f x = f x

double x = x * 2

main _ = apply double 21
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSLambda(t *testing.T) {
	code, _ := runJS(t, `
apply f x = f x

main _ = apply (\x -> x + 1) 41
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// Step 4: ADTs + Pattern Matching
// ---------------------------------------------------------------------------

func TestJSADTSimple(t *testing.T) {
	code, _ := runJS(t, `
type Color = Red | Green | Blue

toInt c =
    match c
        when Red -> 1
        when Green -> 2
        when Blue -> 3

main _ = toInt Green
`)
	if code != 2 {
		t.Errorf("expected 2, got %d", code)
	}
}

func TestJSADTWithFields(t *testing.T) {
	code, _ := runJS(t, `
type Shape = Circle Int | Rect Int Int

area s =
    match s
        when Circle r -> r * r
        when Rect w h -> w * h

main _ = area (Rect 6 7)
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSMaybe(t *testing.T) {
	code, _ := runJS(t, `
type Maybe a = Nothing | Just a

withDefault d m =
    match m
        when Nothing -> d
        when Just x -> x

main _ = withDefault 0 (Just 42)
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// Step 5: Strings, Lists, Tuples
// ---------------------------------------------------------------------------

func TestJSListLength(t *testing.T) {
	code, _ := runJS(t, `
length lst =
    match lst
        when [] -> 0
        when [_|t] -> 1 + length t

main _ = length [10, 20, 30]
`)
	if code != 3 {
		t.Errorf("expected 3, got %d", code)
	}
}

func TestJSTuple(t *testing.T) {
	code, _ := runJS(t, `
fst pair =
    match pair
        when (a, _) -> a

main _ = fst (42, 0)
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSStringPrint(t *testing.T) {
	_, stdout := runJS(t, `
import Std:IO (println)

main _ =
    let _ = println "hello"
    in 0
`)
	if stdout != "hello\n" {
		t.Errorf("expected 'hello\\n', got %q", stdout)
	}
}

// ---------------------------------------------------------------------------
// Step 6: Records
// ---------------------------------------------------------------------------

func TestJSRecord(t *testing.T) {
	code, _ := runJS(t, `
type Point = { x : Int, y : Int }

main _ =
    let p = Point { x = 10, y = 32 }
    in p.x + p.y
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// Step 7: Tail Call Optimization
// ---------------------------------------------------------------------------

func TestJSTailRecursion(t *testing.T) {
	code, _ := runJS(t, `
sum acc n =
    if n == 0 then
        acc
    else
        sum (acc + n) (n - 1)

main _ = sum 0 100
`)
	// 100 * 101 / 2 = 5050, but exit codes are mod 256
	if code != 5050%256 {
		t.Errorf("expected %d, got %d", 5050%256, code)
	}
}

// ---------------------------------------------------------------------------
// Step 8: Traits
// ---------------------------------------------------------------------------

func TestJSNestedMatch(t *testing.T) {
	code, _ := runJS(t, `
type Op = Add | Sub

eval op a b =
    match op
        when Add -> a + b
        when Sub -> a - b

main _ = eval Add 20 22
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSWildcardMatch(t *testing.T) {
	code, _ := runJS(t, `
type Color = Red | Green | Blue

isRed c =
    match c
        when Red -> 1
        when _ -> 0

main _ = isRed Red
`)
	if code != 1 {
		t.Errorf("expected 1, got %d", code)
	}
}

func TestJSStringConcat(t *testing.T) {
	_, stdout := runJS(t, `
import Std:IO (println)

main _ =
    let _ = println ("hello" ++ " " ++ "world")
    in 0
`)
	if stdout != "hello world\n" {
		t.Errorf("expected 'hello world\\n', got %q", stdout)
	}
}

func TestJSListMap(t *testing.T) {
	code, _ := runJS(t, `
length lst =
    match lst
        when [] -> 0
        when [_|t] -> 1 + length t

myMap f lst =
    match lst
        when [] -> []
        when [h|t] -> f h :: myMap f t

main _ = length (myMap (\x -> x + 1) [1, 2, 3])
`)
	if code != 3 {
		t.Errorf("expected 3, got %d", code)
	}
}

func TestJSTraitDispatch(t *testing.T) {
	_, stdout := runJS(t, `
import Std:IO (println)

trait MyShow a where
    myShow : a -> String

impl MyShow Int where
    myShow _ = "an int"

impl MyShow String where
    myShow _ = "a string"

main _ =
    let _ = println (myShow 42)
    in let _ = println (myShow "hello")
    in 0
`)
	if stdout != "an int\na string\n" {
		t.Errorf("expected 'an int\\na string\\n', got %q", stdout)
	}
}

// ---------------------------------------------------------------------------
// Step 9: Stdlib
// ---------------------------------------------------------------------------

func TestJSStdlibMaybe(t *testing.T) {
	code, _ := runJS(t, `
import Std:Maybe (Just, Nothing)

withDefault d m =
    match m
        when Nothing -> d
        when Just x -> x

main _ = withDefault 0 (Just 42)
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSStdlibList(t *testing.T) {
	code, _ := runJS(t, `
import Std:List (length, map)

main _ = length (map (\x -> x + 1) [1, 2, 3, 4, 5])
`)
	if code != 5 {
		t.Errorf("expected 5, got %d", code)
	}
}

func TestJSStdlibListFilter(t *testing.T) {
	code, _ := runJS(t, `
import Std:List (length, filter)

main _ = length (filter (\x -> x > 3) [1, 2, 3, 4, 5])
`)
	if code != 2 {
		t.Errorf("expected 2, got %d", code)
	}
}

func TestJSStdlibListFoldl(t *testing.T) {
	code, _ := runJS(t, `
import Std:List (foldl)

main _ = foldl (\acc x -> acc + x) 0 [1, 2, 3, 4, 5]
`)
	if code != 15 {
		t.Errorf("expected 15, got %d", code)
	}
}

func TestJSStdlibMultipleImports(t *testing.T) {
	_, stdout := runJS(t, `
import Std:IO (println)
import Std:List (map, foldl)

sum lst = foldl (\acc x -> acc + x) 0 lst

main _ =
    let result = sum (map (\x -> x * 2) [1, 2, 3])
    in let _ = println result
    in 0
`)
	if stdout != "12\n" {
		t.Errorf("expected '12\\n', got %q", stdout)
	}
}

// ---------------------------------------------------------------------------
// Step 10: Actors
// ---------------------------------------------------------------------------

func TestJSSpawnSendReceive(t *testing.T) {
	_, stdout := runJS(t, `
import Std:IO (println)
import Std:Process (spawn, send, receive, call)

main _ =
    let pid = spawn \me ->
        let msg = receive me
        in match msg
            when (replyTo, payload) ->
                send replyTo payload
    in let reply = call pid (\replyTo -> (replyTo, "hello from actor"))
    in let _ = println reply
    in 0
`)
	if stdout != "hello from actor\n" {
		t.Errorf("expected 'hello from actor\\n', got %q", stdout)
	}
}

func TestJSCall(t *testing.T) {
	code, _ := runJS(t, `
import Std:Process (spawn, send, receive, call)

main _ =
    let actor = spawn \me ->
        let msg = receive me
        in match msg
            when (replyTo, n) ->
                send replyTo (n + 1)
    in call actor (\replyTo -> (replyTo, 41))
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestJSActorLoop(t *testing.T) {
	_, stdout := runJS(t, `
import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)
import Std:String (toString)

type Msg = Inc | Get (Pid Int) | Stop

counter =
    spawn \me ->
        let rec loop n =
            match receive me
                when Inc ->
                    loop (n + 1)
                when Get replyTo ->
                    let _ = send replyTo n
                    in loop n
                when Stop ->
                    ()
        in
        loop 0

_ = send counter Inc
_ = send counter Inc
_ = send counter Inc
n = call counter Get

main _ =
    let _ = n |> toString |> println
    in 0
`)
	if stdout != "3\n" {
		t.Errorf("expected '3\\n', got %q", stdout)
	}
}

func TestJSLetRec(t *testing.T) {
	code, _ := runJS(t, `
main _ =
    let rec countdown n =
        if n == 0 then
            0
        else
            countdown (n - 1)
    in countdown 10
`)
	if code != 0 {
		t.Errorf("expected 0, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// Browser HTML output
// ---------------------------------------------------------------------------

func TestJSBrowserHTMLOutput(t *testing.T) {
	html := codegen.EmitBrowserHTML("counter.js")
	if !strings.Contains(html, `<script type="module" src="counter.js">`) {
		t.Error("HTML should include script type=module tag for counter.js")
	}
	if !strings.Contains(html, `<div id="app">`) {
		t.Error("HTML should include app div")
	}
}

// In Node.js a program ends when main returns, with its exit code. A page stays, also one that a test makes up.
func TestJSEnd(t *testing.T) {
	src := compileJSCode(t, "export\nmain _ = 3\n")
	if code, _ := runJSSource(t, "setInterval(() => {}, 1000);\n"+src); code != 3 {
		t.Errorf("exit code %d, although main returns 3", code)
	}
	page := "globalThis.document = {};\nsetTimeout(() => console.log(\"still here\"), 1);\n" + src
	if code, out := runJSSource(t, page); code != 0 || out != "still here\n" {
		t.Errorf("exit code %d, output %q", code, out)
	}
}

func TestJSRecordUpdateMultipleTypes(t *testing.T) {
	code, _ := runJS(t, `
type Point = { x : Int, y : Int }
type Size = { w : Int, h : Int }

export main _ =
    let
        p = Point { x = 1, y = 2 }
        s = Size { w = 10, h = 20 }
        p2 = { p | x = 99 }
        s2 = { s | h = 50 }
    in
    if p2.x == 99 && s2.h == 50 then 0 else 1
`)
	if code != 0 {
		t.Errorf("expected 0, got %d", code)
	}
}

func TestJSNestedRecordUpdate(t *testing.T) {
	code, _ := runJS(t, `
type Address = { city : String, zip : String }
type Person = { name : String, addr : Address }

export main _ =
    let
        p = Person { name = "Alice", addr = Address { city = "NYC", zip = "10001" } }
        p2 = { p | addr.city = "LA" }
    in
    if p2.addr.city == "LA" && p2.addr.zip == "10001" && p2.name == "Alice" then 0 else 1
`)
	if code != 0 {
		t.Errorf("expected 0, got %d", code)
	}
}

// Comparing values makes many LT, and lists many Nothing. One object for each constructor without
// arguments is enough, since nothing tells two of them apart.
func TestJSMakesConstructorsWithoutArgumentsOnce(t *testing.T) {
	const code = `import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)

type Color = Red | Green | Mixed Color Color

type T = Nothing2 | Mixed2

first = Red

color n = if n < 0 then Red else if n == 0 then Green else Mixed Red Green

smaller x y = compare x y == LT || compare x y == LT

export
main _ =
    let
        _ = println "${[first, color 0, color 1]} ${smaller Nothing (Just 1)} ${Red == first} ${Nothing2} ${[Nothing, Nothing]}"
    in 0
`
	js := compileJSCode(t, code)
	for _, name := range []string{"Red", "Green", "Nothing", "Nothing2", "LT"} {
		if n := strings.Count(js, fmt.Sprintf(`{$tag: %q}`, name)); n != 1 {
			t.Errorf("%s is made in %d places", name, n)
		}
	}
	if strings.Contains(js, `{$tag: "Mixed2"}`) {
		t.Error("a constructor that nothing uses is there")
	}
	if _, out := runJS(t, code); out != "[Red, Green, Mixed Red Green] true true Nothing2 [Nothing, Nothing]\n" {
		t.Errorf("got %q", out)
	}
}

// A program with a todo only runs while it is being written, and then it says what is missing.
func TestJSTodoAndError(t *testing.T) {
	for code, want := range map[string]string{
		`main _ = todo "the rest"`:    "TODO: the rest (line 1)",
		`main _ = error "no such id"`: "error: no such id (line 1)",
	} {
		if exit, out := runJS(t, code+"\n"); exit != 1 || out != want+"\n" {
			t.Errorf("%s: want %q, got exit code %d and %s", code, want, exit, out)
		}
	}
}
