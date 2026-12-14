package conformance

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// hostFiles is a project with a companion file in which things go wrong.
var hostFiles = map[string]string{
	"rex.toml": "[package]\nname = \"app\"\n",
	"src/Host.rex": `import Std:Maybe (Maybe)

export external crash : Int -> Int

export external refuse : Int -> Int

export external apply : (Int -> Int) -> Int -> Int

export external pair : Int -> Maybe (Int, Int)

export external list : Int -> (Int, Int)
`,
	"src/Host.go": `package app

func app_Host_crash(n int64) int64 { return []int64{1}[n] }

func app_Host_refuse(n int64) int64 { panic(rex_fail("refused")) }

func app_Host_apply(f any, n int64) int64 { return rex__apply(f, n).(int64) }

func app_Host_pair(n int64) *any { return nil }

func app_Host_list(n int64) any { return n }
`,
	"src/Host.mjs": `import { fail } from "./rex_prelude.mjs";

export function crash(n) { return n.no.such; }
export function refuse(n) { fail("refused"); }
export function apply(f, n) { return f(n); }
export function pair(n) { return null; }
export function list(n) { return n; }
`,
}

// hostProgram returns a project that runs an expression after it has printed start.
func hostProgram(imports, expression string) map[string]string {
	files := map[string]string{"src/Main.rex": fmt.Sprintf(`import Std:IO (println)
%s

depth : Int -> Int
depth n = if n == 0 then 0 else 1 + depth (n - 1)

export
main _ =
    let
        _ = println "start"
        _ = println "${%s}"
    in 0
`, imports, expression)}
	for name, text := range hostFiles {
		files[name] = text
	}
	return files
}

// TestFailures has the failures that no case can show, because they need a companion file or are different on
// the two targets.
func TestFailures(t *testing.T) {
	tests := []struct {
		id, imports, expression string
		native, browser         string   // the first line on stderr
		trace                   []string // what comes after it has to contain these, for each target. nil if nothing comes
	}{
		{id: "failure-in-a-companion-file", imports: "import Host (refuse)", expression: "refuse 5",
			native: "error: refused", browser: "error: refused"},
		{id: "failure-through-a-companion-file", imports: "import Host (apply)", expression: `apply (\n -> 1 / n) 0`,
			native: "error: division by zero", browser: "error: division by zero"},
		{id: "crash-in-a-companion-file", imports: "import Host (crash)", expression: "crash 5",
			native: "runtime error: index out of range [5] with length 1", browser: "TypeError: Cannot read properties of undefined (reading 'such')",
			trace: []string{"app_Host_crash", "Host.mjs"}},
		{id: "crash-in-an-actor", imports: "import Host (crash)\nimport Std:Process (spawn, send, receive, call)", expression: `call (spawn \me -> send (receive me) (crash 5)) (\reply -> reply)`,
			native: "in an actor: runtime error: index out of range [5] with length 1", browser: "in an actor: TypeError: Cannot read properties of undefined (reading 'such')",
			trace: []string{"app_Host_crash", "Host.mjs"}},
		{id: "crash-goes-through-try", imports: "import Host (crash)\nimport Std:Result (try)", expression: `try (\_ -> crash 5)`,
			native: "runtime error: index out of range [5] with length 1", browser: "TypeError: Cannot read properties of undefined (reading 'such')",
			trace: []string{"app_Host_crash", "Host.mjs"}},
		// JavaScript has no types to compare
		{id: "value-of-a-wrong-type", imports: "import Host (list)", expression: "list 5",
			native: "what Go has for the external Host.list is a value of the Go type int64, and not main.Tuple2",
			trace:  []string{"goroutine", ""}},
		// In Go it takes far longer, and nothing can catch it
		{id: "recursion-that-is-too-deep", expression: "depth 10000000", browser: "error: the recursion is too deep"},
	}
	for _, tt := range tests {
		for i, target := range targets {
			want := []string{tt.native, tt.browser}[i]
			if want == "" {
				continue
			}
			t.Run(tt.id+"/"+target, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				for name, text := range hostProgram(tt.imports, tt.expression) {
					writeFile(t, filepath.Join(dir, name), text)
				}
				compiled, program := compile(t, dir, target, "src/Main.rex")
				if compiled.exit != 0 {
					t.Fatal(compiled)
				}
				r := run(t, dir, runTimeout, program[0], program[1:]...)
				first, rest, _ := strings.Cut(r.stderr, "\n")
				if r.exit != 1 || r.stdout != "start\n" || first != want {
					t.Errorf("want exit code 1 and %q: %s", want, r)
				}
				if tt.trace == nil && rest != "" || tt.trace != nil && !strings.Contains(rest, tt.trace[i]) {
					t.Errorf("want %q after the first line: %s", tt.trace, r)
				}
			})
		}
	}
}

// TestExternalConstantOfAWrongType checks that such a constant ends a program like any other that fails.
func TestExternalConstantOfAWrongType(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"src/Size.rex": "export external size : (Int, Int)\n\nexport external count : Int\n",
		"src/Size.go":  "package main\n\nvar Size_size any = Tuple3{}\n\nvar Size_count int64 = 5\n",
		"src/Main.rex": "import Size (size, count)\n\nexport\nmain _ =\n    match size\n        when (a, b) ->\n            a + b + count\n",
	}
	_, r := command(t, files, "src/Main.rex")
	first, _, _ := strings.Cut(r.stderr, "\n")
	if want := "what Go has for the external Size.size is a value of the Go type main.Tuple3, and not main.Tuple2"; r.exit != 1 || first != want {
		t.Errorf("want %q: %s", want, r)
	}
}

// TestFailureOfACallback checks that a failure is never a value: if the program calls JavaScript, and that calls a function of the
// program before it returns, then what ends this function goes through to the program.
func TestFailureOfACallback(t *testing.T) {
	const callNow = "error: two is not allowed\n"
	for _, tt := range []struct{ name, expression, stdout, stderr string }{
		{"jsCall", `jsCall "map" [jsCallback small] array`, "", callNow},
		{"jsNew", `jsNew "Caller" [jsCallback small]`, "", callNow},
		{"jsSet", `jsSet "calls" page (jsCallback small)`, "", callNow},
		{"jsGet", `let _ = jsSet "kept" page (jsCallback small) in jsGet "called" page`, "", callNow},
		{"a companion file", `let _ = calls (jsCallback small) in Ok jsNull`, "", callNow},
		{"a callback in a callback", `jsCall "map" [jsCallback (\_ -> jsCall "map" [jsCallback small] array |> orFail)] array`, "", callNow},
		{"in an actor", `call (spawn \me -> let _ = jsCall "map" [jsCallback small] array in send (receive me) (Ok jsNull)) (\reply -> reply)`, "",
			"in an actor: " + callNow + "error: call got no answer, because the actor has ended\n"},
		{"too deep", `jsCall "map" [jsCallback (\_ -> depth 10000000)] array`, "", "error: the recursion is too deep\n"},
		{"try", `let _ = println "${try (\_ -> let _ = jsCall "map" [jsCallback (\_ -> 1 / zero)] array in 1)}" in Ok jsNull`, "Err DivisionByZero\nok\n", ""},
		// What JavaScript throws itself is an Err, also after a callback
		{"an exception", `jsCall "map" [jsNull] array`, "object null is not a function\n", ""},
		{"an exception after a callback", `jsNew "Breaks" [jsCallback (\_ -> 1)]`, "broken\n", ""},
		{"no failure", `jsCall "map" [jsCallback (\_ -> 1)] array`, "ok\n", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, text := range map[string]string{
				"rex.toml":     "[package]\nname = \"app\"\n",
				"src/Host.rex": "import Std:Js (JsRef)\n\nexport external calls : JsRef -> Int\n\nexport external load : () -> ()\n",
				"src/Host.mjs": `globalThis.page = { set calls(f) { f(2); }, get called() { return this.kept(2); } };
globalThis.Caller = class { constructor(f) { f(2); } };
globalThis.Breaks = class { constructor(f) { f(2); throw new Error("broken"); } };
export function calls(f) { f(2); return 1; }
export function load() {}
`,
				"src/Main.rex": `import Std:IO (println)
import Std:Js (JsRef, jsGlobal, jsGet, jsSet, jsCall, jsNew, jsCallback, jsNull, jsFromInt, jsToInt)
import Std:Process (spawn, send, receive, call)
import Std:Result (Result, Ok, Err, try)
import Host (calls, load)

zero = 0

small : JsRef -> Int
small x =
    if jsToInt x == Ok 2 then
        error "two is not allowed"
    else
        1

depth : Int -> Int
depth n = if n == 0 then 0 else 1 + depth (n - 1)

orFail r =
    match r
        when Ok x ->
            x
        when Err e ->
            error "it was an Err: ${e}"

array = jsNew "Array" [jsFromInt 1, jsFromInt 2] |> orFail

page = jsGlobal "page" |> orFail

export
main _ =
    let
        _ = load ()
        result = ` + tt.expression + `
        _ = match result
            when Ok _ ->
                println "ok"
            when Err e ->
                println e
    in 0
`,
			} {
				writeFile(t, filepath.Join(dir, name), text)
			}
			compiled, program := compile(t, dir, "browser", "src/Main.rex")
			if compiled.exit != 0 {
				t.Fatal(compiled)
			}
			r := run(t, dir, runTimeout, program[0], program[1:]...)
			exit := 0
			if tt.stdout == "" {
				exit = 1
			}
			if r.exit != exit || r.stdout != tt.stdout || r.stderr != tt.stderr {
				t.Errorf("want %q, %q: %s", tt.stdout, tt.stderr, r)
			}
		})
	}
}

// TestExternalConstants checks that external constants have their values before anything of the program uses them: other constants,
// also in other modules and in long lists, which can be data of the Go program, methods without arguments, and what runs
// when the program starts. The companion file can work them out when Go starts it.
func TestExternalConstants(t *testing.T) {
	files := map[string]string{
		"rex.toml": "[package]\nname = \"app\"\n",
		"src/Host.rex": `export type Mode = Fast Int | Slow

export external size : Int

export external name : String

export external pair : (Int, Int)

export external mode : Mode

export external things : [Int]

export external ratio : Float

export
doubled = size * 2
`,
		"src/Host.go": `package app

var app_Host_size = int64(len(app_Host_name)) + 2

var app_Host_name = "size"

var app_Host_pair any = Tuple2{F0: app_Host_size, F1: int64(7)}

var app_Host_mode any

var app_Host_things *RexList

var app_Host_ratio float64

func init() {
	app_Host_mode, app_Host_ratio = Rex_Mode_Fast{F0: int64(3)}, 1.5
	app_Host_things = &RexList{Head: int64(1), Tail: &RexList{Head: int64(2)}}
}
`,
		"src/Host.mjs": `export const name = "size";
export const size = name.length + 2;
export const pair = [size, 7];
export const mode = { $tag: "Fast", _0: 3 };
export const things = { $tag: "Cons", head: 1, tail: { $tag: "Cons", head: 2, tail: null } };
export const ratio = 1.5;
`,
		"src/Middle.rex": `import Host (size, name, pair, mode, things, doubled, ratio)

export trait Sized a where
    least : a

impl Sized Int where
    least = size

export
long = [size, ` + strings.Repeat("0, ", 40) + `doubled]

export
names = [name, ` + strings.Repeat(`"", `, 40) + `name]

export
all = (pair, mode, things, ratio * 2.0)
`,
		"src/Main.rex": `import Std:IO (println)
import Std:List (sum, head, last)
import Host (size, doubled)
import Middle (Sized, least, long, names, all)

_ = println "starts with ${size} ${doubled}"

seen = sum long + least

test "constants" =
    assert (seen == 24 && doubled == 12)

export
main _ =
    let _ = println "${seen} ${head names} ${last names} ${all}"
    in 0
`,
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			dir, r := command(t, files, "--test", "--target="+target, "src/Main.rex")
			if r.exit != 0 || r.stdout != "starts with 6 12\n1 passed, 0 failed\n" {
				t.Error(r)
			}
			compiled, program := compile(t, dir, target, "src/Main.rex")
			if compiled.exit != 0 {
				t.Fatal(compiled)
			}
			r = run(t, dir, runTimeout, program[0], program[1:]...)
			if r.exit != 0 || r.stdout != "starts with 6 12\n24 Just size Just size ((6, 7), Fast 3, [1, 2], 3.0)\n" {
				t.Error(r)
			}
		})
	}
}

// TestFailuresInTests checks that what fails in a test ends that one, and that the others run.
func TestFailuresInTests(t *testing.T) {
	const code = `import Std:Result (try)
import Host (crash, refuse)

half : Int -> Int
half n = 10 / n

test "divides" =
    assert (half 0 == 1)

test "passes" =
    assert (half 2 == 5)

test "refuses" =
    assert (refuse 1 == 5)

test "crashes" =
    assert (crash 5 == 5)

test "passes too" =
    assert (half 5 == 2)
`
	files := map[string]string{"src/Main.rex": code}
	for name, text := range hostFiles {
		files[name] = text
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			crash, trace := "runtime error: index out of range [5] with length 1", "app_Host_crash"
			if target == "browser" {
				crash, trace = "TypeError: Cannot read properties of undefined (reading 'such')", "Host.mjs"
			}
			_, r := command(t, files, "--test", "--target="+target, "src/Main.rex")
			lines := strings.Split(r.stderr, "\n")
			want := []string{"FAIL: divides — error: division by zero", "FAIL: refuses — error: refused", "FAIL: crashes — " + crash}
			if r.exit != 1 || r.stdout != "2 passed, 3 failed\n" || len(lines) < 4 || !slices.Equal(lines[:3], want) || !strings.Contains(r.stderr, trace) {
				t.Errorf("want %q: %s", want, r)
			}
		})
	}
	for _, target := range targets {
		t.Run("constant/"+target, func(t *testing.T) {
			t.Parallel()
			code := "started = 1 / 0\n\ntest \"one\" =\n    assert (started == 1)\n\ntest \"two\" =\n    assert true\n"
			_, r := command(t, map[string]string{"a.rex": code}, "--test", "--target="+target, "a.rex")
			if r.exit != 1 || r.stdout != "" || r.stderr != "FAIL: the tests did not start — error: division by zero\n" {
				t.Error(r)
			}
		})
	}
}

// TestActorsInTests checks tests that wait for actors, and what is left of them for the next one.
func TestActorsInTests(t *testing.T) {
	const code = `import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall)
import Std:Result (Ok, Err)

-- answers after a while
late = spawn \me ->
    let rec loop n =
        let
            reply = receive me
            _ = call idle soon
            _ = send reply n
        in loop (n + 1)
    in loop 1

soon mine =
    let _ = spawn \me ->
        let _ = receiveTimeout me 5
        in send mine ()
    in ()

-- never answers
idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

first = call late (\reply -> reply)

test "a constant that waits" =
    assert (first == 1)

test "waits for a timer" =
    assert (call late (\reply -> reply) == 2)

test "waits for ever" =
    assert (call idle (\reply -> let _ = reply in ()) == 1)

test "waits for ever too" =
    assert (tryCall idle (\reply -> let _ = reply in ()) == Ok 1)

test "reads another mailbox" =
    assert (receive idle == ())

test "an actor fails" =
    let pid = spawn \me -> error (receive me)
    let _ = send pid "boom"
    assert (tryCall pid (\reply -> let _ = reply in "again") == Err ActorDied)

test "goes on" =
    assert (call late (\reply -> reply) == 3)
`
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			_, r := command(t, map[string]string{"a.rex": strings.Replace(code, "tryCall)", "tryCall, ActorDied)", 1)}, "--test", "--target="+target, "a.rex")
			want := `FAIL: waits for ever — error: call waits for an answer that cannot come, because everything else waits too
FAIL: waits for ever too — error: tryCall waits for an answer that cannot come, because everything else waits too
FAIL: reads another mailbox — error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
in an actor: error: boom
`
			if r.exit != 1 || r.stdout != "4 passed, 3 failed\n" || r.stderr != want {
				t.Errorf("want\n%s%s", want, r)
			}
		})
	}
}

// TestPrintInAPage checks what print does where the host has only lines, as the console of a browser: the start of a line waits for its end,
// and is shown as it is when the program has nothing to do any more. A failure comes after what was printed before it.
func TestPrintInAPage(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, main, want string }{
		{"lines", `let
        _ = print "a"
        _ = print 1
        _ = println "b"
        _ = print "c\nd\ne"
        _ = print "\n"
        _ = print ""
    in 0`, "[a1b] [c\nd] [e] [main has returned]"},
		{"the start of a line", `let
        _ = println ""
        _ = print "a"
        _ = print "b"
    in 0`, "[] [main has returned] [ab]"},
		{"a failure", `let _ = print "half"
    in 1 / zero`, "[half] [! error: division by zero] [main has returned]"},
		{"while actors go on", `let
        _ = spawn \_ -> work 3000000
        _ = print "first"
    in 0`, "[main has returned] [first, after the work] [later]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "main.rex"), `import Std:IO (print, println)
import Std:Process (spawn, send, receive, receiveTimeout)

zero = 0

-- takes many turns, and more than one time slice
work n =
    let
        me = spawn \me ->
            let rec loop left =
                if left == 0 then
                    let
                        _ = print ", after the work"
                        _ = spawn \other -> let _ = receiveTimeout other 100 in print "later"
                    in ()
                else
                    let _ = receive me
                    in loop (left - 1)
            in loop n
        sender = spawn \_ ->
            let rec loop left =
                if left == 0 then
                    ()
                else
                    let _ = send me ()
                    in loop (left - 1)
            in loop n
    in ""

export
main _ =
    `+tt.main+"\n")
			if r := run(t, dir, compileTimeout, rexBinary(t), "--compile", "--target=browser", "--module=global", "main.rex"); r.exit != 0 {
				t.Fatal(r)
			}
			writeFile(t, filepath.Join(dir, "page.mjs"), `import { readFileSync } from "node:fs";
import vm from "node:vm";
const shown = [];
const console = { log: (line) => shown.push("[" + line + "]"), error: (line) => shown.push("[! " + line + "]") };
vm.runInNewContext(readFileSync("dist/Main.mjs", "utf8"), { console, setTimeout, clearTimeout });
console.log("main has returned");
process.on("exit", () => process.stdout.write(shown.join(" ")));
`)
			if r := run(t, dir, runTimeout, "node", "page.mjs"); r.exit != 0 || r.stdout != tt.want {
				t.Errorf("want %s: %s", tt.want, r)
			}
		})
	}
}
