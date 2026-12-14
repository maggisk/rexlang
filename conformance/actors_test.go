package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This file has what the cases in cases/actors cannot show. docs/actors-spec.md has the rules.

// nativeProgram builds a project with the entry src/Main.rex natively, and runs it.
func nativeProgram(t *testing.T, files map[string]string) result {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "rex.toml"), "[package]\nname = \"app\"\n")
	for name, text := range files {
		writeFile(t, filepath.Join(dir, name), text)
	}
	compiled, program := compile(t, dir, "native", "src/Main.rex")
	if compiled.exit != 0 {
		t.Fatal(compiled)
	}
	return run(t, dir, runTimeout, program[0])
}

// TestActorsHaveNoRaces runs cases with Go's race detector. Go tests of random programs do the same with others.
func TestActorsHaveNoRaces(t *testing.T) {
	for _, name := range []string{"answer-from-another-actor", "long-loops", "main-waits-for-ever", "monitor", "order-of-messages",
		"own-mailbox-only", "receive-timeout", "try-call"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			source, err := os.ReadFile(filepath.Join("cases", "actors", name+".rex"))
			if err != nil {
				t.Fatal(err)
			}
			want, _, err := parseExpectation(string(source), "native")
			if err != nil {
				t.Fatal(err)
			}
			dir, r := command(t, map[string]string{"main.rex": string(source)}, "--compile-go", "main.rex")
			if r.exit != 0 {
				t.Fatal(r)
			}
			build := exec.Command("go", "build", "-race", "-trimpath", "-o", "../racy", ".")
			build.Dir = filepath.Join(dir, "main_go")
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			r = run(t, dir, 10*runTimeout, filepath.Join(dir, "racy"))
			if problem := want.checkRun(r); problem != "" || strings.Contains(r.stderr, "DATA RACE") {
				t.Error(problem, r)
			}
		})
	}
}

// TestNothingIsLeftOfActors counts goroutines and memory. Pids are kept on purpose: what an actor had in its
// mailbox has to be gone anyway.
func TestNothingIsLeftOfActors(t *testing.T) {
	t.Parallel()
	r := nativeProgram(t, map[string]string{
		"src/Stats.rex": "export external goroutines : () -> Int\n\nexport external megabytes : () -> Int\n",
		"src/Stats.go": `package app

import (
	"runtime"
	"time"
)

// An actor has answered a moment before its goroutine is gone.
func app_Stats_goroutines(any) int64 {
	for range 1000 {
		if runtime.NumGoroutine() <= 3 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	return int64(runtime.NumGoroutine())
}

func app_Stats_megabytes(any) int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc / 1e6)
}
`,
		"src/Main.rex": `import Std:IO (println)
import Std:List (map, range, length)
import Std:Process (Pid, spawn, send, receive, call, monitor)
import Stats (goroutines, megabytes)

type Msg = Text [Int] | End (Pid ()) | Wait

-- ends with messages that it has not read
busy = spawn \me ->
    let rec loop _ =
        match receive me
            when End reply ->
                send reply ()
            when _ ->
                loop ()
    in loop ()

start _ =
    let
        pid = spawn \me ->
            let
                first = receive me
                _ = send me (Text (range 0 100))
                _ = monitor me busy Wait
            in
            match first
                when End reply ->
                    send reply ()
                when _ ->
                    ()
        _ = call pid End
        _ = send pid (Text (range 0 100))
    in pid

-- runs for long
count me n =
    if n == 0 then
        ()
    else
        let
            _ = send me n
            _ = receive me
        in count me (n - 1)

export
main _ =
    let
        _ = call busy2 (\reply -> reply)
        pids = map start (range 0 20000)
        left = goroutines ()
        size = megabytes ()
        _ = println "${length pids} ${left} ${size < 20}"
        counter = spawn \me ->
            let
                reply = receive me
                _ = count (spawn \own -> let _ = count own 1000000 in send reply ()) 0
            in receive me
        _ = call counter (\reply -> reply)
        _ = println "${megabytes () < 20}"
    in 0

busy2 = spawn \me ->
    let rec loop _ =
        let _ = send (receive me) ()
        in loop ()
    in loop ()
`,
	})
	if r.exit != 0 || r.stdout != "20000 3 true\ntrue\n" || r.stderr != "" {
		t.Error(r)
	}
}

// TestHTTPHandler asks a handler without a server, since a sandbox may have no ports. What goes wrong in one gives
// the status 500, and the next request works.
func TestHTTPHandler(t *testing.T) {
	t.Parallel()
	r := nativeProgram(t, map[string]string{
		"src/Ask.rex": "import Std:Http.Server (Request, Response)\n\nexport external ask : (Request -> Response) -> String -> String\n\nexport external crash : () -> Int\n",
		"src/Ask.go": `package app

import (
	"fmt"
	"net/http/httptest"
)

func app_Ask_ask(handler any, path string) string {
	w := httptest.NewRecorder()
	rexHTTPHandler(handler).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return fmt.Sprint(w.Code, " ", w.Body)
}

func app_Ask_crash(any) int64 { panic("broken") }
`,
		"src/Main.rex": `import Std:IO (println)
import Std:Http.Server (Request, Response, ok, serve)
import Std:Process (Pid, spawn, send, receive, call, tryCall)
import Ask (ask, crash)

numbers = spawn \me ->
    let rec loop n =
        let _ = send (receive me) n
        in loop (n + 1)
    in loop 1

gone = spawn \_ -> ()

texts = spawn \me -> receive me ++ receive me

handler : Request -> Response
handler request =
    match request.path
        when "/number" ->
            ok "${call numbers (\reply -> reply)}"
        when "/try" ->
            ok "${tryCall gone (\reply -> reply)}"
        when "/error" ->
            error "no such page"
        when "/call" ->
            call gone (\reply -> reply)
        when "/receive" ->
            ok (receive texts)
        when "/crash" ->
            ok "${crash ()}"
        when _ ->
            match serve 0 handler
                when _ ->
                    ok ""

export
main _ =
    let
        _ = println (ask handler "/number")
        _ = println (ask handler "/error")
        _ = println (ask handler "/try")
        _ = println (ask handler "/call")
        _ = println (ask handler "/receive")
        _ = println (ask handler "/number")
        _ = println (ask handler "/crash")
    in 0
`,
	})
	failed := "500 Internal Server Error\n\n"
	want := "200 1\n" + failed + "200 Err ActorDied\n" + failed + failed + "200 2\n" + failed
	log := `in an HTTP handler: error: no such page
in an HTTP handler: error: call got no answer, because the actor has ended
in an HTTP handler: error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
in an HTTP handler: broken

goroutine `
	if r.exit != 0 || r.stdout != want || !strings.HasPrefix(r.stderr, log) || !strings.Contains(r.stderr, "app_Ask_crash") {
		t.Errorf("want\n%s%s%s", want, log, fmt.Sprint(r))
	}
}

// TestHostRunsFunctions checks that a function which a companion file calls is no actor, also if an actor
// waits for the companion file. It can use other actors.
func TestHostRunsFunctions(t *testing.T) {
	files := map[string]string{
		"rex.toml": "[package]\nname = \"app\"\n",
		"src/Host.rex": `type Wrapped = Wrapped (Int -> Int)

export external apply : (Int -> Int) -> Int -> Int

export external later : (Int -> Int) -> Int

export external applyWrapped : Wrapped -> Int -> Int

export
wrap f n = applyWrapped (Wrapped f) n
`,
		"src/Host.go": `package app

func app_Host_apply(f any, n int64) int64 { return rex__apply(f, n).(int64) }

func app_Host_later(f any) int64 {
	answer := make(chan any)
	go func() { answer <- rex__apply(f, int64(5)) }()
	return (<-answer).(int64)
}

func app_Host_applyWrapped(w any, n int64) int64 { return rex__apply(w.(Rex_Wrapped_Wrapped).F0, n).(int64) }
`,
		"src/Host.mjs": `export function apply(f, n) { return f(n); }
export function later(f) { return f(5); }
export function applyWrapped(w, n) { return w._0(n); }
`,
		"src/Main.rex": `import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall)
import Host (apply, later, wrap)

doubler = spawn \me ->
    let rec loop _ =
        match receive me
            when (n, reply) ->
                let _ = send reply (n * 2)
                in loop ()
    in loop ()

double n = call doubler (\reply -> (n, reply))

-- what an actor of its own says that has a number in its mailbox
inActor f =
    let pid = spawn \me ->
        let reply = receive me
        in
        let own = spawn \mine ->
            let first = receive mine
            in send reply (f mine + first)
        in
        let
            _ = send own 1
            _ = send own 100
        in receive me
    in tryCall pid (\reply -> reply)

export
main _ =
    let
        _ = println "${apply double 1} ${later double} ${wrap double 7}"
        _ = println "${inActor (\me -> apply double 1 + receive me)}"
        _ = spawnAll [apply, wrap]
    in 0

spawnAll list =
    match list
        when [] ->
            ()
        when [f | rest] ->
            let
                pid = spawn \me ->
                    let
                        _ = send me 1
                        reply = spawn \_ -> ()
                    in f (\_ -> receive me) 5
                _ = waitFor pid
            in spawnAll rest

-- nobody answers, so this comes back when the actor has ended
waitFor pid = tryCall pid (\reply -> let _ = reply in 1)
`,
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			if target == "browser" {
				t.Skip("comes with the JavaScript runtime")
			}
			dir := t.TempDir()
			for name, text := range files {
				writeFile(t, filepath.Join(dir, name), text)
			}
			compiled, program := compile(t, dir, target, "src/Main.rex")
			if compiled.exit != 0 {
				t.Fatal(compiled)
			}
			r := run(t, dir, runTimeout, program[0], program[1:]...)
			line := "in an actor: error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox\n"
			if r.exit != 0 || r.stdout != "2 10 14\nOk 103\n" || r.stderr != line+line {
				t.Error(r)
			}
		})
	}
}
