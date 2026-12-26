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
	for _, name := range []string{"answer-from-another-actor", "ends-at-the-same-time", "long-loops", "main-waits-for-ever", "monitor", "order-of-messages",
		"own-mailbox-only", "receive-timeout", "reply-as-watcher", "try-call"} {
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
			dir, r := command(t, map[string]string{"main.rex": string(source)}, "build", "--keep-go", "main.rex")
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
		if runtime.NumGoroutine() <= 4 {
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
import Std:Parallel (pmap)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, monitor)
import Stats (goroutines, megabytes)

type Msg = Text [Int] | End (Pid ()) | Ask (Pid ()) | Fill (Pid ()) | Wait

-- ends with messages that it has not read
busy = spawn \me ->
    let rec loop _ =
        match receive me
            when End reply ->
                send reply ()
            when Ask reply ->
                let _ = send reply ()
                in loop ()
            when Fill reply ->
                let
                    _ = fill me 2000000
                    _ = send me (Ask reply)
                in loop ()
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

-- actors that watch one that goes on, and end
watch n =
    if n == 0 then
        ()
    else
        let
            brief = spawn \me ->
                let
                    reply = receive me
                    _ = monitor me busy reply
                in send reply ()
            _ = call brief (\reply -> reply)
        in watch (n - 1)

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
        _ = watch 200000
        _ = println "${megabytes () < 20}"
        counter = spawn \me ->
            let
                reply = receive me
                _ = count (spawn \own -> let _ = count own 1000000 in send reply ()) 0
            in receive me
        _ = call counter (\reply -> reply)
        _ = println "${megabytes () < 20}"
        -- an actor that has had many messages, and waits for more
        _ = call busy Fill
        _ = call (spawn pause) (\reply -> reply) -- until it waits
        _ = println "${megabytes () < 20}"
        -- calls of which always one starts before another one ends. Somebody keeps the reply of the first one
        _ = call server Keep
        _ = pmap (askOften 200000) [1, 2]
        _ = println "${megabytes () < 20} ${call server Kept}"
    in 0

type Request = Plain (Pid Int) | Keep (Pid Int) | Kept (Pid Int) | Done

-- answers one call when the next one has come, until somebody is done
server = spawn \me ->
    let rec loop kept held isPatient =
        match receive me
            when Keep reply ->
                let _ = send reply 1
                in loop (reply :: kept) held isPatient
            when Plain reply ->
                let _ = map (\other -> send other 1) held
                in
                if isPatient then
                    loop (if length kept == 1 then reply :: kept else kept) [reply] true
                else
                    let _ = send reply 1
                    in loop kept [] false
            when Done ->
                let _ = map (\other -> send other 1) held
                in loop kept [] false
            when Kept reply ->
                let _ = send reply (length kept)
                in loop kept held isPatient
    in loop [] [] true

askOften : Int -> Int -> ()
askOften n client =
    if n == 0 then
        send server Done
    else
        let _ = call server Plain
        in askOften (n - 1) client

pause me =
    let
        reply = receive me
        _ = receiveTimeout me 50
    in send reply ()

fill pid n =
    if n == 0 then
        ()
    else
        let _ = send pid Wait
        in fill pid (n - 1)

busy2 = spawn \me ->
    let rec loop _ =
        let _ = send (receive me) ()
        in loop ()
    in loop ()
`,
	})
	if r.exit != 0 || r.stdout != "20000 4 true\ntrue\ntrue\ntrue\ntrue 2\n" || r.stderr != "" {
		t.Error(r)
	}
}

// TestWhoIsAwake checks the number on which it depends whether main waits for ever (rule 14): how many actors can do something, with main.
// If it were too low at any time, a wait of main in this program would fail. If it stayed too high, main would not notice in others.
func TestWhoIsAwake(t *testing.T) {
	t.Parallel()
	r := nativeProgram(t, map[string]string{
		"src/Stats.rex": "export external awake : Int -> Int\n\nexport external quit : () -> Int\n",
		"src/Stats.go": `package app

import (
	"runtime"
	"time"
)

// awake returns the number. An actor has answered a moment before it waits again, so this waits until it is the right one.
func app_Stats_awake(want int64) int64 {
	for range 5000 {
		if rexAwake.Load() == want {
			break
		}
		time.Sleep(time.Millisecond)
	}
	return rexAwake.Load()
}

// quit ends a goroutine in a way that nothing catches.
func app_Stats_quit(any) int64 {
	runtime.Goexit()
	return 1
}
`,
		"src/Main.rex": `import Std:IO (println)
import Std:List (range)
import Std:Parallel (pmap)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall, monitor)
import Std:Http.Server (Request, Response, ok, serve)
import Std:Result (Ok, Err)
import Stats (awake, quit)

double = spawn \me ->
    let rec loop _ =
        let
            (n, reply) = receive me
            _ = send reply (2 * n)
        in loop ()
    in loop ()

-- what actors do, and how they end
some : Int -> Int
some n =
    let
        pid = spawn \me ->
            let (reply, how) = receive me
            in
            match how
                when 0 ->
                    send reply (call double (\own -> (n, own)))
                when 1 ->
                    let _ = receiveTimeout me 1
                    in send reply (2 * n)
                when 2 ->
                    send reply (2 * n + quit ())
                when _ ->
                    ()
        watcher = spawn \me ->
            let
                reply = receive me
                _ = monitor me pid reply
            in send (receive me) (2 * n)
    in
    match tryCall pid (\reply -> (reply, n % 4))
        when Ok m ->
            m - 2 * n
        when Err _ ->
            call watcher (\reply -> reply) - 2 * n

handler : Request -> Response
handler _ = ok ""

export
main _ =
    let
        _ = println "${awake 1}"
        waits = spawn \me ->
            let
                reply = receive me
                _ = receiveTimeout me 100000
            in send reply 1
        _ = println "${awake 1}"
        _ = send waits (spawn receive)
        _ = println "${awake 2}"
        _ = send waits (spawn receive)
        _ = println "${awake 1}"
        _ = println "${pmap some (range 0 20)}"
        _ = pmap some (range 0 20000)
        _ = println "${awake 1}"
        _ = println "${serve (0 - 5) handler} ${awake 1}"
    in call waits (\reply -> reply)
`,
	})
	want := "1\n1\n2\n1\n[" + strings.TrimSuffix(strings.Repeat("0, ", 20), ", ") + "]\n1\nListening on http://localhost:-5\nErr listen tcp: address -5: invalid port 1\n"
	if r.exit != 1 || r.stdout != want || r.stderr != "error: call got no answer, because the actor has ended\n" {
		t.Errorf("want\n%s%s", want, r)
	}
}

// TestHTTPHandler asks a handler without a server, since a sandbox may have no ports. What goes wrong in one gives
// the status 500, and the next request works.
func TestHTTPHandler(t *testing.T) {
	t.Parallel()
	r := nativeProgram(t, map[string]string{
		"src/Ask.rex": "import Std:Http.Server (Request, Response)\n\nexport external ask : (Request -> Response) -> String -> String\n\nexport external crash : () -> Int\n\nexport external awake : Int -> Int\n",
		"src/Ask.go": `package app

import (
	"fmt"
	"net/http/httptest"
	"time"
)

func app_Ask_ask(handler any, path string) string {
	w := httptest.NewRecorder()
	rexHTTPHandler(handler).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return fmt.Sprint(w.Code, " ", w.Body)
}

func app_Ask_crash(any) int64 { panic("broken") }

// awake is as in TestWhoIsAwake.
func app_Ask_awake(want int64) int64 {
	for range 5000 {
		if rexAwake.Load() == want {
			break
		}
		time.Sleep(time.Millisecond)
	}
	return rexAwake.Load()
}
`,
		"src/Main.rex": `import Std:IO (println)
import Std:Http.Server (Request, Response, ok, serve)
import Std:Process (Pid, spawn, send, receive, call, tryCall)
import Ask (ask, crash, awake)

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
        when "/awake" ->
            ok "${awake 2}"
        when "/status" ->
            { ok "" | status = 99 }
        when "/large-status" ->
            { ok "" | status = 1000 }
        when "/teapot" ->
            { ok "short and stout" | status = 418 }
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
        _ = println (ask handler "/status")
        _ = println (ask handler "/large-status")
        _ = println (ask handler "/teapot")
        _ = println (ask handler "/crash")
        -- main and the handler, then only main
        _ = println (ask handler "/awake")
        _ = println "${awake 1}"
    in 0
`,
	})
	failed := "500 Internal Server Error\n\n"
	want := "200 1\n" + failed + "200 Err ActorDied\n" + failed + failed + "200 2\n" + failed + failed + "418 short and stout\n" + failed + "200 2\n1\n"
	log := `in an HTTP handler: error: no such page (line 24)
in an HTTP handler: error: call got no answer, because the actor has ended
in an HTTP handler: error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
in an HTTP handler: error: the status of the response is 99, but HTTP only has those from 100 to 999
in an HTTP handler: error: the status of the response is 1000, but HTTP only has those from 100 to 999
in an HTTP handler: broken

goroutine `
	if r.exit != 0 || r.stdout != want || !strings.HasPrefix(r.stderr, log) || !strings.Contains(r.stderr, "app_Ask_crash") {
		t.Errorf("want\n%s%s%s", want, log, fmt.Sprint(r))
	}
}

// TestHTTPMessages checks what a handler gets of a request, and what becomes of its response.
func TestHTTPMessages(t *testing.T) {
	t.Parallel()
	r := nativeProgram(t, map[string]string{
		"src/Ask.rex": "import Std:Http.Server (Request, Response)\n\nexport external ask : (Request -> Response) -> String -> String -> [(String, String)] -> Int -> String\n",
		"src/Ask.go": `package app

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
)

// ask sends a body of some bytes, and returns the status, the headers and the start of the body.
func app_Ask_ask(handler any, method, path string, headers *RexList, size int64) string {
	r := httptest.NewRequest(method, path, strings.NewReader(strings.Repeat("x", int(size))))
	for l := headers; l != nil; l = l.Tail {
		header := l.Head.(Tuple2)
		r.Header.Add(header.F0.(string), header.F1.(string))
	}
	w := httptest.NewRecorder()
	rexHTTPHandler(handler).ServeHTTP(w, r)
	var lines []string
	for name, values := range w.Result().Header {
		lines = append(lines, name+"="+strings.Join(values, "|"))
	}
	slices.Sort(lines)
	return fmt.Sprint(w.Code, " ", lines, " ", strings.TrimSpace(w.Body.String()))
}
`,
		"src/Main.rex": `import Std:IO (println)
import Std:Http.Server (Request, Response, getHeader, html, json, ok, serve, text, withHeader)
import Std:String (length)
import Ask (ask)

handler : Request -> Response
handler request =
    match request.path
        when "/cookies" ->
            json 200 "1" |> withHeader "Set-Cookie" "a=1" |> withHeader "set-cookie" "b=2"
        when "/replace" ->
            json 200 "1" |> withHeader "content-type" "application/problem+json"
        when "/header" ->
            text 201 "${getHeader "x-name" request} ${getHeader "X-Other" request}"
        when "/query" ->
            text 201 "${request.query}"
        when "/body" ->
            text 201 "${length request.body}"
        when "/own" ->
            ok "é" |> withHeader "ETag" "\"mine\""
        when "/serve" ->
            text 500 "${serve 0 handler}"
        when _ ->
            html 404 "no"

export
main _ =
    let
        println (ask handler "POST" "/cookies" [] 0)
        println (ask handler "POST" "/replace" [] 0)
        println (ask handler "GET" "/header" [("X-NAME", "Rex"), ("x-name", "second")] 0)
        println (ask handler "GET" "/query?b=1&a=2&b=3&c&%zz=1&d=%C3%A9+x" [] 0)
        println (ask handler "POST" "/body" [] 10000000)
        println (ask handler "POST" "/body" [] 10000001)
        println (ask handler "GET" "/cookies" [] 0)
        println (ask handler "GET" "/cookies" [("If-None-Match", "\"6b86b273ff34fce19d6b804eff5a3f57\"")] 0)
        println (ask handler "GET" "/cookies" [("If-None-Match", "W/\"x\", W/\"6b86b273ff34fce19d6b804eff5a3f57\"")] 0)
        println (ask handler "GET" "/own" [("If-None-Match", "\"mine\"")] 0)
        println (ask handler "GET" "/none" [] 0)
    in 0
`,
	})
	want := `200 [Content-Type=application/json Set-Cookie=b=2|a=1] 1
200 [Content-Type=application/problem+json] 1
201 [Content-Type=text/plain; charset=utf-8] Just Rex Nothing
201 [Content-Type=text/plain; charset=utf-8] [(b, 1), (a, 2), (b, 3), (c, ), (d, é x)]
201 [Content-Type=text/plain; charset=utf-8] 10000000
413 [Content-Type=text/plain; charset=utf-8 X-Content-Type-Options=nosniff] Request Entity Too Large
200 [Content-Type=application/json Etag="6b86b273ff34fce19d6b804eff5a3f57" Set-Cookie=b=2|a=1] 1
304 [Content-Type=application/json Etag="6b86b273ff34fce19d6b804eff5a3f57" Set-Cookie=b=2|a=1] ` + `
304 [Content-Type=application/json Etag="6b86b273ff34fce19d6b804eff5a3f57" Set-Cookie=b=2|a=1] ` + `
304 [Content-Type=text/plain; charset=utf-8 Etag="mine"] 
404 [Content-Type=text/html; charset=utf-8] no
`
	if r.exit != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("want\n%s%s", want, fmt.Sprint(r))
	}
}

// TestHostRunsFunctions checks that a function which a companion file calls is no actor, also if an actor
// waits for the companion file. It can use other actors.
func TestHostRunsFunctions(t *testing.T) {
	files := map[string]string{
		"rex.toml": "[package]\nname = \"app\"\n",
		"src/Host.rex": `import Std:Maybe (Maybe)

type Wrapped = Wrapped (Int -> Int)

export type Ops = { run : Int -> Int, name : String }

export external ops : (Int -> Int) -> Ops

export external remember : a -> ()

export external recall : () -> a

export external apply : (Int -> Int) -> Int -> Int

export external later : (Int -> Int) -> Int

export external applyWrapped : Wrapped -> Int -> Int

export external giveBack : (Int -> Int) -> Maybe (Int -> Int)

export external keep : (Int -> Int) -> ()

export external runKept : Int -> Int

export external type Job

export external job : (Int -> Int) -> Job

export external runJob : Job -> Int -> Int

export external around : (Int -> Int) -> Maybe (Int -> Int)

export external afterwards : (() -> ()) -> ()

export
wrap f n = applyWrapped (Wrapped f) n
`,
		"src/Host.go": `package app

import "time"

func app_Host_apply(f any, n int64) int64 { return rex__apply(f, n).(int64) }

func app_Host_later(f any) int64 {
	answer := make(chan any)
	go func() { answer <- rex__apply(f, int64(5)) }()
	return (<-answer).(int64)
}

func app_Host_giveBack(f any) *any { return &f }

func app_Host_ops(f any) any { return Rex_Ops{Run: f, Name: "ops"} }

func app_Host_remember(x any) { kept = x }

func app_Host_recall(any) any { return kept }

var kept any

func app_Host_keep(f any) { kept = f }

// Without rex__apply, as some companion files do it
func app_Host_runKept(n int64) int64 { return kept.(func(any) any)(n).(int64) }

func app_Host_job(f any) any { return f }

func app_Host_runJob(j any, n int64) int64 { return rex__apply(j, n).(int64) }

func app_Host_around(f any) *any {
	var g any = func(n any) any { return rex__apply(f, n) }
	return &g
}

func app_Host_afterwards(f any) { time.AfterFunc(50*time.Millisecond, func() { rex__apply(f, nil) }) }

func app_Host_applyWrapped(w any, n int64) int64 { return rex__apply(w.(Rex_Wrapped_Wrapped).F0, n).(int64) }
`,
		"src/Host.mjs": `export function apply(f, n) { return f(n); }
export function later(f) { return f(5); }
export function applyWrapped(w, n) { return w._0(n); }
export function giveBack(f) { return { $tag: "Just", _0: f }; }
export function ops(f) { return { run: f, name: "ops" }; }
export function remember(x) { kept = x; }
export function recall() { return kept; }
let kept;
export function keep(f) { kept = f; }
export function runKept(n) { return kept(n); }
export function job(f) { return f; }
export function runJob(j, n) { return j(n); }
export function around(f) { return { $tag: "Just", _0: (n) => f(n) }; }
export function afterwards(f) { setTimeout(() => f(), 50); }
`,
		"src/Main.rex": `import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall)
import Std:Maybe (Just, Nothing)
import Host (apply, later, wrap, giveBack, ops, remember, recall, keep, runKept, job, runJob, around, afterwards)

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
        -- what the actor itself calls is the actor again, wherever the function was
        _ = println "${inActor (\me ->
            match giveBack (\n -> n + receive me)
                when Just f ->
                    f 1000
                when Nothing ->
                    0)}"
        _ = println "${inActor (\me -> let made = ops (\n -> n + receive me) in made.run 1000)}"
        _ = println "${inActor (\me -> let _ = remember [\n -> n + receive me] in runFirst (fetch ()))}"
        _ = println "${inActor (\me -> let _ = remember use in let g = recall () in g (\n -> n + receive me))}"
        _ = spawnAll [apply, wrap, storeAndRun, makeAndRun, runAround, runInside]
        -- nothing but the companion file can wake main
        _ = println (call never (\reply -> afterwards (\_ -> send reply "afterwards")))
    in 0

fetch _ = recall ()

use : (Int -> Int) -> Int
use f = f 1000

runFirst : [Int -> Int] -> Int
runFirst list =
    match list
        when [f | _] ->
            f 1000
        when [] ->
            0

-- The companion file has got the function earlier, or it is in something of which only that file knows what it is
storeAndRun f n =
    let _ = keep f
    in runKept n

makeAndRun f n = runJob (job f) n

-- The program calls a function of the companion file, which calls the one of the program
runAround f n =
    match around f
        when Just g ->
            g n
        when Nothing ->
            0

-- The companion function that has returned was inside of another one
runInside f n = apply (\k -> let _ = apply double k in f k) n

never : Pid ()
never = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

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
			if r.exit != 0 || r.stdout != "2 10 14\nOk 103\nOk 1101\nOk 1101\nOk 1101\nOk 1101\nafterwards\n" || r.stderr != strings.Repeat(line, 6) {
				t.Error(r)
			}
		})
	}
}

// TestMainWaitsForACompanionFile checks that main waits on if a companion file knows something of the program, even if only Go can find
// out that nothing comes. Rex does not know what that file is going to do.
func TestMainWaitsForACompanionFile(t *testing.T) {
	t.Parallel()
	r := nativeProgram(t, map[string]string{
		"src/Host.rex": "import Std:Process (Pid)\n\nexport external register : Pid a -> ()\n",
		"src/Host.go":  "package app\n\nfunc app_Host_register(any) {}\n",
		"src/Main.rex": `import Std:Process (Pid, spawn, receive, call)
import Host (register)

export
main _ =
    let
        _ = register (spawn receive)
        never = spawn \me ->
            let _ = receive me
            in receive me
    in call never (\reply -> reply)
`,
	})
	if r.exit != 2 || !strings.HasPrefix(r.stderr, "fatal error: all goroutines are asleep - deadlock!\n") {
		t.Error(r)
	}
}

// pageFiles is a project for a page. The companion file lets a program react to clicks, in two ways.
var pageFiles = map[string]string{
	"rex.toml": "[package]\nname = \"app\"\n",
	"src/Page.rex": `import Std:Process (Pid)

export external onClick : String -> (() -> ()) -> ()

export external sendLater : Int -> Pid a -> a -> ()

export external show : String -> ()
`,
	"src/Page.mjs": `import { send } from "./rex_prelude.mjs";

export function onClick(name, f) { globalThis.page.handlers[name] = f; }
export function sendLater(ms, pid, msg) { setTimeout(() => send(pid, msg), ms); }
export function show(text) { globalThis.page.text = text; }
`,
	// click does what a browser does with an event: if a handler throws, it tells others about it, and goes on
	"page.mjs": `const listeners = [];
globalThis.page = { handlers: {}, text: "", dispatch };
globalThis.document = {};
globalThis.addEventListener = (type, f) => { if (type === "error") listeners.push(f); };
function report(error) {
    let isHandled = false;
    for (const f of listeners) f({ error, preventDefault() { isHandled = true; } });
    if (!isHandled) console.error("uncaught: " + error.message);
}
function dispatch(name) {
    try { page.handlers[name](); } catch (e) { report(e); }
}
export function click(name) {
    page.text = "nothing";
    dispatch(name);
    console.log(name + ": " + page.text);
}
export const wait = (ms) => new Promise((done) => setTimeout(done, ms));
await import("./dist/Main.mjs");
console.log("loaded: " + page.text);
`,
}

// runInPage compiles a program for the browser, and runs a script that can click.
func runInPage(t *testing.T, program, script string) result {
	t.Helper()
	dir := t.TempDir()
	for name, text := range pageFiles {
		writeFile(t, filepath.Join(dir, name), text)
	}
	writeFile(t, filepath.Join(dir, "src", "Main.rex"), program)
	writeFile(t, filepath.Join(dir, "script.mjs"), "import { click, wait } from \"./page.mjs\";\n"+script)
	compiled, _ := compile(t, dir, "browser", "src/Main.rex")
	if compiled.exit != 0 {
		t.Fatal(compiled)
	}
	return run(t, dir, runTimeout, "node", "script.mjs")
}

// TestEventsInAPage checks that main does not end the program in a page, that an event has had its effect when its handler
// returns, and what happens if one fails or has to wait.
func TestEventsInAPage(t *testing.T) {
	t.Parallel()
	r := runInPage(t, `import Std:Js (JsRef, jsGlobal, jsGet, jsSet, jsCall, jsCallback, jsFromString)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall)
import Std:Result (Ok, Err, andThen)
import Page (onClick, sendLater, show)

type Msg = Inc | Get (Pid Int) | Break

counter = spawn \me ->
    let rec loop n =
        let _ = show "count ${n}"
        in
        match receive me
            when Inc ->
                loop (n + 1)
            when Get reply ->
                let _ = send reply n
                in loop n
            when Break ->
                error "broken"
    in loop 0

-- answers when a timer has run out
slow = spawn \me ->
    let rec loop _ =
        let
            reply = receive me
            own = spawn \other ->
                let _ = receiveTimeout other 5
                in send reply "at last"
        in loop ()
    in loop ()

-- the other way to react to an event: an actor for it, which can wait
whenAnswered _ =
    let _ = spawn \_ -> show (call slow (\reply -> reply))
    in ()

-- as Std:Js does it
onEvent name f =
    match jsGlobal "page"
        when Ok page ->
            match jsGet "handlers" page
                when Ok handlers ->
                    let _ = jsSet name handlers (jsCallback f)
                    in ()
                when Err e ->
                    error e
        when Err e ->
            error e

never = spawn \me -> receive me

-- two actors that keep each other busy for ever
play _ =
    let
        a = spawn bounce
        b = spawn bounce
    in send a (Ball b)

type Ball = Ball (Pid Ball)

bounce : Pid Ball -> ()
bounce me =
    match receive me
        when Ball other ->
            let _ = send other (Ball me)
            in bounce me

export
main _ =
    let
        _ = onClick "inc" (\_ -> send counter Inc)
        _ = onClick "two" (\_ -> let _ = send counter Inc in send counter Inc)
        _ = onClick "ask" (\_ -> show "asked ${call counter Get}")
        _ = onClick "ask and two" (\_ ->
            let
                n = call counter Get
                _ = send counter Inc
            in send counter Inc)
        _ = onClick "slow" (\_ -> show (call slow (\reply -> reply)))
        _ = onEvent "slow too" (\_ -> show "${tryCall slow (\reply -> reply)}")
        _ = onClick "actor" whenAnswered
        _ = onClick "later" (\_ -> sendLater 5 counter Inc)
        _ = onClick "fail" (\_ -> error "no")
        _ = onEvent "fail too" (\_ -> error "no ${1 / 0}")
        _ = onClick "receive" (\_ -> show "${receive never}")
        _ = onClick "play" play
        _ = onClick "break" (\_ -> send counter Break)
        _ = onClick "actor fails" (\_ -> let _ = spawn (\_ -> error "nobody sees this") in ())
        _ = onEvent "starts an event" (\_ ->
            let _ = jsGlobal "page" |> andThen (jsCall "dispatch" [jsFromString "fail too"])
            in show "went on")
        _ = onClick "try" (\_ -> show "${tryCall counter Get}")
    in 5
`, `click("inc");
click("two");
click("ask");
click("ask and two");
click("slow");
click("slow too");
click("actor");
await wait(20);
console.log("later: " + page.text);
click("later");
await wait(20);
console.log("later: " + page.text);
click("fail");
click("fail too");
click("receive");
try { page.handlers["fail too"](); console.log("no exception"); } catch (e) { console.log("exception"); }
click("inc");
click("starts an event");
const print = console.error;
console.error = () => { console.error = print; throw new Error("the console is broken"); };
click("actor fails");
click("inc");
let turns = 0;
const timer = setInterval(() => turns++, 1);
click("play");
await wait(300);
clearInterval(timer);
console.log("the page gets turns: " + (turns > 2));
click("ask");
click("slow");
click("break");
click("try");
process.exit(0);
`)
	want := `loaded: count 0
inc: count 1
two: count 3
ask: asked 3
ask and two: count 5
slow: nothing
slow too: nothing
actor: nothing
later: at last
later: nothing
later: count 6
fail: nothing
fail too: nothing
receive: nothing
no exception
inc: count 7
starts an event: went on
actor fails: nothing
inc: count 8
play: nothing
the page gets turns: true
ask: asked 8
slow: nothing
break: nothing
try: Err ActorDied
`
	log := `in an event handler: error: call cannot wait here, because JavaScript called this code and has to go on first
in an event handler: error: tryCall cannot wait here, because JavaScript called this code and has to go on first
in an event handler: error: no (line 84)
in an event handler: error: division by zero (line 85)
in an event handler: error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
in an event handler: error: division by zero (line 85)
in an event handler: error: division by zero (line 85)
uncaught: the console is broken
in an event handler: error: call cannot wait here, because JavaScript called this code and has to go on first
in an actor: error: broken (line 19)
`
	if r.exit != 0 || r.stdout != want || r.stderr != log {
		t.Errorf("want\n%s%s%s", want, log, r)
	}
}

// TestPageWithOnlyCallbacks checks that a program without companion files says the same about a handler that fails, also if
// the program itself has started the event.
func TestPageWithOnlyCallbacks(t *testing.T) {
	t.Parallel()
	r := runInPage(t, `import Std:Js (jsGlobal, jsGet, jsSet, jsCall, jsCallback, jsFromString)
import Std:Result (Ok, Err, andThen)

onEvent name f =
    match jsGlobal "page" |> andThen (jsGet "handlers")
        when Ok handlers ->
            let _ = jsSet name handlers (jsCallback f)
            in ()
        when Err e ->
            error e

export
main _ =
    let
        _ = onEvent "fail" (\_ -> error "no")
        _ = onEvent "starts" (\_ ->
            match jsGlobal "page" |> andThen (jsCall "dispatch" [jsFromString "fail"])
                when Ok _ ->
                    jsGlobal "page" |> andThen (\page -> jsSet "text" page (jsFromString "went on"))
                when Err e ->
                    error e)
    in 0
`, `click("fail");
click("starts");
`)
	if line := "in an event handler: error: no (line 15)\n"; r.exit != 0 || r.stdout != "loaded: \nfail: nothing\nstarts: went on\n" || r.stderr != line+line {
		t.Error(r)
	}
}

// TestPromisesInNode checks what happens in Node.js without a page if a Promise keeps an exception that nobody handles. A failure of the
// program prints its line, and everything goes on. Anything else ends the program, as always there.
func TestPromisesInNode(t *testing.T) {
	const program = `import Std:IO (println)
import Std:Js (jsNew, jsCallback)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call)
import Std:Result (Ok, Err)
import Host (rejects, rejectsTwo, listens, catches)

wait _ =
    let pid = spawn \me ->
            let
                reply = receive me
                _ = receiveTimeout me 20
            in send reply 1
    in call pid (\reply -> reply)

fails _ =
    match jsNew "Promise" [jsCallback (\_ -> error "in a Promise")]
        when Ok _ ->
            println "Ok"
        when Err e ->
            println e

export
main _ =
    let
        _ = fails ()
        _ = wait ()
        _ = HERE
        _ = wait ()
        _ = println "still here"
        _ = fails ()
        _ = wait ()
    in 0
`
	const line = "in an event handler: error: in a Promise (line 16)\n"
	for _, tt := range []struct {
		name, code, stdout, stderr string // stderr is what it starts with if the exit code is 1
		exit                       int
	}{
		{"only failures", "()", "Ok\nstill here\nOk\n", line + line, 0},
		{"an error of a companion file", "rejects ()", "Ok\n", line + "file:///", 1},
		{"a companion file that handles it", "let _ = listens () in rejects ()", "Ok\nstill here\nOk\n",
			line + "the companion file got TypeError: broken\n" + line + "the companion file got Error: error: in a Promise\n", 0},
		{"a companion file that handles all exceptions", "let _ = catches () in rejects ()", "Ok\nstill here\nOk\n", line + "caught TypeError: broken\n" + line, 0},
		{"two errors at once", "rejectsTwo ()", "Ok\n", line + "file:///", 1},
		{"an error and then a failure", "let _ = rejects () in fails ()", "Ok\nOk\n", line + line + "file:///", 1},
		{"two errors at once that a companion file handles", "let _ = catches () in rejectsTwo ()", "Ok\nstill here\nOk\n",
			line + "caught TypeError: broken\ncaught Error: the second\n" + line, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, text := range map[string]string{
				"rex.toml":     "[package]\nname = \"app\"\n",
				"src/Main.rex": strings.Replace(program, "HERE", tt.code, 1),
				"src/Host.rex": "export external rejects : () -> ()\n\nexport external listens : () -> ()\n\nexport external catches : () -> ()\n\nexport external rejectsTwo : () -> ()\n",
				"src/Host.mjs": `export function rejects() { Promise.reject(new TypeError("broken")); }
export function rejectsTwo() { rejects(); Promise.reject(new Error("the second")); }
export function listens() { process.on("unhandledRejection", (e) => console.error("the companion file got " + e)); }
export function catches() { process.on("uncaughtException", (e) => console.error("caught " + e)); }
`,
			} {
				writeFile(t, filepath.Join(dir, name), text)
			}
			compiled, command := compile(t, dir, "browser", "src/Main.rex")
			if compiled.exit != 0 {
				t.Fatal(compiled)
			}
			r := run(t, dir, runTimeout, command[0], command[1:]...)
			isRight := r.stderr == tt.stderr
			if tt.exit == 1 {
				isRight = strings.HasPrefix(r.stderr, tt.stderr) && strings.Contains(r.stderr, "\nTypeError: broken\n    at rejects")
			}
			if r.exit != tt.exit || r.stdout != tt.stdout || !isRight {
				t.Errorf("want %q, %q: %s", tt.stdout, tt.stderr, r)
			}
		})
	}
}

// TestRejectionsOfTwoPrograms checks that two programs of Rex in one process of somebody else do not leave a rejection to each other.
func TestRejectionsOfTwoPrograms(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const program = `import Std:Js (jsNew, jsCallback)

export
main _ =
    let _ = jsNew "Promise" [jsCallback (\_ -> error "in NAME")]
    in 0
`
	for _, name := range []string{"one", "two"} {
		writeFile(t, filepath.Join(dir, name+".rex"), strings.Replace(program, "NAME", name, 1))
		if r := run(t, dir, compileTimeout, rexBinary(t), "build", "--target=browser", "--module=cjs", "--out="+name, name+".rex"); r.exit != 0 {
			t.Fatal(r)
		}
		writeFile(t, filepath.Join(dir, name, "package.json"), "{}")
		if err := os.Rename(filepath.Join(dir, name, "Main.mjs"), filepath.Join(dir, name, "main.cjs")); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "host.cjs"), `const one = require("./one/main.cjs"), two = require("./two/main.cjs");
one.main();
two.main();
setTimeout(() => console.log("the host goes on"), 5);
setTimeout(() => Promise.reject(new TypeError("of the host")), 10);
setTimeout(() => console.log("never"), 50);
`)
	r := run(t, dir, runTimeout, "node", "host.cjs")
	const lines = "in an event handler: error: in one (line 5)\nin an event handler: error: in two (line 5)\n"
	rest, ok := strings.CutPrefix(r.stderr, lines)
	if r.exit != 1 || r.stdout != "the host goes on\n" || !ok || strings.Contains(rest, "error: in") || !strings.Contains(rest, "\nTypeError: of the host\n") {
		t.Errorf("want each failure once, and the error of the host as always in Node.js: %s", r)
	}
}

// TestPageAfterFailure checks that nothing of a program runs once main has failed, also not for an event.
func TestPageAfterFailure(t *testing.T) {
	t.Parallel()
	r := runInPage(t, `import Std:Js (jsGlobal, jsGet, jsSet, jsCallback)
import Std:Process (spawn, send, receive, receiveTimeout)
import Std:Result (Ok, Err)
import Page (show)

onEvent name f =
    match jsGlobal "page"
        when Ok page ->
            match jsGet "handlers" page
                when Ok handlers ->
                    let _ = jsSet name handlers (jsCallback f)
                    in ()
                when Err e ->
                    error e
        when Err e ->
            error e

export
main _ =
    let
        pid = spawn \me ->
            let rec loop _ =
                let _ = show (receive me)
                in loop ()
            in loop ()
        _ = spawn \me ->
            let _ = receiveTimeout me 5
            in show "a timer"
        _ = onEvent "send" (\_ -> send pid "sent")
        _ = onEvent "show" (\_ -> show "shown")
    in error "main is broken"
`, `click("send");
click("show");
await wait(20);
console.log("later: " + page.text);
`)
	if want := "loaded: \nsend: nothing\nshow: nothing\nlater: nothing\n"; r.exit != 0 || r.stdout != want || r.stderr != "error: main is broken (line 31)\n" {
		t.Errorf("want\n%s%s", want, r)
	}
}

// TestLongLoopsInJavaScript runs loops with little memory: an actor that sends to itself, one whose states are
// functions that call the next one, and one that looks into its mailbox again and again, which also has to give
// the others a turn. And many actors that watch or ask another one for a moment, which has to forget them.
func TestLongLoopsInJavaScript(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.rex"), `import Std:IO (println)
import Std:Maybe (Just, Nothing)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, monitor)

type Msg = Next Int | Ask (Pid Int)

own me reply =
    match receive me
        when Next n ->
            if n == 1000000 then
                send reply n
            else
                let _ = send me (Next (n + 1))
                in own me reply
        when Ask other ->
            let _ = send me (Next 0)
            in own me other

type Step = Step (Pid Int -> Pid Int -> Int -> ())

step : Step -> Step -> Pid Int -> Pid Int -> Int -> ()
step first second me reply n =
    let
        _ = send me n
        last = receive me
    in
    if last == 1000000 then
        send reply last
    else
        match first
            when Step go ->
                go me reply (last + 1)

red me reply n = step (Step green) (Step red) me reply n

green me reply n = step (Step red) (Step green) me reply n

-- the watched actor goes on, and nothing is left of the others
watch : Int -> Int
watch n =
    if n == 0 then
        n
    else
        let
            brief = spawn \me ->
                let
                    reply = receive me
                    _ = monitor me watched idle2
                in send reply ()
            _ = call brief (\reply -> reply)
        in watch (n - 1)

idle2 = spawn \_ -> ()

watched = spawn \me ->
    let rec loop _ =
        let _ = send (receive me) ()
        in loop ()
    in loop ()

look : Pid Int -> Int -> Int
look me n =
    match receiveTimeout me 0
        when Just m ->
            m
        when Nothing ->
            look me (n + 1)

idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

export
main _ =
    let
        _ = println "${call (spawn (\me -> own me never)) Ask}"
        _ = println "${call idle (\reply -> let _ = spawn (\me -> red me reply 0) in ())}"
        _ = println "${call idle (\reply ->
            let pid = spawn \me -> send reply (look me 0)
            in
            let _ = spawn \me ->
                let _ = receiveTimeout me 5
                in send pid 7
            in ())}"
        _ = println "${watch 300000}"
        _ = println "${call idle (\reply -> let _ = spawn (\me -> let _ = send me 0 in send reply (never0 me 3000000)) in ())}"
    in 0

-- its mailbox is never empty
never0 : Pid Int -> Int -> Int
never0 me n =
    if n == 0 then
        receive me
    else
        let
            _ = send me n
            _ = receive me
        in never0 me (n - 1)

never : Pid Int
never = spawn \_ -> ()
`)
	compiled, program := compile(t, dir, "browser", "main.rex")
	if compiled.exit != 0 {
		t.Fatal(compiled)
	}
	r := run(t, dir, runTimeout, "node", "--max-old-space-size=24", "--max-semi-space-size=1", program[1])
	if r.exit != 0 || r.stdout != "1000000\n1000000\n7\n0\n1\n" || r.stderr != "" {
		t.Error(r)
	}
}
