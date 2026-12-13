package codegen_test

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/programtest"
)

// compileCode checks a program of one file.
func compileCode(t *testing.T, target, code string) *compile.Result {
	t.Helper()
	r, err := compile.Check(compile.Options{
		Path:     programtest.Path("Main"),
		Target:   target,
		For:      compile.Program,
		Contents: programtest.Contents(map[string]string{"Main": code}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// runGo compiles Rex source to Go, builds, and runs it, returning the exit code and stdout.
func runGo(t *testing.T, code string) (int, string) {
	t.Helper()
	return runNative(t, compileCode(t, "native", code))
}

func runNative(t *testing.T, r *compile.Result) (int, string) {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "program")
	if err := r.BuildGoIn(dir, binary); err != nil {
		t.Fatal(err)
	}
	return runProgram(t, binary)
}

// runProgram returns the exit code of a program and what it prints. One that does not end,
// such as a loop that the compiler got wrong, is stopped.
func runProgram(t *testing.T, program string, args ...string) (int, string) {
	t.Helper()
	const limit = time.Minute
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("the program was still running after %v. It printed\n%.2000s", limit, out)
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode(), string(out)
	} else if err != nil {
		t.Fatalf("run failed: %v\n%s", err, out)
	}
	return 0, string(out)
}

// ---------------------------------------------------------------------------
// Step 1: Scaffold + Hello World
// ---------------------------------------------------------------------------

func TestGoMainZero(t *testing.T) {
	code, _ := runGo(t, "main _ = 0\n")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}
}

func TestGoMainNonZero(t *testing.T) {
	code, _ := runGo(t, "main _ = 42\n")
	if code != 42 {
		t.Errorf("expected exit 42, got %d", code)
	}
}

// ---------------------------------------------------------------------------
// Step 2: Primitives + Arithmetic
// ---------------------------------------------------------------------------

func TestGoArithmetic(t *testing.T) {
	code, _ := runGo(t, "main _ = 1 + 2 + 3\n")
	if code != 6 {
		t.Errorf("expected 6, got %d", code)
	}
}

func TestGoSubtract(t *testing.T) {
	code, _ := runGo(t, "main _ = 10 - 3\n")
	if code != 7 {
		t.Errorf("expected 7, got %d", code)
	}
}

func TestGoMultiply(t *testing.T) {
	code, _ := runGo(t, "main _ = 6 * 7\n")
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestGoDivide(t *testing.T) {
	code, _ := runGo(t, "main _ = 100 / 10\n")
	if code != 10 {
		t.Errorf("expected 10, got %d", code)
	}
}

func TestGoModulo(t *testing.T) {
	code, _ := runGo(t, "main _ = 17 % 5\n")
	if code != 2 {
		t.Errorf("expected 2, got %d", code)
	}
}

func TestGoLetBinding(t *testing.T) {
	code, _ := runGo(t, `
main _ =
    let x = 10
    in let y = 20
    in x + y
`)
	if code != 30 {
		t.Errorf("expected 30, got %d", code)
	}
}

func TestGoIfThenElse(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoPrintln(t *testing.T) {
	code, stdout := runGo(t, `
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

func TestGoComparisons(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoLogicalOps(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoSimpleFunction(t *testing.T) {
	code, _ := runGo(t, `
add x y = x + y

main _ = add 20 22
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestGoRecursiveFunction(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoHigherOrderFunction(t *testing.T) {
	code, _ := runGo(t, `
apply f x = f x

double x = x * 2

main _ = apply double 21
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestGoLambda(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoADTSimple(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoADTWithFields(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoMaybe(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoListLength(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoTuple(t *testing.T) {
	code, _ := runGo(t, `
fst pair =
    match pair
        when (a, _) -> a

main _ = fst (42, 0)
`)
	if code != 42 {
		t.Errorf("expected 42, got %d", code)
	}
}

func TestGoStringPrint(t *testing.T) {
	_, stdout := runGo(t, `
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

func TestGoRecord(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoTailRecursion(t *testing.T) {
	// This would stack overflow without TCO (or at least a large stack)
	// For now, just test that basic recursion works
	code, _ := runGo(t, `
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

func TestGoNestedMatch(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoWildcardMatch(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoStringConcat(t *testing.T) {
	_, stdout := runGo(t, `
import Std:IO (println)

main _ =
    let _ = println ("hello" ++ " " ++ "world")
    in 0
`)
	if stdout != "hello world\n" {
		t.Errorf("expected 'hello world\\n', got %q", stdout)
	}
}

func TestGoListMap(t *testing.T) {
	code, _ := runGo(t, `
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

// ---------------------------------------------------------------------------
// Step 8: Traits
// ---------------------------------------------------------------------------

func TestGoTraitDispatch(t *testing.T) {
	_, stdout := runGo(t, `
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

func TestGoStdlibMaybe(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoStdlibList(t *testing.T) {
	code, _ := runGo(t, `
import Std:List (length, map)

main _ = length (map (\x -> x + 1) [1, 2, 3, 4, 5])
`)
	if code != 5 {
		t.Errorf("expected 5, got %d", code)
	}
}

func TestGoStdlibListFilter(t *testing.T) {
	code, _ := runGo(t, `
import Std:List (length, filter)

main _ = length (filter (\x -> x > 3) [1, 2, 3, 4, 5])
`)
	if code != 2 {
		t.Errorf("expected 2, got %d", code)
	}
}

func TestGoStdlibListFoldl(t *testing.T) {
	code, _ := runGo(t, `
import Std:List (foldl)

main _ = foldl (\acc x -> acc + x) 0 [1, 2, 3, 4, 5]
`)
	if code != 15 {
		t.Errorf("expected 15, got %d", code)
	}
}

func TestGoStdlibMultipleImports(t *testing.T) {
	_, stdout := runGo(t, `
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

func TestGoSpawnSendReceive(t *testing.T) {
	_, stdout := runGo(t, `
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

func TestGoCall(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoLetRec(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoRecordUpdateMultipleTypes(t *testing.T) {
	code, _ := runGo(t, `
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

func TestGoNestedRecordUpdate(t *testing.T) {
	code, _ := runGo(t, `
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

// A long list is made of an array. Written as cells in each other, Go takes quadratic time to
// compile it, which shows in no result. conformance/cases/data/long-list-literal.rex has one
// that is too long for Node.js.
func TestLongListsAreMadeOfAnArray(t *testing.T) {
	for length, want := range map[int]bool{32: false, 33: true} {
		r := compileCode(t, "native", fmt.Sprintf("xs = [%s1]\n\nmain _ = match xs\n    when [x|_] -> x\n    when [] -> 0\n", strings.Repeat("1, ", length-1)))
		files, err := r.Go()
		if err != nil {
			t.Fatal(err)
		}
		if is := strings.Contains(files["main.go"], "rexListOf(rexData1)") && strings.Contains(files["main.go"], "\nvar rexData1 = []any{int64(1), "); is != want {
			t.Errorf("%d elements: made of an array is %v", length, is)
		}
	}
}
