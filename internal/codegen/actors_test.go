package codegen_test

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/compile"
)

// TestRandomActors makes random programs in which actors wait for messages in every kind of place, and requires
// that both targets print the same, also about what fails.
//
// The programs do not depend on which actor runs first: every result is asked for, and what comes from several
// senders is never mixed. They wait with receive, receiveTimeout, call and tryCall, in helpers, arguments, conditions, matches, local
// loops, functions that get functions, methods of traits, functions in records and in messages, constants, the functions
// that make the message of a call, and those that try runs. Some actors fail or end at some point, some functions
// run in an actor whose mailbox is not theirs, and monitors say when an actor has ended.
//
// In every second group, a companion file keeps some of the functions and records, and gives them back where they are used.
//
// REX_SEEDS=1000-1500 tries other programs.
func TestRandomActors(t *testing.T) {
	first, last := 0, 60
	if seeds := os.Getenv("REX_SEEDS"); seeds != "" {
		from, to, _ := strings.Cut(seeds, "-")
		first, _ = strconv.Atoi(from)
		last, _ = strconv.Atoi(to)
	}
	const together = 12
	for from := first; from < last; from += together {
		t.Run(fmt.Sprintf("from %d", from), func(t *testing.T) {
			var code, calls strings.Builder
			for seed := from; seed < min(from+together, last); seed++ {
				g := &actorGen{Rand: rand.New(rand.NewSource(int64(seed))), prefix: fmt.Sprintf("p%d", seed)}
				g.program()
				code.WriteString(g.code.String())
				calls.WriteString(g.calls.String())
			}
			prelude := actorPrelude + keepsNothing
			hosts := from/together%2 == 1
			if hosts {
				prelude = "import Keep (keep, kept)\n" + actorPrelude + keptByHost
			}
			program := prelude + code.String() + "export\nmain _ =\n    let\n        _ = 0\n" + calls.String() + "    in 0\n"
			if keep := os.Getenv("REX_KEEP"); keep != "" { // for a look at it
				os.WriteFile(fmt.Sprintf("%s/actors%d.rex", keep, from), []byte(program), 0644)
			}
			main := writeProject(t, map[string]string{"rex.toml": "[package]\nname = \"app\"\n", "src/Main.rex": program,
				"src/Keep.rex": keepModule, "src/Keep.go": keepInGo, "src/Keep.mjs": keepInJavaScript})
			compiled := func(target string) *compile.Result {
				r, err := compile.Check(compile.Options{Path: main, Target: target, For: compile.Program})
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			native, browser := compiled("native"), compiled("browser")
			run := runNative
			if from == 0 {
				run = runNativeWithRaceDetector
			}
			exit, out := run(t, native)
			if before, _, isStuck := strings.Cut(out, "fatal error: all goroutines are asleep"); isStuck && hosts {
				exit, out = 1, before+forEver // only Go can tell in such a program
			}
			otherExit, other := runNode(t, browser)
			got, want := strings.Split(out, "\n"), strings.Split(other, "\n")
			for i := range max(len(got), len(want)) {
				if i >= len(got) || i >= len(want) || got[i] != want[i] {
					at := strings.Join(got[max(0, i-1):min(i+3, len(got))], "\n")
					seed, _, _ := strings.Cut(strings.Join(want[min(i, len(want)-1):], "\n"), " ")
					t.Fatalf("native:\n%s\nbrowser:\n%s\nin\n%s", at, strings.Join(want[max(0, i-1):min(i+3, len(want))], "\n"), ownDeclarations(code.String()+calls.String(), strings.TrimPrefix(seed, "p")))
				}
			}
			// An actor can need more messages than it has. Then main waits for ever, on both
			if exit != otherExit || (exit == 1) != strings.HasSuffix("\n"+out, "\n"+forEver) || from == 0 && (!strings.Contains(out, "Ok ") || !strings.Contains(out, "Err ActorDied")) {
				t.Fatalf("exit codes %d and %d\n%.2000s", exit, otherExit, out)
			}
		})
	}
}

const forEver = "error: call waits for an answer that cannot come, because everything else waits too\n"

// A module that keeps things in a companion file. Many actors can do that at once.
const (
	keepModule = "export external keep : a -> Int\n\nexport external kept : Int -> a\n"
	keepInGo   = `package app

import "sync"

var (
	mu     sync.Mutex
	things []any
)

func app_Keep_keep(x any) int64 {
	mu.Lock()
	defer mu.Unlock()
	things = append(things, x)
	return int64(len(things) - 1)
}

func app_Keep_kept(n int64) any {
	mu.Lock()
	defer mu.Unlock()
	return things[n]
}
`
	keepInJavaScript = `const things = [];
export function keep(x) { return things.push(x) - 1; }
export function kept(n) { return things[n]; }
`
)

// What gives back things that were kept, of the types that the programs keep: with the module, and without it.
const (
	keptByHost = `keptFun : Int -> (Int -> Int)
keptFun n = kept n

keptHigher : Int -> ((Int -> Int) -> Int -> Int)
keptHigher n = kept n

keptOps : Int -> Ops
keptOps n = kept n

keptSources : Int -> [Source]
keptSources n = kept n

`
	keepsNothing = `keep x = x

keptFun : (Int -> Int) -> (Int -> Int)
keptFun f = f

keptHigher : ((Int -> Int) -> Int -> Int) -> ((Int -> Int) -> Int -> Int)
keptHigher f = f

keptOps : Ops -> Ops
keptOps ops = ops

keptSources : [Source] -> [Source]
keptSources sources = sources

`
)

// runNativeWithRaceDetector fails if two goroutines of the program use the same memory without a lock.
func runNativeWithRaceDetector(t *testing.T, r *compile.Result) (int, string) {
	t.Helper()
	dir := t.TempDir()
	if err := r.BuildGoIn(dir, filepath.Join(dir, "program")); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-race", "-trimpath", "-o", "racy", ".")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	exit, out := runProgram(t, filepath.Join(dir, "racy"))
	if strings.Contains(out, "DATA RACE") {
		t.Errorf("%.5000s", out)
	}
	return exit, out
}

const actorPrelude = `import Std:IO (println)
import Std:List (map, filter, foldl, append, range, length)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (Pid, CallError, spawn, send, receive, receiveTimeout, call, tryCall, monitor)
import Std:Result (Result, Ok, Err, try)

type Ops = { run : Int -> Int, name : Int, more : [Int -> Int] }

type Source = Mailbox (Pid Int) | Number Int | Both Source Source | Run (Int -> Int)

runIn : Ops -> Int -> Int
runIn ops = ops.run

changed ops f = { ops | run = f, name = ops.name + 1 }

trait Next a where
    next : a -> Int
    later : Int -> a -> Int

impl Next Source where
    next s =
        match s
            when Mailbox me ->
                receive me
            when Number n ->
                n
            when Both a b ->
                let first = next a
                in (first * 7 + next b) % 1009
            when Run f ->
                f 3
    later n s = (next s + n) % 1009

impl Next Int where
    next n = n + 1
    later a b = a - b

nextOf : Next a => a -> Int
nextOf x = later 1 x

nextOfInt : Int -> Int
nextOfInt n = nextOf n

-- never ends, and never answers itself
idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

-- what a function returns in an actor of its own, which has many messages
inActor : (Pid Int -> a) -> a
inActor f =
    call idle \reply ->
        let _ = spawn \me ->
            let _ = fill me 2000
            in send reply (f me)
        in ()

-- the same, if it can fail
attempt : (Pid Int -> a) -> Result a CallError
attempt f =
    let pid = spawn \me ->
            let
                ask = receive me
                inner = spawn \own ->
                    let _ = fill own 2000
                    in send ask (Just (f own))
                _ = monitorEnd inner ask
            in ()
    in
    match call idle2 (\reply -> send pid reply)
        when Just value ->
            Ok value
        when Nothing ->
            tryCall (spawn \_ -> ()) (\reply -> reply)

idle2 : Pid ()
idle2 = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

-- sends Nothing once an actor has ended
monitorEnd : Pid a -> Pid (Maybe b) -> ()
monitorEnd pid to =
    let _ = spawn \me ->
        let
            _ = monitor me pid ()
            _ = receive me
        in send to Nothing
    in ()

fill me n =
    if n == 0 then
        ()
    else
        let _ = send me (n * 37 % 101)
        in fill me (n - 1)

adder = spawn \me ->
    let rec loop total =
        match receive me
            when (reply, n) ->
                let _ = send reply ((n * 2 + 1) % 1009)
                in loop (total + 1)
    in loop 0

-- passes every question on to adder
front = spawn \me ->
    let rec loop _ =
        let _ = send adder (receive me)
        in loop ()
    in loop ()

-- runs what it gets
runner = spawn \me ->
    let rec loop _ =
        match receive me
            when (reply, f, n) ->
                let _ = send reply (f n)
                in loop ()
    in loop ()

ask n = call adder (\reply -> (reply, n))

-- answers, ends without an answer, or fails
fragile _ = spawn \me ->
    match receive me
        when (reply, n) ->
            if n % 4 == 0 then
                ()
            else if n % 4 == 1 then
                error "fragile ${n}"
            else
                send reply (n / (n % 4 - 2))

-- what a function returns in another actor than the one that made it
elsewhere : (() -> Int) -> Int -> Int
elsewhere f other =
    let pid = spawn \me ->
            let reply = receive me
            in send reply (f ())
    in okOr other (tryCall pid (\reply -> reply))

okOr other r =
    match r
        when Ok x ->
            x
        when Err _ ->
            other

justOr other m =
    match m
        when Just x ->
            x
        when Nothing ->
            other

-- what comes from a worker that sends some numbers and then maybe fails, and that it has ended
watched : (Pid Int -> Int) -> Int -> Int
watched f n = inActor2 (\me ->
    let
        worker = spawn \own ->
            let
                _ = fill own 2000
                start = receive own
                _ = map (\i -> send me (i + start)) (range 0 (n % 4))
            in send me (f own)
        _ = monitor me worker 5000
    in collect me 0)

inActor2 : (Pid Int -> a) -> a
inActor2 f =
    call idle \reply ->
        let _ = spawn \me -> send reply (f me)
        in ()

collect me sum =
    let n = receive me
    in
    if n == 5000 then
        sum
    else
        collect me ((sum * 31 + n) % 100003)

add a b = (a + b) % 1009

compose f g = \x -> g (f x)

pick n fs =
    match fs
        when [f] ->
            f
        when [f|rest] ->
            if n <= 0 then f else pick (n - 1) rest
        when [] ->
            \x -> x

firstSource other sources =
    match sources
        when [s|_] ->
            s
        when [] ->
            other

repeat f n x = if n <= 0 then x else repeat f (n - 1) (f x)

ignore : Int -> ()
ignore _ = ()

sum xs = foldl (\a b -> (a + b) % 1009) 0 xs

`

// actorGen makes one program. Everything that it makes is an expression on one line, except for the bodies
// of functions.
type actorGen struct {
	*rand.Rand
	prefix      string
	code, calls strings.Builder
	names       int
	functions   []string // Pid Int -> Int -> Int
	higher      []string // (Int -> Int) -> Int -> Int
}

// actorScope is what an expression can use.
type actorScope struct {
	me      string   // the pid of the actor that runs it, or ""
	ints    []string // names of variables
	funs    []string
	canFail bool
	depth   int
	// This runs in runner, which would wait for itself if it asked runner for something
	inRunner bool
}

func (s actorScope) deeper() actorScope {
	s.depth--
	return s
}

func (s actorScope) with(name string) actorScope {
	s.ints = append(slices.Clone(s.ints), name)
	return s
}

func (g *actorGen) name(what string) string {
	g.names++
	return fmt.Sprintf("%s%s%d", what, strings.TrimPrefix(g.prefix, "p"), g.names)
}

func (g *actorGen) of(choices ...string) string { return choices[g.Intn(len(choices))] }

func (g *actorGen) program() {
	for range 1 + g.Intn(2) {
		name := g.prefix + fmt.Sprintf("fh%d", len(g.higher))
		fmt.Fprintf(&g.code, "%s : (Int -> Int) -> Int -> Int\n%s f n =\n%s\n\n", name, name, g.body(4, actorScope{ints: []string{"n"}, funs: []string{"f"}, depth: 2}))
		g.higher = append(g.higher, name)
	}
	for range 2 + g.Intn(2) {
		name := g.prefix + fmt.Sprintf("f%d", len(g.functions))
		fmt.Fprintf(&g.code, "%s : Pid Int -> Int -> Int\n%s me n =\n%s\n\n", name, name, g.body(4, actorScope{me: "me", ints: []string{"n"}, depth: 3}))
		g.functions = append(g.functions, name)
	}
	constant := g.prefix + "fc"
	fmt.Fprintf(&g.code, "%s = %s\n\n", constant, g.int(actorScope{depth: 3}))
	for i := range 4 {
		me := g.name("me")
		s := actorScope{ints: []string{constant}, depth: 4}
		text := ""
		switch g.Intn(5) {
		case 0: // main itself
			text = g.int(s)
		case 1:
			s.me = me
			text = fmt.Sprintf("inActor (\\%s -> %s)", me, g.int(s))
		case 2:
			s.me, s.canFail = me, true
			text = fmt.Sprintf("watched (\\%s -> %s) %d", me, g.int(s), g.Intn(9))
		default:
			s.me, s.canFail = me, true
			text = g.int(s)
			if g.Intn(3) == 0 {
				text = fmt.Sprintf("(%s) / ((%s) %% 2)", text, g.int(s.deeper()))
			}
			text = fmt.Sprintf("attempt (\\%s -> %s)", me, text)
		}
		fmt.Fprintf(&g.calls, "        _ = println \"%s %d: ${%s}\"\n", g.prefix, i, text)
	}
}

// body returns a body of a function, with steps on lines of their own.
func (g *actorGen) body(indent int, s actorScope) string {
	pad := strings.Repeat(" ", indent)
	if s.depth <= 0 {
		return pad + g.int(s)
	}
	switch g.Intn(9) {
	case 7: // a local loop with a pair, and with () as a parameter
		loop, i, acc := g.name("loop"), g.name("i"), g.name("acc")
		return fmt.Sprintf("%slet rec %s (%s, %s) () =\n%s    if %s <= 0 then\n%s        %s\n%s    else\n%s        %s (%s - 1, %s) ()\n%sin\n%s%s (%d, %s) ()", pad, loop, i, acc,
			pad, i, pad, acc, pad, pad, loop, i, g.int(s.deeper().with(i).with(acc)), pad, pad, loop, g.Intn(4), g.atom(s.deeper()))
	case 0:
		return fmt.Sprintf("%sif %s then\n%s\n%selse\n%s", pad, g.bool(s.deeper()), g.body(indent+4, s.deeper()), pad, g.body(indent+4, s.deeper()))
	case 1:
		a, b := g.name("a"), g.name("b")
		return fmt.Sprintf("%slet\n%s    %s = %s\n%s    %s = %s\n%sin\n%s", pad, pad, a, g.int(s.deeper()), pad, b, g.int(s.deeper().with(a)), pad, g.body(indent, s.deeper().with(a).with(b)))
	case 2:
		x := g.name("x")
		return fmt.Sprintf("%smatch %s\n%s    when Just %s ->\n%s\n%s    when Nothing ->\n%s", pad, g.maybe(s.deeper()), pad, x, g.body(indent+8, s.deeper().with(x)), pad, g.body(indent+8, s.deeper()))
	case 3: // a local loop
		loop, i, acc := g.name("loop"), g.name("i"), g.name("acc")
		inside := s.deeper().with(i).with(acc)
		return fmt.Sprintf("%slet rec %s %s %s =\n%s    if %s <= 0 then\n%s        %s\n%s    else\n%s        %s (%s - 1) (%s)\n%sin\n%s%s", pad, loop, i, acc,
			pad, i, pad, acc, pad, pad, loop, i, g.int(inside), pad, pad, fmt.Sprintf("%s %d %s", loop, g.Intn(4), g.atom(s.deeper())))
	case 4: // a local function, which is used in two ways
		f, x := g.name("f"), g.name("y")
		inside := s.deeper()
		inside.funs = append(slices.Clone(inside.funs), f)
		return fmt.Sprintf("%slet %s %s = %s\n%sin\n%s", pad, f, x, g.int(s.deeper().with(x)), pad, g.body(indent, inside))
	case 5: // lines that only do something
		a := g.name("a")
		return fmt.Sprintf("%slet\n%s    ignore (%s)\n%s    %s = %s\n%s    if %s then ignore (%s) else ()\n%sin\n%s", pad, pad, g.int(s.deeper()),
			pad, a, g.int(s.deeper()), pad, g.bool(s.deeper().with(a)), g.int(s.deeper().with(a)), pad, g.body(indent, s.deeper().with(a)))
	case 6: // a let that can end at each line
		x, y, z := g.name("x"), g.name("y"), g.name("z")
		both := s.deeper().with(x).with(y)
		return fmt.Sprintf("%slet %s =\n%s        let\n%s            %s <- %s\n%s            ignore (%s)\n%s            %s <- %s\n%s        in Just (%s)\n%sin\n%smatch %s\n%s    when Just %s ->\n%s\n%s    when Nothing ->\n%s",
			pad, z, pad, pad, x, g.maybe(s.deeper()), pad, g.int(s.deeper().with(x)), pad, y, g.maybe(s.deeper().with(x)), pad, g.int(both), pad,
			pad, z, pad, x, g.body(indent+8, s.deeper().with(x)), pad, g.body(indent+8, s.deeper()))
	}
	return pad + g.int(s)
}

func (g *actorGen) atom(s actorScope) string {
	if len(s.ints) > 0 && g.Intn(3) > 0 {
		return s.ints[g.Intn(len(s.ints))]
	}
	return strconv.Itoa(g.Intn(20))
}

func (g *actorGen) int(s actorScope) string {
	if s.depth <= 0 {
		if s.me != "" && g.Intn(2) == 0 {
			return "receive " + s.me
		}
		return g.atom(s)
	}
	in := s.deeper()
	arg := func() string { return "(" + g.int(in) + ")" }
	fun := func() string { return "(" + g.fun(in) + ")" }
	// What another actor runs cannot use what belongs to this one
	others := actorScope{ints: s.ints, canFail: s.canFail, depth: s.depth - 1, inRunner: s.inRunner}
	switch g.Intn(26) {
	case 0, 1:
		return fmt.Sprintf("(%s + %s * 3) %% 1009", arg(), arg())
	case 2:
		return fmt.Sprintf("%s - %s", arg(), arg())
	case 3, 4:
		if s.me != "" {
			return fmt.Sprintf("(receive %s * 5 + %s) %% 1009", s.me, arg())
		}
	case 5:
		if s.me != "" {
			return fmt.Sprintf("justOr %s (receiveTimeout %s %s)", arg(), s.me, g.of("0", "(0 - 3)", "2000", "100000000000"))
		}
	case 6:
		return "ask " + arg()
	case 7: // what makes the message can wait too
		r := g.name("r")
		return fmt.Sprintf("call %s (\\%s -> (%s, %s))", g.of("adder", "front"), r, r, g.int(in))
	case 8, 9:
		r := g.name("r")
		return fmt.Sprintf("okOr %s (tryCall (fragile ()) (\\%s -> (%s, %s)))", arg(), r, r, g.int(in))
	case 10:
		return fmt.Sprintf("%s %s", fun(), arg())
	case 11:
		a, b := g.name("a"), g.name("b")
		return fmt.Sprintf("foldl (\\%s %s -> %s) %s (%s)", a, b, g.int(in.with(a).with(b)), arg(), g.list(in))
	case 12:
		return fmt.Sprintf("sum (%s)", g.list(in))
	case 13:
		if len(g.higher) > 0 {
			return fmt.Sprintf("%s %s %s", g.of(g.higher...), fun(), arg())
		}
	case 14:
		if len(g.functions) > 0 && s.me != "" {
			return fmt.Sprintf("%s %s %s", g.of(g.functions...), s.me, arg())
		}
	case 15:
		return fmt.Sprintf("runIn (%s) %s", g.ops(in), arg())
	case 16:
		if g.Intn(3) == 0 { // an impl that never waits
			return "nextOfInt " + arg()
		}
		return fmt.Sprintf("%s (%s)", g.of("next", "nextOf", "later 3"), g.source(in))
	case 17:
		d := g.Intn(2)
		return fmt.Sprintf("okOr 0 (try (\\_ -> %s %s (%s %% %d)))", arg(), g.of("/", "%"), g.atom(in), d+2)
	case 18:
		return fmt.Sprintf("if %s then %s else %s", g.bool(in), arg(), arg())
	case 19:
		v := g.name("v")
		return fmt.Sprintf("(let %s = %s in %s)", v, g.int(in), g.int(in.with(v)))
	case 20:
		me := g.name("me")
		others.me = me
		if g.Intn(3) == 0 {
			return fmt.Sprintf("okOr %s (attempt (\\%s -> %s))", arg(), me, g.int(others))
		}
		others.canFail = false
		return fmt.Sprintf("inActor (\\%s -> %s)", me, g.int(others))
	case 21:
		if s.inRunner {
			break
		}
		r := g.name("r")
		others.canFail, others.inRunner = false, true
		return fmt.Sprintf("call runner (\\%s -> (%s, %s, %s))", r, r, "("+g.fun(others)+")", g.int(in))
	case 22: // if this receives, it does so in the wrong actor
		return fmt.Sprintf("elsewhere (\\_ -> %s) %s", g.int(in), g.atom(in))
	case 23:
		if s.canFail {
			return fmt.Sprintf("%s / (%s %% 5)", arg(), arg())
		}
		return fmt.Sprintf("repeat %s (%s %% 4) %s", fun(), arg(), arg())
	case 24:
		x := g.name("x")
		return fmt.Sprintf("justOr %s (let %s <- %s in Just (%s))", arg(), x, g.maybe(in), g.int(in.with(x)))
	case 25:
		x, r := g.name("x"), g.name("r")
		return fmt.Sprintf("okOr %s (let %s <- tryCall (fragile ()) (\\%s -> (%s, %s)) in Ok (%s))", arg(), x, r, r, g.int(in), g.int(in.with(x)))
	}
	return g.atom(s)
}

func (g *actorGen) bool(s actorScope) string {
	in := s.deeper()
	switch g.Intn(4) {
	case 0:
		return fmt.Sprintf("(%s) %s (%s)", g.int(in), g.of("<", ">=", "=="), g.int(in))
	case 1:
		return fmt.Sprintf("((%s) %% 2 == 0 %s (%s) > 9)", g.int(in), g.of("&&", "||"), g.int(in))
	case 2:
		return fmt.Sprintf("not ((%s) < 50)", g.int(in))
	}
	return g.atom(s) + " % 2 == 0"
}

func (g *actorGen) list(s actorScope) string {
	in := s.deeper()
	if s.depth > 0 {
		x := g.name("x")
		switch g.Intn(4) {
		case 0:
			return fmt.Sprintf("map (%s) (%s)", g.fun(in), g.list(in))
		case 1:
			return fmt.Sprintf("filter (\\%s -> %s) (%s)", x, g.bool(in.with(x)), g.list(in))
		case 2:
			return fmt.Sprintf("(%s) :: (%s)", g.int(in), g.list(in))
		}
	}
	return fmt.Sprintf("[%s, %s]", g.int(in), g.int(in))
}

func (g *actorGen) maybe(s actorScope) string {
	if s.me != "" && g.Intn(2) == 0 {
		return fmt.Sprintf("receiveTimeout %s %s", s.me, g.of("0", "3000"))
	}
	return fmt.Sprintf("if %s then Just (%s) else Nothing", g.bool(s), g.int(s.deeper()))
}

// fun returns a function from Int to Int.
func (g *actorGen) fun(s actorScope) string {
	in := s.deeper()
	if len(s.funs) > 0 && g.Intn(3) == 0 {
		return s.funs[g.Intn(len(s.funs))]
	}
	if s.depth > 0 {
		switch g.Intn(10) {
		case 0:
			return fmt.Sprintf("add (%s)", g.int(in))
		case 1:
			return fmt.Sprintf("compose (%s) (%s)", g.fun(in), g.fun(in))
		case 2:
			return fmt.Sprintf("pick (%s %% 3) [%s, %s]", g.atom(in), g.fun(in), g.fun(in))
		case 3:
			if len(g.functions) > 0 && s.me != "" {
				return fmt.Sprintf("%s %s", g.of(g.functions...), s.me)
			}
		case 4:
			if len(g.higher) > 0 {
				return fmt.Sprintf("%s (%s)", g.of(g.higher...), g.fun(in))
			}
		case 5:
			return fmt.Sprintf("runIn (%s)", g.ops(in))
		case 6:
			return "ask"
		case 7:
			return fmt.Sprintf("keptFun (keep (%s))", g.fun(in))
		case 8:
			return fmt.Sprintf("(keptHigher (keep (%s))) (%s)", g.higherFun(in), g.fun(in))
		}
	}
	x := g.name("x")
	if y := g.name("y"); g.Intn(4) == 0 { // one that takes a pair apart
		return fmt.Sprintf("\\%s -> (\\(%s, _) -> %s) (%s, 1)", x, y, g.int(in.with(x).with(y)), g.int(in.with(x)))
	}
	return fmt.Sprintf("\\%s -> %s", x, g.int(in.with(x)))
}

// higherFun returns a function that gets one.
func (g *actorGen) higherFun(s actorScope) string {
	if len(g.higher) > 0 && g.Intn(2) == 0 {
		return g.of(g.higher...)
	}
	h, y := g.name("h"), g.name("y")
	in := s.deeper().with(y)
	in.funs = append(slices.Clone(in.funs), h)
	return fmt.Sprintf("\\%s %s -> %s (%s)", h, y, h, g.int(in))
}

func (g *actorGen) ops(s actorScope) string {
	in := s.deeper()
	ops := fmt.Sprintf("Ops { run = %s, name = %s, more = [%s] }", g.fun(in), g.int(in), g.fun(in))
	switch g.Intn(8) {
	case 0, 1:
		return fmt.Sprintf("changed (%s) (%s)", ops, g.fun(in))
	case 2:
		return fmt.Sprintf("keptOps (keep (%s))", ops)
	}
	return ops
}

func (g *actorGen) source(s actorScope) string {
	in := s.deeper()
	switch g.Intn(6) {
	case 0, 1:
		if s.me != "" {
			return "Mailbox " + s.me
		}
	case 4:
		if s.depth > 0 {
			return fmt.Sprintf("firstSource (Number 3) (keptSources (keep [%s]))", g.source(in))
		}
	case 2:
		return fmt.Sprintf("Run (%s)", g.fun(in))
	case 3:
		if s.depth > 0 {
			return fmt.Sprintf("Both (%s) (%s)", g.source(in), g.source(in))
		}
	}
	return fmt.Sprintf("Number (%s)", g.int(in))
}
