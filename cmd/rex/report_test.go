package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
)

func printed(err error) string {
	var out strings.Builder
	printErrorTo(&out, err)
	return out.String()
}

// The part of the line that is wrong is underlined.
func TestErrorMarksItsPlace(t *testing.T) {
	at := func(line, from, to int32) diag.Span {
		return diag.Span{Line: line, Col: from, EndLine: line, EndCol: to}
	}
	for _, tt := range []struct {
		name string
		err  diag.Diagnostic
		want string
	}{
		{"a part of the line", diag.Diagnostic{Kind: "Type error", Msg: "no", File: "a.rex", Line: 2, At: at(2, 9, 12), Source: "x = 1 + \"a\""},
			"\n-- TYPE ERROR ── a.rex:2:9 \n\nno\n\n     2| x = 1 + \"a\"\n      |         ^^^\n\n"},
		{"behind a tab", diag.Diagnostic{Kind: "Type error", Msg: "no", File: "a.rex", Line: 12345, At: at(12345, 3, 4), Source: "\té1"},
			"\n-- TYPE ERROR ── a.rex:12345:3 \n\nno\n\n  12345| \té1\n       | \t ^\n\n"},
		{"all of the line", diag.Diagnostic{Kind: "Type error", Msg: "no", File: "a.rex", Line: 2, Source: "  x = 1"},
			"\n-- TYPE ERROR ── a.rex:2:3 \n\nno\n\n     2|   x = 1\n      |   ^^^^^\n\n"},
		{"an empty line", diag.Diagnostic{Kind: "Parse error", Msg: "no", File: "a.rex", Line: 2},
			"\n-- PARSE ERROR ── a.rex:2 \n\nno\n\n     2| \n\n"},
		{"no line", diag.Diagnostic{Kind: "Error", Msg: "no\n", File: "a.rex"}, "\n-- ERROR ── a.rex \n\nno\n\n"},
		{"no file", diag.Diagnostic{Kind: "Error", Msg: "no"}, "\n-- ERROR \n\nno\n\n"},
	} {
		if got := printed(&tt.err); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
}

func TestNotTooManyErrors(t *testing.T) {
	some := func(n int) error {
		var errs []*diag.Diagnostic
		for i := range n {
			errs = append(errs, diag.Errorf("Error", 0, "mistake %d.", i+1))
		}
		return diag.Together(errs)
	}
	for n, end := range map[int]string{
		10: "mistake 10.\n\n",
		11: "mistake 10.\n\nThere is 1 more error.\n",
		15: "mistake 10.\n\nThere are 5 more errors.\n",
	} {
		got := printed(some(n))
		if count := strings.Count(got, "-- ERROR"); count != 10 || !strings.HasSuffix(got, end) {
			t.Errorf("%d errors: printed %d: %s", n, count, got)
		}
	}
}

// One run shows every mistake that has nothing to do with the others, in all modules.
func TestAllErrorsInOneRun(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"rex.toml":     "[package]\nname = \"app\"\n",
		"src/A.rex":    "export\na : Int\na = \"\"\n",
		"src/B.rex":    "export\nb : Int\nb = 1 + \"\"\n",
		"src/Main.rex": "import A (a)\nimport B (b)\n\nmain _ = a + b\n",
		"src/Two.rex":  "f = not 1\n\ng = f\n\nh = 2 |> not\n",
	})
	r := rex(t, dir, "src/Main.rex")
	for _, want := range []string{"── src/A.rex:3:5", "── src/B.rex:3:9"} {
		if r.exit != 1 || strings.Count(r.stderr, "── ") != 2 || !strings.Contains(r.stderr, want) {
			t.Errorf("want %s, got %s", want, fmt.Sprintf("%+v", r))
		}
	}
	r = rex(t, dir, "--types", "src/Two.rex")
	for _, want := range []string{"── src/Two.rex:1:9", "── src/Two.rex:5:5"} {
		if strings.Count(r.stderr, "── ") != 2 || !strings.Contains(r.stderr, want) {
			t.Errorf("want %s, got %s", want, r.stderr)
		}
	}
}
