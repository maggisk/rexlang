package ir_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ir"
)

const waitingStart = `import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall)
import Std:List (map, foldl)
import Std:Result (try)

type Msg = Ask (Pid Int) | Do (Int -> Int)

type Cmd = Cmd (Int -> Int)

type Quiet = Quiet (Int -> Int)

ask : Pid Msg -> Int
ask pid = call pid Ask

double n = n * 2

pid : Pid Msg
pid = spawn \me -> receive me

`

// tilded matches what waits in a printed program: name~, or \x ~>.
var tilded = regexp.MustCompile(`[\w:.]+~|\\[\w ]*~>|\w+ ~ \w+`)

// TestWaiting checks what may wait for a message in some programs. Each of them has the functions above, and
// want lists what waits in its own definitions, as ProgramToString shows it.
func TestWaiting(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"nothing", "main _ = double 1", ""},
		{"a call of a call", "asks n = ask pid + n\nmain _ = asks 1", "asks~ ask~ main~ asks~"},
		{"only main waits", "view n = map double [n]\nmain _ = let _ = view 1 in ask pid", "main~ ask~"},
		{"map of something that waits, and of something that does not",
			"main _ = let _ = map double [1] in let _ = map (\\_ -> ask pid) [1] in 0", "main~ \\_ ~> ask~ map~"},
		// the function inside gets it one by one
		{"an argument that waits later", "main _ = foldl (\\a b -> a + ask pid) 0 [1]", "main~ \\a b ~> ask~ foldl~"},
		{"in an actor of its own", "main _ = let _ = spawn (\\me -> ask pid + receive me) in 0", "\\me ~> ask~ receive~"},
		{"a field", "run c = match c when Cmd f -> f 1\nmain _ = run (Cmd (\\n -> ask pid))", "run~ f ~ 1 main~ \\n ~> ask~ run~"},
		{"another field", "run c = match c when Quiet f -> f 1\nother = Cmd (\\n -> ask pid)\nmain _ = match (other, 1) when (_, n) -> n + run (Quiet double)", "\\n ~> ask~"},
		{"a message", "main _ = let _ = send pid (Do (\\n -> ask pid + n)) in match receive pid\n        when Do f -> f 1\n        when _ -> 0",
			"main~ \\n ~> ask~ receive~ f ~ 1"},
		{"in a list", "run fs = map (\\f -> f 1) fs\nmain _ = let _ = run [double] in let _ = run [double, \\n -> ask pid] in 0",
			"run~ \\f ~> f ~ 1 map~ main~ \\n ~> ask~ run~"},
		{"given back", "pick b = if b then double else (\\n -> ask pid)\nmain _ = (pick true) 1", "\\n ~> ask~ main~ _t ~ 1"},
		{"a list that gives back the same", "same xs = xs\nmain _ = let f = match same [\\n -> ask pid]\n                when [g|_] -> g\n                when [] -> double\n        in f 1",
			"main~ \\n ~> ask~ f ~ 1"},
		{"a partial application", "add a b = a + ask pid + b\nmain _ = let _ = map (add 1) [1] in 0", "add~ ask~ main~ add~ map~"},
		{"try", "main _ = let _ = try (\\_ -> 1 / 0) in let _ = try (\\_ -> ask pid) in 0", "main~ \\_ ~> ask~ try~"},
		{"a local function that gets another one", "main _ =\n    let\n        twice f = f (f 1)\n    in twice double + twice (\\n -> ask pid)",
			"main~ twice~ f ~ 1 f ~ _t twice~ \\n ~> ask~ twice~"},
		{"a loop", "wait me n = if n == 0 then receive me else wait me (n - 1)\nmain _ = let _ = spawn (\\me -> wait me 3) in 0",
			"wait~ receive~ wait~ \\me ~> wait~"},
		{"two functions that use each other", "even f n = if n == 0 then f n else 1 + odd f (n - 1)\nodd f n = if n == 0 then 0 else 1 + even f (n - 1)\nmain _ = even double 4 + even (\\_ -> ask pid) 4",
			"even~ f ~ n odd~ odd~ even~ main~ \\_ ~> ask~ even~"},
		{"a method", "trait Source a where\n    next : a -> Int\n\nimpl Source Int where\n    next n = n\n\nimpl Source Bool where\n    next _ = ask pid\n\nboth a b = next a + next b\nmain _ = next 1 + both 1 true",
			"next~ Bool:next~ ask~ both~ Source_a.next~ Source_b.next~ main~ both~"},
		{"a constant", "start = ask pid\nmain _ = start", "start~ ask~"},
		{"a function in a function", "pair f g = (\\x -> g (f x), f)\nfirst p = match p when (f, _) -> f\nmain _ = first (pair double double) 1 + first (pair double (\\_ -> ask pid)) 1",
			"\\x ~> g ~ _t main~ \\_ ~> ask~ _t ~ 1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prog := ir.Shake(ir.Lower(checked(t, map[string]string{"Main": waitingStart + tt.code + "\n"}), false))
			if strings.Count(ir.ProgramToString(prog), "~") > 0 {
				t.Error("something waits before anybody has looked")
			}
			marked := ir.Waiting(prog)
			if err := ir.Verify(marked); err != nil {
				t.Error(err)
			}
			main := prog.Start.Sym.Module
			var got []string
			for _, d := range marked.Decls {
				switch d := d.(type) {
				case ir.DTrait:
					if d.Sym.Module != main {
						continue
					}
				case ir.DFuncs:
					if d.Funcs[0].Sym.Module != main || d.Funcs[0].Sym.Name == "ask" {
						continue
					}
				case ir.DConst:
					if d.Sym.Name == "pid" {
						continue
					}
				default:
					continue
				}
				got = append(got, tilded.FindAllString(ir.DeclToString(d), -1)...)
			}
			if strings.Join(got, " ") != tt.want {
				t.Errorf("got  %s\nwant %s\n%s", strings.Join(got, " "), tt.want, ir.ProgramToString(marked))
			}
		})
	}
}

// TestWaitingVersions checks that a function only exists twice if something needs both versions.
func TestWaitingVersions(t *testing.T) {
	for code, want := range map[string]int{
		"main _ = let _ = map double [1] in ask pid":                               1,
		"main _ = let _ = map (\\_ -> ask pid) [1] in 0":                           1,
		"main _ = let _ = map double [1] in let _ = map (\\_ -> ask pid) [1] in 0": 2,
		"main _ = let _ = map (\\_ -> 1) [1] in foldl (\\_ _ -> ask pid) 0 [1]":    1,
	} {
		marked := ir.Waiting(ir.Shake(ir.Lower(checked(t, map[string]string{"Main": waitingStart + code + "\n"}), false)))
		got := 0
		for _, d := range marked.Decls {
			if f, ok := d.(ir.DFuncs); ok && slices.ContainsFunc(f.Funcs, func(f *ir.Func) bool { return f.Sym.IsStd("List", "map") }) {
				got++
			}
		}
		if got != want {
			t.Errorf("%s: %d versions of map instead of %d", code, got, want)
		}
	}
}
