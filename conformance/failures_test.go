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
		{id: "external-without-javascript", imports: "import Std:Env (getEnv)", expression: `getEnv "HOME"`,
			browser: "error: Std:Env.getEnv is not available on the browser target"},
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
import Std:Result (Err)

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
FAIL: reads another mailbox — error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
in an actor: error: boom
`
			if r.exit != 1 || r.stdout != "4 passed, 2 failed\n" || r.stderr != want {
				t.Errorf("want\n%s%s", want, r)
			}
		})
	}
}
