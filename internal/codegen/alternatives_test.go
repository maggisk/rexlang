package codegen_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// TestRandomAlternatives compares matches with alternatives in their patterns, a | b, with what the test works out
// itself: the first arm that matches, and in it the first alternative that does, say what the variables are.
func TestRandomAlternatives(t *testing.T) {
	const matches = 300
	var code, calls strings.Builder
	var want []string
	alternatives, withVariables := 0, 0
	for seed := range matches {
		g := &altGenerator{Rand: rand.New(rand.NewSource(int64(seed)))}
		of := []string{"T", "T", "(T, Int)", "[T]", "K", "Int", "R"}[g.Intn(7)]
		type arm struct {
			pat   altPattern
			shown []string
		}
		var arms []arm
		var body strings.Builder
		depth := 1 + 2*g.Intn(2) // flat patterns can become a switch in Go
		for i := range 2 + g.Intn(5) {
			vars := map[string]string{}
			for _, v := range []string{"n", "m", "t"}[:g.Intn(4)] {
				vars[v] = map[string]string{"n": "Int", "m": "Int", "t": "T"}[v]
			}
			pat, ok := g.pattern(of, vars, depth)
			if !ok {
				vars = nil
				pat, _ = g.pattern(of, nil, depth)
			}
			a := arm{pat: pat}
			result := fmt.Sprintf(`"%d`, i)
			for _, v := range []string{"n", "m", "t"} {
				if vars[v] != "" && g.Intn(4) > 0 { // others are not used
					a.shown = append(a.shown, v)
					result += fmt.Sprintf(" ${text%s %s}", vars[v], v)
				}
			}
			arms = append(arms, a)
			fmt.Fprintf(&body, "        when %s ->\n            %s\"\n", strings.TrimSuffix(strings.TrimPrefix(pat.rex(), "(~"), "~)"), result)
			alternatives += strings.Count(pat.rex(), "~|")
			if len(a.shown) > 0 && strings.Contains(pat.rex(), "~|") {
				withVariables++
			}
		}
		body.WriteString("        when _ ->\n            \"none\"\n")
		text := strings.NewReplacer("(~", "(", "~)", ")", "~|", "|").Replace(body.String())
		if g.Intn(2) == 0 {
			fmt.Fprintf(&code, "f%d value =\n    match value\n%s\n", seed, text)
		} else { // the match is not at the end
			fmt.Fprintf(&code, "f%d value =\n    let result = match value\n%s    in \"${result}\"\n\n", seed, text)
		}
		for range 12 {
			value := g.value(of, 3)
			result := "none"
			for i, a := range arms {
				vars := map[string]altValue{}
				if a.pat.matches(value, vars) {
					result = fmt.Sprint(i)
					for _, v := range a.shown {
						result += " " + vars[v].text()
					}
					break
				}
			}
			fmt.Fprintf(&calls, "        println \"%d: ${f%d %s}\"\n", seed, seed, value.rex())
			want = append(want, fmt.Sprintf("%d: %s", seed, result))
		}
	}
	if alternatives < matches || withVariables < matches/4 {
		t.Errorf("only %d alternatives, and %d arms that use variables of some", alternatives, withVariables)
	}
	program := `import Std:IO (println)

type T = A Int | B Int Int | C T Int | D | E [T] | F K R | G String Bool

type K = K1 | K2 | K3

type R = { k : K, i : Int, t : T }

textInt : Int -> String
textInt n = "${n}"

textT : T -> String
textT t =
    match t
        when A n ->
            "A(${n})"
        when B n m ->
            "B(${n},${m})"
        when C u n ->
            "C(${textT u},${n})"
        when D ->
            "D()"
        when E [] ->
            "E([])"
        when E [u] ->
            "E([${textT u}])"
        when E _ ->
            "E(more)"
        when F _ (R { i = n, t = u }) ->
            "F(${n},${textT u})"
        when G s _ ->
            "G(${s})"

` + code.String()
	// Several functions, because Go takes long for a large one
	lines := strings.SplitAfter(strings.TrimSuffix(calls.String(), "\n"), "\n")
	main := "main _ =\n    let\n"
	for i := 0; len(lines) > 0; i++ {
		n := min(100, len(lines))
		program += fmt.Sprintf("part%d () =\n    let\n%s\n    in ()\n\n", i, strings.TrimSuffix(strings.Join(lines[:n], ""), "\n"))
		main += fmt.Sprintf("        part%d ()\n", i)
		lines = lines[n:]
	}
	program += main + "    in 0\n"
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			_, out := run(t, program)
			got := strings.Split(strings.TrimSpace(out), "\n")
			for i, line := range want {
				if i >= len(got) || got[i] != line {
					name, _, _ := strings.Cut(line, ":")
					start := strings.Index(program, "f"+name+" value")
					end := strings.Index(program[start:], "\n\n")
					t.Fatalf("want %q, got %q for\n%s\nin\n%s", line, got[min(i, len(got)-1)], strings.Split(calls.String(), "\n")[i], program[start:start+end])
				}
			}
		})
	}
}

// altTypes has the types with the arguments of their constructors.
var altTypes = map[string]map[string][]string{
	"T":        {"A": {"Int"}, "B": {"Int", "Int"}, "C": {"T", "Int"}, "D": nil, "E": {"[T]"}, "F": {"K", "R"}, "G": {"String", "Bool"}},
	"K":        {"K1": nil, "K2": nil, "K3": nil},
	"R":        {"R": {"K", "Int", "T"}},
	"(T, Int)": {",": {"T", "Int"}},
	"[T]":      {"[]": nil, "::": {"T", "[T]"}},
	"Int":      {"0": nil, "1": nil, "2": nil},
	"String":   {`"a"`: nil, `"b"`: nil},
	"Bool":     {"true": nil, "false": nil},
}

type altValue struct {
	ctor string
	args []altValue
}

func (v altValue) rex() string {
	parts := make([]string, len(v.args))
	for i, a := range v.args {
		parts[i] = a.rex()
	}
	return altWritten(v.ctor, parts)
}

// text is what textInt or textT makes of a value.
func (v altValue) text() string {
	switch v.ctor {
	case "0", "1", "2":
		return v.ctor
	case "E":
		switch list := v.args[0]; {
		case list.ctor == "[]":
			return "E([])"
		case list.args[1].ctor == "[]":
			return "E([" + list.args[0].text() + "])"
		}
		return "E(more)"
	case "F":
		return "F(" + v.args[1].args[1].text() + "," + v.args[1].args[2].text() + ")"
	case "G":
		return "G(" + strings.Trim(v.args[0].ctor, `"`) + ")"
	}
	parts := make([]string, len(v.args))
	for i, a := range v.args {
		parts[i] = a.text()
	}
	return v.ctor + "(" + strings.Join(parts, ",") + ")"
}

// altWritten returns a value or a pattern, in parentheses if it needs them somewhere.
func altWritten(ctor string, args []string) string {
	switch ctor {
	case ",":
		return "(" + strings.Join(args, ", ") + ")"
	case "::":
		if inside, ok := strings.CutPrefix(args[1], "["); ok && inside == "]" {
			return "[" + args[0] + "]"
		} else if ok {
			return "[" + args[0] + ", " + inside
		}
		return "[" + args[0] + "|" + args[1] + "]"
	case "R":
		return fmt.Sprintf("(R { k = %s, i = %s, t = %s })", args[0], args[1], args[2])
	}
	if len(args) == 0 {
		return ctor
	}
	return "(" + ctor + " " + strings.Join(args, " ") + ")"
}

// altPattern is a variable, _, alternatives or a constructor.
type altPattern struct {
	name string // of a variable, or _
	alts []altPattern
	ctor string
	args []altPattern
}

// rex writes ~ next to what belongs to alternatives.
func (p altPattern) rex() string {
	var parts []string
	for _, part := range append(slices.Clone(p.alts), p.args...) {
		parts = append(parts, part.rex())
	}
	switch {
	case p.name != "":
		return p.name
	case p.alts != nil:
		return "(~" + strings.Join(parts, " ~| ") + "~)"
	}
	return altWritten(p.ctor, parts)
}

func (p altPattern) matches(v altValue, vars map[string]altValue) bool {
	if p.name != "" {
		vars[p.name] = v
		return true
	}
	if p.alts != nil {
		return slices.ContainsFunc(p.alts, func(alt altPattern) bool { return alt.matches(v, vars) })
	}
	if p.ctor != v.ctor {
		return false
	}
	for i, arg := range p.args {
		if !arg.matches(v.args[i], vars) {
			return false
		}
	}
	return true
}

type altGenerator struct{ *rand.Rand }

func (g *altGenerator) ctor(of string, depth int) string {
	var names []string
	for name, args := range altTypes[of] {
		if depth > 0 || len(args) == 0 || of == "R" || of == "(T, Int)" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names[g.Intn(len(names))]
}

func (g *altGenerator) value(of string, depth int) altValue {
	v := altValue{ctor: g.ctor(of, depth)}
	for _, arg := range altTypes[of][v.ctor] {
		v.args = append(v.args, g.value(arg, depth-1))
	}
	return v
}

// pattern returns a pattern that has all of vars, which has their types.
func (g *altGenerator) pattern(of string, vars map[string]string, depth int) (altPattern, bool) {
	if len(vars) == 0 && g.Intn(4) == 0 || depth < 0 {
		return altPattern{name: "_"}, len(vars) == 0
	}
	if len(vars) == 1 && g.Intn(2) == 0 {
		for name, ty := range vars {
			if ty == of {
				return altPattern{name: name}, true
			}
		}
	}
	if depth > 0 && g.Intn(3) == 0 {
		or := altPattern{}
		for range 2 + g.Intn(2) {
			alt, ok := g.pattern(of, vars, depth-1)
			if !ok {
				return altPattern{}, false
			}
			if alt.alts != nil {
				or.alts = append(or.alts, alt.alts...)
			} else {
				or.alts = append(or.alts, alt)
			}
		}
		return or, true
	}
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	slices.Sort(names)
	for range 20 {
		p := altPattern{ctor: g.ctor(of, depth)}
		types := altTypes[of][p.ctor]
		if len(types) == 0 {
			if len(vars) == 0 {
				return p, true
			}
			continue
		}
		each := make([]map[string]string, len(types))
		for i := range each {
			each[i] = map[string]string{}
		}
		for _, name := range names {
			each[g.Intn(len(types))][name] = vars[name]
		}
		all := true
		for i, ty := range types {
			arg, ok := g.pattern(ty, each[i], depth-1)
			all = all && ok
			p.args = append(p.args, arg)
		}
		if all && !slices.ContainsFunc(p.args[1:], func(arg altPattern) bool { return p.ctor == "::" && arg.alts != nil }) {
			return p, true
		}
	}
	return altPattern{name: "_"}, len(vars) == 0
}
