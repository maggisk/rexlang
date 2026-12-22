package resolve_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/programtest"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
)

// meaning describes what a symbol is: what kind of thing from where.
func meaning(s *symbol.Symbol) string {
	kinds := map[symbol.Kind]string{
		symbol.Local: "local", symbol.Value: "value", symbol.External: "external", symbol.Builtin: "builtin",
		symbol.Method: "method", symbol.Constructor: "constructor", symbol.Type: "type", symbol.Trait: "trait",
	}
	switch {
	case s == nil:
		return "nothing"
	case s.Kind == symbol.Local:
		return fmt.Sprintf("local:%d", s.Line)
	case s.Module == nil:
		return "builtin"
	}
	return fmt.Sprintf("%s %s", kinds[s.Kind], s.Qualified())
}

// The programs below say in a comment what the last name of a line means.
// Values are checked, and patterns with constructors.
func TestMeaningOfNames(t *testing.T) {
	library := map[string]string{
		"Lib": `
export
size = 1

export
other = 2

hidden = 3

export type Box a = Box a | Empty

export type Point = { x : Int, y : Int }

export trait Shape a where
    area : a -> Int
`,
		"Forward": "import Lib (size, Box, Empty)\nexport size, Box, Empty\n",
	}
	tests := []struct{ name, code string }{
		{"imports and own names", `
import Lib (size, Box, area)
import Lib as L

own = 1

a = own -- value Main.own
b = size -- value Lib.size
c = L.other -- value Lib.other
d = Box -- constructor Lib.Box
e = L.Empty -- constructor Lib.Empty
f = area -- method Lib.area
g = not -- builtin
h = compare -- method Std:Prelude.compare
i = later -- value Main.later
later = 1
`},
		{"local names hide others", `
import Lib (size)

own = 1

f size = size -- local:6

g = size -- value Lib.size

h own =
    let
        own = own -- local:10
        size = own -- local:12
    in size -- local:13

i = \own -> own -- local:16

j x =
    match x
        when [own|size] ->
            own -- local:20
        when [] ->
            own -- value Main.own

k =
    let rec own n = own -- local:26
    in own -- local:26

l =
    let (own, b) = (own, 1) -- value Main.own
    in own -- local:30
`},
		{"own names hide the Prelude", `
show x = 1

not = 2

type Ordering = LT | Other

a = show -- value Main.show
b = not -- value Main.not
c = LT -- constructor Main.LT
d = GT -- constructor Std:Prelude.GT
`},
		{"a module that exports what it imports", `
import Forward (size, Box)

a = size -- value Lib.size
b = Box -- constructor Lib.Box
`},
		{"patterns", `
import Lib (Box, Point)
import Lib as L

f b =
    match b
        when Box _ -> -- constructor Lib.Box
            1
        when L.Empty -> -- constructor Lib.Empty
            2

g p =
    match p
        when Point { x = _ } -> -- constructor Lib.Point
            1
`},
		{"names in impls", `
import Lib (Shape, size)

helper = 1

type T = T

impl Shape T where
    area helper = helper -- local:9

impl Show T where
    show size =
        helper -- value Main.helper
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{"Main": tt.code}
			for name, text := range library {
				files[name] = text
			}
			p, err := programtest.Resolve("native", files)
			if err != nil {
				t.Fatal(err)
			}
			got := map[int]string{} // by line: the last name in it
			note := func(e ast.Expr) bool {
				switch e := e.(type) {
				case ast.Var:
					got[e.Line] = meaning(e.Sym)
				case ast.Match:
					for _, arm := range e.Arms {
						switch pat := arm.Pat.(type) {
						case ast.PCtor:
							got[arm.Line] = meaning(pat.Sym)
						case ast.PRecord:
							got[arm.Line] = meaning(pat.Sym)
						}
					}
				}
				return true
			}
			main := p.Entries[0]
			for _, d := range main.Definitions {
				ast.Walk(d.Body, note)
			}
			for _, impl := range main.Impls {
				ast.Walk(impl, note)
			}
			checked := 0
			for i, line := range strings.Split(tt.code, "\n") {
				if _, want, ok := strings.Cut(line, " -- "); ok {
					checked++
					if got[i+1] != want {
						t.Errorf("line %d: %s\nmeans %s", i+1, line, got[i+1])
					}
				}
			}
			if checked == 0 {
				t.Error("nothing is checked")
			}
		})
	}
}

// Both meanings of A.Msg and Msg, and what a record or lowercase name is.
func TestTypes(t *testing.T) {
	p, err := programtest.Resolve("native", map[string]string{
		"A": "export type Msg = Click\nexport type Point = { x : Int }\nexport trait Shape a where\n    area : a -> Int\n",
		"B": "export type Msg = Type\nexport opaque type Id = Id Int\n",
		"Main": `
import A (Msg, Shape)
import A as A
import B as B
import B (Id)

external f : (A.Shape a, Shape b) => Msg -> A.Msg -> B.Msg -> A.Point -> [Id] -> int -> (String, a) -> List b
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	signature := p.Entries[0].Externals[0].Type.(ast.TyConstrained)
	var got []string
	for _, c := range signature.Constraints {
		got = append(got, meaning(c.Sym))
	}
	var visit func(ast.TySyntax)
	visit = func(syntax ast.TySyntax) {
		switch ty := syntax.(type) {
		case ast.TyName:
			got = append(got, meaning(ty.Sym))
		case ast.TyApp:
			got = append(got, meaning(ty.Sym))
			for _, a := range ty.Args {
				visit(a)
			}
		case ast.TyFun:
			visit(ty.Arg)
			visit(ty.Ret)
		case ast.TyList:
			visit(ty.Elem)
		case ast.TyTuple:
			for _, e := range ty.Elems {
				visit(e)
			}
		}
	}
	visit(signature.Inner)
	want := "trait A.Shape, trait A.Shape, type A.Msg, type A.Msg, type B.Msg, type A.Point, type B.Id, builtin, builtin, nothing, builtin, nothing"
	if strings.Join(got, ", ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, ", "), want)
	}
}

// What a test imports is only visible in the test, and hides other names.
func TestNamesInTests(t *testing.T) {
	p, err := programtest.Resolve("native", map[string]string{
		"A": "export name = 1\nexport type T = T\n",
		"B": "import Main (own)\nexport name = own\n",
		"Main": `
import A (name)
import A as M

export own = name

test "one" =
    import B (name)
    import B as M
    let own = name
    assert (own == M.name)

test "two" =
    assert (name == M.name && own == 1)
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, test := range p.Entries[0].Tests {
		for _, e := range test.Body {
			resolve.Mentions(e, func(s *symbol.Symbol) { got = append(got, meaning(s)) })
		}
	}
	want := "value B.name, local:10, value B.name, value A.name, value A.name, value Main.own"
	if strings.Join(got, ", ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, ", "), want)
	}
}

func TestNameErrors(t *testing.T) {
	library := map[string]string{
		"Lib": `
export
size = 1

export
update = 2

hidden = 3

export type Msg = Click Int | Other

type Secret = Secret

export opaque type Id = MkId Int

export trait Shape a where
    area : a -> Int
`,
		"Pages/Other": "export type Msg = Type\nexport\nsize = 5\nexport\nrare = 1\n",
		"Unused":      "export type Rare = Rare\n",
	}
	tests := []struct {
		name string
		code string
		line int
		want []string
	}{
		{"unknown name", "f widht = width\n", 1, []string{"unbound variable: width", "Did you mean 'widht'?"}},
		{"_ is no name", "f _ = _\n", 1, []string{"cannot be read"}},
		{"a name of an imported module", "import Lib (size)\nx = update\n", 2, []string{"unbound variable: update", "import Lib (update, size)"}},
		{"a name of a module with an alias", "import Lib as L\nx = size\n", 2, []string{"To use the one of Lib, write L.size"}},
		{"a constructor that is not imported", "import Lib (Msg)\nx = Click\n", 2, []string{"unbound variable: Click", "import Lib (Click, Msg)"}},
		{"a constructor of the standard library", "x = Just 1\n", 1, []string{"unbound variable: Just", "import Std:Maybe (Just)"}},
		{"a function of the standard library", "x = println 1\n", 1, []string{"unbound variable: println. There is one in Std:IO. To use it, write: import Std:IO (println)"}},
		{"an external of the standard library", "x = parseInt \"1\"\n", 1, []string{"import Std:String (parseInt)"}},
		{"a method of the standard library", "x = encode 1\n", 1, []string{"import Std:Json (encode)"}},
		{"a function of two modules", "f x = length x\n", 1, []string{"unbound variable: length. There is one in Std:List and Std:String. Import the one you mean:\n\n    import Std:List (length)\n    import Std:String (length)"}},
		{"a function of many modules", "f x = map x\n", 1, []string{"There is one in 6 modules of the standard library, such as these. Import the one you mean:\n\n    import Std:List (map)\n    import Std:Maybe (map)\n    import Std:Result (map)"}},
		{"a function of the standard library, and something similar", "printn = 1\nx = println printn\n", 2, []string{"unbound variable: println. Did you mean 'printn'? There is also one in Std:IO. To use it, write: import Std:IO (println)"}},
		{"a function of the standard library in a test", "test \"t\" =\n    assert (sqrt 4.0 == 2.0)\n", 2, []string{"To use it, write at the start of the test: import Std:Math (sqrt)"}},
		{"a function of a module that is imported", "import Std:Maybe (Just)\nx = map 1\n", 2, []string{"To use the one of Std:Maybe, add it to the import: import Std:Maybe (map, Just)"}},
		{"a function that a module does not export", "x = part 1\n", 1, []string{"unbound variable: part"}},
		{"a type that is not imported", "import Lib (update)\nf : Msg -> Int\nf _ = 1\n", 2, []string{"unknown type 'Msg'", "import Lib (Msg, update)"}},
		{"a type of a module with an alias", "import Lib as L\nf : Msg -> Int\nf _ = 1\n", 2, []string{"unknown type 'Msg'", "write L.Msg"}},
		{"a type of the standard library", "f : Maybe Int -> Int\nf _ = 1\n", 1, []string{"unknown type 'Maybe'", "import Std:Maybe (Maybe)"}},
		{"a type of the standard library that is in the program", "import Std:List (head)\nf : Maybe Int -> Int\nf _ = 1\n", 2, []string{"unknown type 'Maybe'", "import Std:Maybe (Maybe)"}},
		{"a trait that is not imported", "import Lib (size)\nimpl Shape Int where\n    area _ = 1\n", 2, []string{"unknown trait 'Shape'", "import Lib (Shape, size)"}},
		{"a trait in a signature", "import Lib (size)\nf : Shape a => a -> Int\nf _ = 1\n", 2, []string{"unknown trait 'Shape'", "import Lib (Shape, size)"}},
		{"a constructor in a pattern", "f x =\n    match x\n        when Click n ->\n            n\n", 3, []string{"unknown constructor: Click"}},
		{"a record that is not there", "x = Point { a = 1 }\n", 1, []string{"unknown record type: Point"}},
		{"a type that is no record", "type T = A\nx = T { a = 1 }\n", 2, []string{"T is not a record type"}},

		{"no such module name", "import Lib (size)\nx = Lib.update\n", 2, []string{"no module is imported as Lib", "import Lib as Lib"}},
		{"no such module name for a type", "x : M.Int\nx = 1\n", 1, []string{"unknown type 'M.Int'", "no module is imported as M"}},
		{"not exported, by alias", "import Lib as L\nx = L.hidden\n", 2, []string{"'hidden' is not exported by module 'Lib'", "no 'export'"}},
		{"no such name, by alias", "import Lib as L\nx = L.updat\n", 2, []string{"'updat' is not exported by module 'Lib'", "Did you mean 'update'?"}},
		{"type by alias", "import Lib as L\nx : L.Secret\nx = 1\n", 2, []string{"'Secret' is not exported by module 'Lib'"}},
		{"a value is no type", "import Lib as L\nx : L.Click\nx = 1\n", 2, []string{"'Click' is not exported by module 'Lib' as a type"}},

		{"importing a hidden name", "import Lib (hidden)\n", 1, []string{"'hidden' is not exported by module 'Lib'", "no 'export'"}},
		{"importing what does not exist", "import Lib (sise)\n", 1, []string{"'sise' is not exported by module 'Lib'", "Did you mean 'size'?"}},
		{"importing a constructor of an opaque type", "import Lib (MkId)\n", 1, []string{"'MkId' is not exported by module 'Lib'", "constructor of Id, which is opaque"}},
		{"in a test", "\ntest \"t\" =\n    import Lib (sise)\n    assert true\n", 3, []string{"'sise' is not exported"}},
		{"exporting a constructor of an opaque type", "export opaque type Id = MkId Int\nexport MkId\n", 2, []string{"exports 'MkId'", "constructor of Id, which is opaque"}},
		{"exporting what does not exist", "x = 1\nexport x, y\n", 2, []string{"exports 'y'", "nothing of that name"}},

		{"two definitions", "x = 1\n\nx = 2\n", 3, []string{"duplicate top-level definition 'x'", "line 1"}},
		{"two types", "type A = A\ntype A = B\n", 2, []string{"duplicate type 'A'", "line 1"}},
		{"two constructors", "type A = X\ntype B = X\n", 2, []string{"types A and B both have a constructor called 'X'"}},
		{"two constructors of one type", "type A = X | X\n", 1, []string{"type A has two constructors called 'X'"}},
		{"two traits", "trait A a where\n    x : a -> Int\ntrait A a where\n    y : a -> Int\n", 3, []string{"duplicate trait 'A'"}},
		{"two methods", "trait A a where\n    x : a -> Int\n    x : a -> Int\n", 3, []string{"trait A has two methods called 'x'"}},
		{"two traits with one method", "trait A a where\n    x : a -> Int\ntrait B a where\n    x : a -> Int\n", 4, []string{"traits A and B both have a method called 'x'"}},
		{"definition and method", "trait A a where\n    x : a -> Int\nx = 1\n", 3, []string{"'x' is already a method of the trait A", "line 2"}},
		{"import and definition", "import Lib (size)\nsize = 1\n", 2, []string{"'size' is imported from Lib (line 1)", "this definition needs another name", "import Lib as Lib"}},
		{"import and method", "import Lib (size)\ntrait A a where\n    size : a -> Int\n", 3, []string{"'size' is imported from Lib", "this method of the trait A"}},
		{"import and type", "import Lib (Msg)\ntype Msg = M\n", 2, []string{"'Msg' is imported from Lib", "this type needs another name"}},
		{"two imports", "import Lib (size)\nimport Pages.Other (size)\n", 2, []string{"'size' is imported from Lib (line 1) and from Pages.Other", "import Pages.Other as Other", "Other.size"}},
		{"two modules with one alias", "import Lib as L\nimport Pages.Other as L\n", 2, []string{"two modules are imported as L"}},
		{"two imports in a test", "test \"t\" =\n    import Lib (size)\n    import Pages.Other (size)\n    assert true\n", 3, []string{"imports 'size' twice"}},
		{"two modules with one alias in a test", "test \"t\" =\n    import Lib as L\n    import Pages.Other as L\n    assert true\n", 3, []string{"two modules are imported as L: Lib and Pages.Other"}},
		{"a trait with a lowercase name", "x = 1\n\ntrait a a where\n    x : a -> Int\n", 3, []string{"trait name must start with uppercase, got 'a'"}},
		{"a trait without methods", "x = 1\n\ntrait A a where\n", 3, []string{"trait 'A' must have at least one method"}},
		{"a test without a body", "x = 1\n\ntest \"t\" =\n", 3, []string{"test 't' has empty body"}},
		{"a pattern with one name twice", "f x =\n    match x\n        when (a, a) ->\n            a\n", 3, []string{"uses the name 'a' twice"}},
		{"a let rec with one name twice", "f = let rec a = 1 and a = 2 in a\n", 1, []string{"defines 'a' twice"}},

		{"signature without definition", "f : Int\ng = 1\n", 1, []string{"signature for 'f', but no definition"}},
		{"two signatures", "f : Int\nf : Int\nf = 1\n", 2, []string{"'f' has two signatures", "line 1"}},
		{"two tests", "test \"t\" = assert true\ntest \"t\" = assert true\n", 2, []string{"duplicate test name 't'"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{"Main": tt.code}
			for name, text := range library {
				files[name] = text
			}
			_, err := programtest.Resolve("native", files)
			if err == nil {
				t.Fatal("accepted")
			}
			d := diag.Of(err)
			if d.File != "src/Main.rex" || d.Line != tt.line {
				t.Errorf("at %s:%d, want line %d", d.File, d.Line, tt.line)
			}
			for _, want := range tt.want {
				if !strings.Contains(d.Msg, want) {
					t.Errorf("%q does not mention %q", d.Msg, want)
				}
			}
		})
	}
}

// Importing the same thing twice is no clash, however it gets there.
func TestNamesThatMayRepeat(t *testing.T) {
	_, err := programtest.Resolve("native", map[string]string{
		"Lib":         "export\nsize = 1\n",
		"Forward":     "import Lib (size)\nexport size\n",
		"Main":        "import Lib (size)\nimport Forward (size)\nimport Lib as L\nx = L.size\n",
		"Main.native": "import Lib (size)\nimport Lib as L\ny = size\n",
	})
	if err != nil {
		t.Error(err)
	}
}

// A clash between the files of one module names the other file.
func TestClashWithOverlay(t *testing.T) {
	_, err := programtest.Resolve("native", map[string]string{
		"Main":        "x = 1\n",
		"Main.native": "\n\nx = 2\n",
	})
	d := diag.Of(err)
	if err == nil || d.File != "src/Main.native.rex" || d.Line != 3 || !strings.Contains(d.Msg, "line 1 of src/Main.rex") {
		t.Errorf("got %+v", d)
	}
}
