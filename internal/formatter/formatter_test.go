package formatter

import (
	"io/fs"
	"os"
	"path/filepath"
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
		"x = " + text + "  \n":                                   "x = " + text + "\n",
		"x =\n\t" + text + "\t\n\n\n\n\ny = 1":                   "x =\n    " + text + "\n\n\ny = 1\n",
		"x = html" + text + "\n":                                 "x = html" + text + "\n",
		"x = \"a\tb  \" \n":                                      "x = \"a\tb  \"\n",
		"x = \"\"\"\n${\n\tf   \n\n\n\n\ty}  \n\"\"\"  \n":       "x = \"\"\"\n${\n\tf   \n\n\n\n\ty}  \n\"\"\"\n",
		"x = 1 -- \"\"\"  \n\n\n\n\ny = 2 -- \"\"\"\n":           "x = 1 -- \"\"\"\n\n\ny = 2 -- \"\"\"\n",
		"x = \"\"\"\r\na  \r\n\"\"\"\r\ny = 1\r\n":               "x = \"\"\"\na  \n\"\"\"\ny = 1\n",
		"x = (\"a\t\",\t\"\"\"\n \n\"\"\",\t\"b\") \n -- \x00\n": "x = (\"a\t\",    \"\"\"\n \n\"\"\",    \"b\")\n -- \x00\n",
	} {
		if got := format(t, code); got != want {
			t.Errorf("%q becomes\n%q, want\n%q", code, got, want)
		}
	}
}

// Code that would mean something else, or that has a mistake, stays as it is.
func TestCannotFormat(t *testing.T) {
	for code, want := range map[string]string{
		"x = \"abc\n":  "string",
		"x = (1 +  \n": "missing",
		// The second line of the let is a part of the first one here, but would not be with spaces
		"f g =\n    let\n  \ta = g 1\n   \t\t2\n    in a\n":                    "",
		"f g h =\n    let\n     a = g\n\t\th\n    in a\n":                      "",
		"f a =\n  match a\n    when 1 ->\n        2\n\twhen _ ->\n        3\n": "",
	} {
		formatted, err := Format(code)
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %q, %v", code, formatted, err)
		}
		if err != nil {
			continue
		}
		before, _ := parser.Parse(code)
		if after, err := parser.Parse(formatted); err != nil || !same(before, after) {
			t.Errorf("%q becomes %q, which is another program (%v)", code, formatted, err)
		}
	}
}

// Every file of the repository means the same afterwards, also with tabs, and formatting it again changes nothing.
func TestAllFiles(t *testing.T) {
	n := 0
	for _, dir := range []string{"../stdlib/rexfiles", "../../examples", "../../conformance/cases"} {
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(path) != ".rex" {
				return err
			}
			data, _ := os.ReadFile(path)
			for _, code := range []string{string(data), strings.ReplaceAll(string(data), "\n    ", "\n\t"), strings.ReplaceAll(string(data), "\n", "\r\n")} {
				before, err := parser.Parse(strings.TrimPrefix(code, "\ufeff"))
				if err != nil {
					continue
				}
				n++
				formatted, err := Format(code)
				if err != nil {
					t.Errorf("%s: %v", path, err)
					continue
				}
				after, err := parser.Parse(strings.TrimPrefix(formatted, "\ufeff"))
				if err != nil || !same(before, after) {
					t.Errorf("%s: another program (%v)", path, err)
				}
				if again := format(t, formatted); again != formatted {
					t.Errorf("%s: changes again", path)
				}
			}
			return nil
		})
	}
	if n < 1000 {
		t.Errorf("only %d files", n)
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
		"the last one goes on": {
			"import Std:String (toUpper)\nimport Std:List (map,\n    filter)\n", "",
		},
		"one after a comment goes on": {
			"import Std:String (toUpper)\nimport Std:List (map, -- (one of them)\n    filter)\n", "",
		},
		"the names are in the next line": {
			"import Std:String (toUpper)\nimport Std:List\n    (map)\n", "",
		},
		"the alias is in the next line": {
			"import Std:String (toUpper)\nimport Std:List as\n    L\n", "",
		},
		"those after one that goes on": {
			"import Std:List (map,\n    filter)\nimport C (c)\nimport B (b)\n",
			"import Std:List (map,\n    filter)\nimport B (b)\nimport C (c)\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			want := tt.want
			if want == "" {
				want = tt.code
			}
			if got := format(t, tt.code); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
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
        when [-1 | rest] ->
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
