package conformance

import (
	"fmt"
	"maps"
	"math/rand"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// scopes generates random expressions in which the same few names are defined
// over and over, and works out their values.
type scopes struct{ r *rand.Rand }

// names are the local names. Some are also imported, defined at top level, part
// of the Prelude, or used by the generated code.
var names = []string{"x", "y", "x_1", "top", "imported", "show", "not", "func", "rex_not", "_t"}

func (s scopes) name() string { return names[s.r.Intn(len(names))] }

// expr returns an expression and its value. env has the values of the names that
// are visible.
func (s scopes) expr(env map[string]int, depth int) (string, int) {
	with := func(values ...any) map[string]int {
		inner := maps.Clone(env)
		for i := 0; i < len(values); i += 2 {
			inner[values[i].(string)] = values[i+1].(int)
		}
		return inner
	}
	// body uses the names it can see, because Go wants that (plan step 3)
	body := func(inner map[string]int, used ...string) (string, int) {
		text, value := s.expr(inner, depth-1)
		for _, name := range used {
			text = fmt.Sprintf("%s + %s", name, text)
			value += inner[name]
		}
		return "(" + text + ")", value
	}
	kind := s.r.Intn(8)
	if depth == 0 {
		kind = s.r.Intn(2)
	}
	switch kind {
	case 0:
		n := s.r.Intn(10)
		return fmt.Sprint(n), n
	case 1:
		visible := slices.Sorted(maps.Keys(env))
		name := visible[s.r.Intn(len(visible))]
		return name, env[name]
	case 2:
		a, x := s.expr(env, depth-1)
		b, y := s.expr(env, depth-1)
		return fmt.Sprintf("(%s + %s)", a, b), x + y
	}
	v, w := s.name(), s.name()
	a, x := s.expr(env, depth-1)
	switch kind {
	case 3:
		b, y := body(with(v, x), v)
		return fmt.Sprintf("(let %s = %s in %s)", v, a, b), y
	case 4:
		b, y := body(with(v, x), v)
		return fmt.Sprintf(`((\%s -> %s) %s)`, v, b, a), y
	case 5:
		b, y := body(with(v, x), v)
		return fmt.Sprintf("(match %s when %s -> %s)", a, v, b), y
	case 6:
		// The name of the function is not visible in its body
		b, y := s.expr(with(w, x), depth-1)
		return fmt.Sprintf("((let %s %s = %s in %s) %s)", v, w, b, v, a), y
	}
	if v == w {
		w = "other"
	}
	b, y := s.expr(env, depth-1)
	c, z := body(with(v, x, w, y), v, w)
	return fmt.Sprintf("(let (%s, %s) = (%s, %s) in %s)", v, w, a, b, c), z
}

// TestScopes compares what programs full of repeated names print with what they
// mean.
func TestScopes(t *testing.T) {
	const count = 150
	for seed := range int64(2) {
		s := scopes{rand.New(rand.NewSource(seed))}
		env := map[string]int{"top": 100, "x": 200, "imported": 300}
		var definitions, prints strings.Builder
		var want strings.Builder
		for i := range count {
			text, value := s.expr(env, 5)
			fmt.Fprintf(&definitions, "value%d _ = %s\n\n", i, text)
			fmt.Fprintf(&prints, "        _ = println \"%d: ${value%d ()}\"\n", i, i)
			fmt.Fprintf(&want, "%d: %d\n", i, value)
		}
		files := map[string]string{
			"src/Main.rex": "import Std:IO (println)\nimport Lib (imported)\n\ntop = 100\n\nx = 200\n\n" + definitions.String() +
				"export\nmain _ =\n    let\n" + prints.String() + "    in 0\n",
			"src/Lib.rex": "export\nimported = 300\n\ntop = 1\n",
		}
		for _, target := range targets {
			t.Run(fmt.Sprintf("%d/%s", seed, target), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				for name, text := range files {
					writeFile(t, filepath.Join(dir, name), text)
				}
				compiled, program := compile(t, dir, target, "src/Main.rex")
				if compiled.exit != 0 {
					t.Fatalf("does not compile: %s", compiled)
				}
				got := strings.Split(run(t, dir, runTimeout, program[0], program[1:]...).stdout, "\n")
				for i, line := range strings.Split(want.String(), "\n") {
					if i >= len(got) || got[i] != line {
						source := strings.Split(files["src/Main.rex"], "\n")[7+2*i+2]
						t.Fatalf("got %v, want %s\n%s", got[min(i, len(got)-1)], line, source)
					}
				}
			})
		}
	}
}
