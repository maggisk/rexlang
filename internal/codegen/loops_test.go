package codegen_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// TestRandomLoops runs random programs of functions that call each other at their end, at
// top level and inside of each other, and compares the result with what the generator works
// out. Each function changes its arguments, uses what is around it, and can add a function to
// a list that remembers the values of its round.
//
// One half of the programs only has calls at the end. They make so many that a program which
// uses stack for them would stop, at least in JavaScript. Some of their local functions are
// also used as a value, but only in a few rounds. The other programs call functions elsewhere
// and pass them on in any round.
func TestRandomLoops(t *testing.T) {
	const programs = 60
	var code, calls strings.Builder
	var want []string
	for seed := range programs {
		g := &loopGenerator{Rand: rand.New(rand.NewSource(int64(seed))), prefix: fmt.Sprint(seed), onlyAtEnd: seed%2 == 0}
		rounds := 60
		if g.onlyAtEnd {
			rounds = 30000
		}
		start, run := g.program(&code)
		fmt.Fprintf(&calls, "        _ = println \"%d: ${%s %d 1 2 []}\"\n", seed, start, rounds)
		want = append(want, fmt.Sprintf("%d: %d", seed, run(loopArgs{n: rounds, a: 1, b: 2})))
	}
	program := `import Std:IO (println)

-- adds up what the functions return, the last one first
done fs sum =
    match fs
        when [] ->
            sum
        when [f|rest] ->
            done rest ((sum * 31 + f 1) % 1000003)

passed f n a b fs = f n a b fs

` + code.String() + "export\nmain _ =\n    let\n" + calls.String() + "    in 0\n"
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		t.Run(target, func(t *testing.T) {
			_, out := run(t, program)
			got := strings.Split(strings.TrimSpace(out), "\n")
			for i, line := range want {
				if i >= len(got) || got[i] != line {
					t.Fatalf("want %q, got %s\nin\n%s", line, strings.Join(got[min(i, len(got)):min(i+3, len(got))], "\n"), functionsOf(code.String(), i))
				}
			}
		})
	}
}

// functionsOf returns the functions of one program.
func functionsOf(code string, program int) string {
	var own []string
	for _, f := range strings.Split(code, "\n\n") {
		if strings.HasPrefix(f, fmt.Sprintf("t%d_", program)) {
			own = append(own, f)
		}
	}
	return strings.Join(own, "\n\n")
}

// loopArgs is what every function gets: how many rounds are left, two numbers, and functions
// that remember something.
type loopArgs struct {
	n, a, b int
	fs      *remembered
}

// remembered is a list of functions \z -> z * times + plus.
type remembered struct {
	times, plus int
	rest        *remembered
}

// loopScope has the values of variables and functions by name, as they are at one place.
type loopScope struct {
	name  string
	value int
	fs    *remembered
	run   func(loopArgs) int
	outer *loopScope
}

func (s *loopScope) find(name string) *loopScope {
	for s.name != name {
		s = s.outer
	}
	return s
}

type (
	loopExpr struct {
		code string
		eval func(*loopScope) int
	}
	// loopNames are the names that code can use: numbers, and functions
	loopNames struct {
		numbers, funcs []string
		n, fs          string // of the innermost function
	}
	loopGenerator struct {
		*rand.Rand
		prefix    string
		names     int
		onlyAtEnd bool
	}
)

func (g *loopGenerator) name(kind string) string {
	g.names++
	return fmt.Sprintf("%s%d", kind, g.names)
}

func oneOf[T any](g *loopGenerator, from []T) T { return from[g.Intn(len(from))] }

// program writes a few functions and returns the name of the first one.
func (g *loopGenerator) program(code *strings.Builder) (string, func(loopArgs) int) {
	top := &loopScope{}
	var names []string
	for i := range 1 + g.Intn(4) {
		names = append(names, fmt.Sprintf("t%s_%d", g.prefix, i))
	}
	for _, name := range names {
		params, body := g.function(loopNames{funcs: names}, 5, 1)
		fmt.Fprintf(code, "%s %s =\n%s\n\n", name, params, body.code)
		top = &loopScope{name: name, outer: top}
		scope := top
		scope.run = func(args loopArgs) int { return runLoop(params, body, args, top) }
	}
	return names[0], top.find(names[0]).run
}

func runLoop(params string, body loopExpr, args loopArgs, scope *loopScope) int {
	p := strings.Fields(params)
	scope = &loopScope{name: p[0], value: args.n, outer: scope}
	scope = &loopScope{name: p[1], value: args.a, outer: scope}
	scope = &loopScope{name: p[2], value: args.b, outer: scope}
	return body.eval(&loopScope{name: p[3], fs: args.fs, outer: scope})
}

// function returns the parameters and the body of a function that stops after some rounds.
func (g *loopGenerator) function(around loopNames, size, indent int) (string, loopExpr) {
	n, a, b, fs := g.name("n"), g.name("a"), g.name("b"), g.name("fs")
	inside := loopNames{numbers: append(slices.Clone(around.numbers), a, b), funcs: around.funcs, n: n, fs: fs}
	pad := strings.Repeat("    ", indent)
	result := g.number(inside)
	body := g.end(inside, size, indent+1)
	code := fmt.Sprintf("%sif %s <= 0 then\n%s    done %s (%s)\n%selse\n%s", pad, n, pad, fs, result.code, pad, body.code)
	return strings.Join([]string{n, a, b, fs}, " "), loopExpr{code, func(s *loopScope) int {
		if s.find(n).value > 0 {
			return body.eval(s)
		}
		sum := result.eval(s)
		for f := s.find(fs).fs; f != nil; f = f.rest {
			sum = (sum*31 + f.times + f.plus) % 1000003
		}
		return sum
	}}
}

// number returns an expression for a small number.
func (g *loopGenerator) number(names loopNames) loopExpr {
	x, y, k := oneOf(g, names.numbers), oneOf(g, names.numbers), g.Intn(7)
	return loopExpr{fmt.Sprintf("(%s * %d + %s + 1) %% 101", x, k, y), func(s *loopScope) int {
		return (s.find(x).value*k + s.find(y).value + 1) % 101
	}}
}

// end returns code for the end of a function.
func (g *loopGenerator) end(names loopNames, size, indent int) loopExpr {
	pad := strings.Repeat("    ", indent)
	kind := g.Intn(10)
	if size <= 0 {
		kind = 0
	}
	switch {
	case kind < 2:
		return g.call(names, pad)
	case kind < 5:
		x, m := oneOf(g, names.numbers), 2+g.Intn(3)
		then, other := g.end(names, size-1, indent+1), g.end(names, size-1, indent+1)
		return loopExpr{fmt.Sprintf("%sif %s %% %d == 0 then\n%s\n%selse\n%s", pad, x, m, then.code, pad, other.code), func(s *loopScope) int {
			if s.find(x).value%m == 0 {
				return then.eval(s)
			}
			return other.eval(s)
		}}
	case kind == 5:
		x, value := g.name("x"), g.number(names)
		inside := names
		inside.numbers = append(slices.Clone(names.numbers), x)
		rest := g.end(inside, size-1, indent)
		return loopExpr{fmt.Sprintf("%slet %s = %s\n%sin\n%s", pad, x, value.code, pad, rest.code), func(s *loopScope) int {
			return rest.eval(&loopScope{name: x, value: value.eval(s), outer: s})
		}}
	}
	// One local function that does not use itself, or some that can use each other
	count, keyword := 1, "let"
	if kind > 6 {
		count, keyword = 1+g.Intn(2), "let rec"
	}
	var funcs []string
	for range count {
		funcs = append(funcs, g.name("h"))
	}
	after := names
	after.funcs = append(slices.Clone(names.funcs), funcs...)
	inside := after
	if keyword == "let" {
		inside = names
	}
	code := pad + keyword + "\n"
	params, bodies := make([]string, count), make([]loopExpr, count)
	for i, f := range funcs {
		params[i], bodies[i] = g.function(inside, size-2, indent+2)
		and := ""
		if i > 0 {
			and = "and "
		}
		code += fmt.Sprintf("%s    %s%s %s =\n%s\n", pad, and, f, params[i], bodies[i].code)
	}
	rest := g.end(after, size-1, indent)
	return loopExpr{code + pad + "in\n" + rest.code, func(s *loopScope) int {
		scope := s
		for i, f := range funcs {
			scope = &loopScope{name: f, outer: scope, run: func(args loopArgs) int { return runLoop(params[i], bodies[i], args, scope) }}
		}
		return rest.eval(scope)
	}}
}

// call returns a call for the end of a function. In some programs that is not really the
// end, or the function is passed on.
func (g *loopGenerator) call(names loopNames, pad string) loopExpr {
	f, a, b := oneOf(g, names.funcs), g.number(names), g.number(names)
	fsCode, remembers := names.fs, g.Intn(3) == 0
	times, plus := oneOf(g, names.numbers), g.number(names)
	if remembers {
		fsCode = fmt.Sprintf("((\\z -> z * %s + (%s)) :: %s)", times, plus.code, names.fs)
	}
	code, add := fmt.Sprintf("%s (%s - 1) (%s) (%s) %s", f, names.n, a.code, b.code, fsCode), 0
	if g.onlyAtEnd {
		if strings.HasPrefix(f, "h") && g.Intn(3) == 0 {
			code = fmt.Sprintf("if %s %% 10007 == 0 then passed %s else %s", names.n, code, code)
		}
	} else {
		switch g.Intn(6) {
		case 0:
			code, add = code+" + 1", 1
		case 1:
			code = "passed " + code
		}
	}
	return loopExpr{pad + code, func(s *loopScope) int {
		fs := s.find(names.fs).fs
		if remembers {
			fs = &remembered{s.find(times).value, plus.eval(s), fs}
		}
		return s.find(f).run(loopArgs{s.find(names.n).value - 1, a.eval(s), b.eval(s), fs}) + add
	}}
}
