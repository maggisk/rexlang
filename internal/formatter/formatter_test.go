package formatter

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/parser"
)

func format(t *testing.T, code string) string {
	t.Helper()
	formatted, err := Format(code)
	if err != nil {
		t.Fatalf("%v in:\n%s", err, code)
	}
	return formatted
}

// What is in a string is part of the program.
func TestStringsStay(t *testing.T) {
	const text = "\"\"\"\nimport b\nimport a\n\n\n\n\ttab   \n  é🎈 \"quote\"   \n\"\"\""
	for code, want := range map[string]string{
		"x = " + text + "  \n":                                  "x = " + text + "\n",
		"x =\n\t" + text + "\t\n\n\n\n\ny = 1":                  "x =\n    " + text + "\n\n\ny = 1\n",
		"x = html" + text + "\n":                                "x = html " + text + "\n",
		"x = \"a\tb  \" \n":                                     "x = \"a\tb  \"\n",
		"x = \"\"\"\n${\n\tf   \n\n\n\n\ty}  \n\"\"\"  \n":      "x = \"\"\"\n${\n\tf   \n\n\n\n\ty}  \n\"\"\"\n",
		"x = 1 -- \"\"\"  \n\n\n\n\ny = 2 -- \"\"\"\n":          "x = 1 -- \"\"\"\n\n\ny = 2 -- \"\"\"\n",
		"x = \"\"\"\r\na  \r\n\"\"\"\r\ny = 1\r\n":              "x = \"\"\"\na  \n\"\"\"\ny = 1\n",
		"x = (\"a\t\",\t\"\"\"\n \n\"\"\",\t\"b\") \n-- \x00\n": "x = (\"a\t\", \"\"\"\n \n\"\"\", \"b\")\n-- \x00\n",
	} {
		if got := format(t, code); got != want {
			t.Errorf("%q becomes\n%q, want\n%q", code, got, want)
		}
	}
}

// Code that has a mistake stays as it is. Tabs are no problem, whatever an editor makes of them.
func TestMistakesAndTabs(t *testing.T) {
	for code, want := range map[string]string{"x = \"abc\n": "string", "x = (1 +  \n": "missing"} {
		if formatted, err := Format(code); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q, %v", code, formatted, err)
		}
	}
	for code, want := range map[string]string{
		"f g =\n    let\n  \ta = g 1\n   \t\t2\n    in a\n":                "f g =\n    let\n        a =\n            g\n                1\n                2\n    in a\n",
		"f a =\n  match a\n    when 1 ->\n        2\n    when _ ->\n\t3\n": "f a =\n    match a\n        when 1 ->\n            2\n        when _ ->\n            3\n",
	} {
		if got := format(t, code); got != want {
			t.Errorf("%q becomes\n%s", code, got)
		}
	}
}

func TestSame(t *testing.T) {
	parse := func(code string) []ast.Expr {
		e, err := parser.Parse(code)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	const code = "import A (a)\nimport B (b)\n\nf x = x + 1\n"
	for other, want := range map[string]bool{
		"import B (b)\nimport A (a)\n\n\nf x =\n  x   + 1\n":   true,
		"import A (a)\nimport B (c)\n\nf x = x + 1\n":          false,
		"import A (a)\n\nf x = x + 1\n":                        false,
		"import A (a)\nimport B (b)\n\nf x = x + 2\n":          false,
		"import A (a)\nimport B (b)\n\nf y = y + 1\n":          false,
		"import A (a)\nimport B (b)\n\nf x = x + 1\n\ng = 1\n": false,
	} {
		if got := same(parse(code), parse(other)); got != want {
			t.Errorf("%q: %v", other, got)
		}
	}
}

func TestSortImports(t *testing.T) {
	for name, tt := range map[string]struct{ code, want string }{
		"in order": {
			"import Std:String (toUpper)\nimport Std:List as L\nimport A (b, C) -- (for C\n",
			"import A (b, C) -- (for C\nimport Std:List as L\nimport Std:String (toUpper)\n",
		},
		"after a byte order mark": {
			"\ufeffimport Std:List as L\nimport A (b)\n", "\ufeffimport A (b)\nimport Std:List as L\n",
		},
		"one takes several lines": {
			"import Std:String (toUpper)\nimport Std:List (map, -- (one of them)\n    filter)\nimport B as\n    C\n",
			"import B as C\nimport Std:List (\n    map, -- (one of them)\n    filter,\n)\nimport Std:String (toUpper)\n",
		},
		"a blank line and a comment": {
			"import D (d)\nimport C (c)\n\nimport B (b)\n-- why\nimport A (a)\n", "import C (c)\nimport D (d)\n\nimport B (b)\n-- why\nimport A (a)\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := format(t, tt.code); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// The formatter leaves code as it is that already has this form, and what it makes of other code too.
func TestSmallSyntaxStays(t *testing.T) {
	const code = `f x =
    let
        g : a -> String
        g _ = "\u{e9} \u{24}{x}"

        Task { name = n, size = -1.5e-3 } = x
        Point { x = a } <- (point x).at
    in
    match (a, 1e5)
        when (-1, _) ->
            (g x).name
        when [-1|rest] ->
            ""

h _ =
    let rec
        even : Int -> Bool
        even n = n == 0 || odd (n - 1)
    and
        odd : Int -> Bool
        odd n = n != 0 && even (n - 1)
    in even 2
`
	if got := format(t, code); got != code {
		t.Errorf("got:\n%s\nwant:\n%s", got, code)
	}
	untidy := strings.ReplaceAll(strings.ReplaceAll(code, "    ", "\t"), "\n\n", "  \n\n\n\n\n")
	once := format(t, untidy)
	if twice := format(t, once); twice != once {
		t.Errorf("once:\n%s\ntwice:\n%s", once, twice)
	}
}
