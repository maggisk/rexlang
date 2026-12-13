package codegen_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// many returns n texts with a separator between them. %d in the text is the number of each.
func many(n int, text, separator string) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = strings.ReplaceAll(text, "%d", fmt.Sprint(i))
	}
	return strings.Join(parts, separator)
}

// Types and functions can have any number of parts.
func TestManyParts(t *testing.T) {
	const large = 300
	code := "import Std:IO (println)\nimport Std:List (length)\nimport Std:String as S\n\n" +
		"type Record = { " + many(large, "x%d : Int", ", ") + ", last : String }\n\n" +
		"type Wide a = Wide " + many(large, "Int", " ") + " a | Narrow\n\n" +
		"type Many = " + many(large, "A%d Int | B%d", " | ") + "\n\n" +
		"type Enum = " + many(large, "E%d", " | ") + "\n\n" +
		"type Nobody = {}\n\n" +
		"record = Record { " + many(large, "x%d = %d", ", ") + ", last = \"z\" }\n\n" +
		"changed = { record | x7 = 70, last = \"y\" }\n\n" +
		"wide x = Wide " + many(large, "%d", " ") + " x\n\n" +
		"lastOf w =\n    match w\n        when Wide " + many(large, "_", " ") + " x ->\n            [x]\n        when Narrow ->\n            []\n\n" +
		"tuple = (" + many(40, "%d", ", ") + ", \"t\")\n\n" +
		"lastInTuple t =\n    match t\n        when (" + many(40, "_", ", ") + ", x) ->\n            x\n\n" +
		"adds " + many(large, "a%d", " ") + " = " + many(large, "a%d", " + ") + "\n\n" +
		"number m =\n    match m\n" + many(large, "        when A%d n ->\n            n + %d\n        when B%d ->\n            -%d\n", "") + "\n" +
		"isLate e =\n    match e\n" + many(large/2, "        when E%d ->\n            false\n", "") + "        when _ ->\n            true\n\n" +
		"word n =\n    match n\n" + many(large, "        when %d ->\n            \"w%d\"\n", "") + "        when _ ->\n            \"more\"\n\n" +
		"back s =\n    match s\n" + many(large, "        when \"w%d\" ->\n            %d\n", "") + "        when _ ->\n            0 - 1\n\n" +
		"size x = S.length \"${x}\"\n\n" +
		`export
main _ =
    let
        _ = println "${record.x299} ${changed.x7} ${changed.last} ${record == changed} ${record < changed} ${size record}"
        _ = println "${lastOf (wide "a")} ${lastOf (wide 1.5)} ${wide 1 == wide 1} ${wide 1 < Narrow} ${size (wide 1)}"
        _ = println "${lastInTuple tuple} ${tuple == tuple} ${size tuple}"
        _ = println "${adds ` + many(large, "%d", " ") + `}"
        _ = println "${number (A250 5)} ${number B299} ${number (A0 1)} ${A299 1 > A299 0} ${B5 < A200 1} ${A7 1 == B7} ${B299}"
        _ = println "${isLate E149} ${isLate E150} ${E299 > E298} ${E17 == E17} ${[E1, E299]}"
        _ = println "${word 299} ${word 300} ${back (word 123)} ${back "x"}"
    in 0
`
	want := []string{
		"299 70 y false true 3399",
		"[a] [1.5] true true 1096",
		"t true 153",
		"44850",
		"255 -299 1 true true false B299",
		"false true true true [E1, E299]",
		"w299 more 123 -1",
	}
	for target, run := range map[string]func(*testing.T, string) (int, string){"native": runGo, "browser": runJS} {
		t.Run(target, func(t *testing.T) {
			_, out := run(t, code)
			got := strings.Split(strings.TrimSpace(out), "\n")
			for i, line := range want {
				if i >= len(got) || got[i] != line {
					t.Errorf("want %q, got %.300q", line, strings.Join(got[min(i, len(got)):min(i+1, len(got))], ""))
				}
			}
		})
	}
}

// A long literal list takes Go about as long as one of numbers, whatever is in it. If it was code that
// makes each value, it would take several times as long as all of this is allowed to.
func TestLongLiteralLists(t *testing.T) {
	const n = 4000
	code := "import Std:IO (println)\nimport Std:List (length, foldl, map, range)\nimport Std:Maybe (Maybe, Just, Nothing)\n\n" +
		"type Item = { id : Int, name : String, at : (Float, Color) }\n\ntype Color = Red | Green Int\n\n" +
		"items = [" + many(n, `Item { id = %d, name = "n%d", at = (-%d.5, Green %d) }`, ", ") + "]\n\n" +
		"pairs = [" + many(n, `(%d, [Just "t%d", Nothing], Red)`, ", ") + "]\n\n" +
		"around x = [" + many(n, `(x, %d)`, ", ") + "]\n\n" +
		"calls x = [" + many(50, `add x %d, %d`, ", ") + "]\n\n" +
		// The functions in this list use the list
		"steps n = if n == 0 then [] else second n [" + many(40, `(%d, steps)`, ", ") + "]\n\n" + `add a b = a + b

second n all =
    match all
        when [_, (k, f)|_] ->
            k :: f (n - 1)
        when _ ->
            []

first p =
    match p
        when (_, n) ->
            n

sumOfPairs sum p =
    match p
        when (n, [(Just _), Nothing], Red) ->
            sum + n
        when _ ->
            0

price sum item =
    match item.at
        when (x, Green n) ->
            sum + x * 2.0 + x / x - x + 0.0
        when _ ->
            0.0

export
main _ =
    let
        _ = println "${foldl (\sum i -> sum + i.id) 0 items} ${foldl price 0.0 items}"
        _ = println "${foldl sumOfPairs 0 pairs} ${length pairs} ${map first (around "a") == range 0 4000}"
        _ = println "${foldl (\sum p -> sum + first p) 0 (around "a")} ${foldl add 0 (calls 1)} ${steps 3}"
    in 0
`
	start := time.Now()
	_, native := runGo(t, code)
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("it took %v", took)
	}
	_, browser := runJS(t, code)
	const sum = n * (n - 1) / 2
	want := fmt.Sprintf("%d %d.0\n%d %d true\n%d %d [1, 1, 1]\n", sum, -(sum+n/2)+n, sum, n, sum, 50+2*(50*49/2))
	if native != want || browser != want {
		t.Errorf("want %s\nnative: %s\nbrowser: %s", want, native, browser)
	}
}
