package compile

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
)

// errorsIn checks a program that starts with the module Main and returns its errors, as
// "Main 3 [the marked part]".
func errorsIn(t *testing.T, sources map[string]string, purpose Purpose) (places []string, errs []*diag.Diagnostic) {
	dir := t.TempDir()
	path := func(module string) string { return filepath.Join(dir, "src", module+".rex") }
	files := map[string]string{filepath.Join(dir, "rex.toml"): "[package]\nname = \"app\"\n"}
	for module, text := range sources {
		files[path(module)] = text
	}
	for file, text := range files {
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := Check(Options{Path: path("Main"), Target: "native", For: purpose})
	if err == nil {
		return nil, nil
	}
	errs = diag.All(err)
	for _, d := range errs {
		name := ""
		for module := range sources {
			if path(module) == d.Path {
				name = module
			}
		}
		from, to := d.Marked()
		places = append(places, fmt.Sprintf("%s %d [%s]", name, d.Line, string([]rune(d.Source)[from:to])))
	}
	return places, errs
}

// Each error marks the part of the line that it is about.
func TestErrorsMarkAPlace(t *testing.T) {
	tests := []struct {
		name, code, want string
	}{
		// The parser
		{"a token that cannot stand there", "f x = )\n", "1 [)]"},
		{"a bracket that is not closed", "f x = [x, 1\n\ng = 2\n", "1 [1]"},
		{"a character that is none", "f x = x ` 1\n", "1 [`]"},
		{"no declaration", "1 + 2\n", "1 [1 + 2]"},
		{"an arm that is not indented", "f x =\n    match x\n        when 1 ->\n        2\n", "4 [2]"},
		{"a string without an end", "f x =\n    \"abc\n\ng = \"a\"\n", "2 [\"abc]"},
		{"lines of a string without an end", "f x =\n    \"\"\"abc\n    def\n", "2 [\"\"\"abc]"},
		{"a template without an end", "f x =\n    html`abc\n    def\n", "2 [html`abc]"},
		{"a ${ without an end", "f x =\n    \"abc ${x\"\n", "2 [${x\"]"},
		{"a string in a ${ without an end", "f x =\n    \"abc ${g \"x}\n\n\"\n", "2 [${g \"x}]"},

		// Names
		{"an unknown name", "f x = x + yy\n", "1 [yy]"},
		{"an unknown name in a string", "f x = \"é ${x} ${yy}\"\n", "1 [yy]"},
		{"an unknown name in lines of a string", "f x = \"\"\"\n  a\n  b ${x}\n  c ${yy} d\n\"\"\"\n", "4 [yy]"},
		{"an unknown module", "f x = x + L.sum [1]\n", "1 [L.sum]"},
		{"an unknown constructor", "f x = Foo x\n", "1 [Foo]"},
		{"an unknown constructor in a pattern", "f x =\n    match x\n        when (1, Foo) ->\n            2\n", "3 [Foo]"},
		{"an unknown type", "f : Int -> [Strin]\nf x = []\n", "1 [Strin]"},
		{"an unknown type with arguments", "f : Int -> Mayb Int\nf x = f x\n", "1 [Mayb]"},
		{"an unknown type in a type", "type T =\n    | A Int\n    | B Strin\n", "3 [Strin]"},
		{"an unknown type in a record", "type T =\n    { a : Int\n    , b : Strin\n    }\n", "3 [Strin]"},
		{"an unknown trait", "f : Orrd a => a -> a\nf x = x\n", "1 [Orrd]"},
		{"a name that a module does not have", "import Std:List (map, fliter)\n\nf x = x\n", "1 [fliter]"},
		{"an export of nothing", "export f, g\n\nf x = x\n", "1 [g]"},
		{"a second definition", "f x = x\n\nf y = y\n", "3 [f]"},
		{"a name twice in a pattern", "f x =\n    let (a, a) = x\n    in a\n", "2 [a]"},

		// Types
		{"an argument", "f x = not (x + 1)\n", "1 [x + 1]"},
		{"a literal", "f : Int -> String\nf x = 1\n", "2 [1]"},
		{"an argument too many", "f x = not true x\n", "1 [x]"},
		{"the right side of an operator", "f x = 1 + \"a\"\n", "1 [\"a\"]"},
		{"an element", "f = [1, 2, \"three\"]\n", "1 [\"three\"]"},
		{"a branch", "f x =\n    if x then\n        1\n    else\n        \"a\"\n", "5 [\"a\"]"},
		{"a condition", "f x =\n    if x + 1 then\n        1\n    else\n        2\n", "2 [x + 1]"},
		{"an arm", "f x =\n    match x\n        when 1 ->\n            1\n        when _ ->\n            \"a\"\n", "6 [\"a\"]"},
		{"a pattern", "f x =\n    match not x\n        when (1, _) ->\n            1\n", "3 [(1, _)]"},
		{"a part of a pattern", "f x =\n    match (x, true)\n        when (_, 1) ->\n            1\n        when _ ->\n            2\n", "3 [1]"},
		{"a match without an arm", "f x =\n    match x\n        when 1 ->\n            1\n", "2 [match x]"},
		{"a field", "type T = { name : String }\n\nf : T -> String\nf x = x.nme\n", "4 [x.nme]"},
		{"a field of a new record", "type T = { name : String }\n\nf x = T { name = 1 }\n", "3 [1]"},
		{"in a string", "f x = \"a ${1 + x.foo} b\"\n", "1 [x.foo]"},
		{"in lines of a string", "f x = \"\"\"\n  a\n  b ${x + 1}\n  c ${not 1} d\n\"\"\"\n", "4 [1]"},
		{"a line that does something", "f x =\n    let\n        x + 1\n    in 2\n", "3 [x + 1]"},
		{"a constraint that a signature lacks", "f : a -> a -> Bool\nf x y = x == y\n", "1 [f]"},
		{"a trait that a type lacks", "f x = (\\y -> y) == x\n", "1 [(\\y -> y) == x]"},
		{"a constant through itself", "a = b + 1\n\nb = a\n", "1 [a]"},
		{"a parameter", "f (Just x) = x\n\ntype M = Just Int | No\n", "1 [(Just x)]"},
		{"a method", "type T = T\n\nimpl Show T where\n    show x = 1\n", "4 [1]"},
		{"a type with too few arguments", "type P a = P a\n\nf : P -> Int\nf _ = 1\n", "3 [P]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, errs := errorsIn(t, map[string]string{"Main": tt.code}, Library)
			if want := []string{"Main " + tt.want}; !slices.Equal(got, want) {
				t.Errorf("got %q, want %q\n%v", got, want, errs)
			}
		})
	}
}

// One run shows all mistakes that have nothing to do with each other.
func TestSeveralErrors(t *testing.T) {
	const broken = "export\nf : Int -> Int\nf x = \"a\"\n"
	tests := []struct {
		name    string
		sources map[string]string
		want    []string
	}{
		{"definitions", map[string]string{"Main": "f x = 1 + \"a\"\n\ng x = not 1\n\nh x = x\n"}, []string{"Main 1 [\"a\"]", "Main 3 [1]"}},
		{"in the order of the source", map[string]string{"Main": "f x = not (h 1)\n\ng x = not 1\n\nh : Int -> Int\nh x = 'a\n\ni = not 2\n"},
			[]string{"Main 6 [']"}},
		{"what uses a broken definition is left out", map[string]string{"Main": "f x = 1 + \"a\"\n\ng x = not (f x)\n\nh = not 1\n"},
			[]string{"Main 1 [\"a\"]", "Main 5 [1]"}},
		{"but not if a signature says its type", map[string]string{"Main": "f : Int -> Int\nf x = \"a\"\n\ng x = not (f x)\n"},
			[]string{"Main 2 [\"a\"]", "Main 4 [f x]"}},
		{"names", map[string]string{"Main": "f x = xx + yy\n\ng : Strin\ng = xx\n\nh = zz\n"},
			[]string{"Main 1 [xx]", "Main 1 [yy]", "Main 3 [Strin]", "Main 4 [xx]", "Main 6 [zz]"}},
		{"names come before types", map[string]string{"Main": "f x = xx\n\ng = 1 + \"a\"\n"}, []string{"Main 1 [xx]"}},
		{"the parser", map[string]string{"Main": "f x = )\n\ng = 1\n\nh = [1, 2\n\ni = (1 + )\n\nj = xx\n"},
			[]string{"Main 1 [)]", "Main 5 [2]", "Main 7 [)]"}},
		{"methods", map[string]string{"Main": "type T = T\n\nimpl Show T where\n    show x = 1\n\nimpl Eq T where\n    eq x y = 2\n"},
			[]string{"Main 4 [1]", "Main 7 [2]"}},
		{"modules", map[string]string{"Main": "import A (f)\nimport B as B\n\ng = not (f 1)\n", "A": broken, "B": broken},
			[]string{"A 3 [\"a\"]", "B 3 [\"a\"]"}},
		{"names in modules", map[string]string{"Main": "import A as A\nimport B as B\n\ng = xx\n", "A": "f = xx\n", "B": "f = yy\n"},
			[]string{"A 1 [xx]", "B 1 [yy]"}},
		{"parsing modules", map[string]string{"Main": "import A as A\nimport B as B\n\ng = xx\n", "A": "f = )\n", "B": "f = ]\n"},
			[]string{"A 1 [)]", "B 1 []]"}},
		{"traits that are missing", map[string]string{"Main": "f : a -> a -> Bool\nf x y = x == y\n\ng : a -> a -> Bool\ng x y = x < y\n"},
			[]string{"Main 1 [f]", "Main 4 [g]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, errs := errorsIn(t, tt.sources, Library); !slices.Equal(got, tt.want) {
				t.Errorf("got\n%q, want\n%q\n%v", got, tt.want, errs)
			}
		})
	}

	t.Run("tests", func(t *testing.T) {
		code := "f x = x + 1\n\ntest \"a\" =\n    assert (f 1)\n\ntest \"b\" =\n    assert (f 1 == 2)\n\ntest \"c\" =\n    assert (f \"a\" == 2)\n"
		want := []string{"Main 4 [f 1]", "Main 10 [\"a\"]"}
		if got, errs := errorsIn(t, map[string]string{"Main": code}, Tests); !slices.Equal(got, want) {
			t.Errorf("got %q, want %q\n%v", got, want, errs)
		}
	})
}
