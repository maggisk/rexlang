package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/types"
)

// Both Foo.native.rex and Foo.browser.rex are checked against a declaration in Foo.rex, one at a time. Here Main
// has the declaration, and what defines it.
func TestTypeOfPlatformDeclaration(t *testing.T) {
	for _, tt := range []struct {
		name, declaration, definition, want string
	}{
		{"the same", "f : Int -> Int", "f x = x + 1", "Int -> Int"},
		{"more general", "f : Int -> Int", "f x = x", "Int -> Int"},
		{"more general, with constraints", "f : Int -> String", "f x = \"${x}\"", "Int -> String"},
		{"a constant", "f : String", "f = \"a\"", "String"},
		{"a general constant", "f : [a]", "f = []", "[a]"},
		{"a constant with constraints", "f : Show a => [a] -> String", "f = show", "Show a => [a] -> String"},
		{"constraints that it does not need", "f : (Show a, Eq a) => a -> Int", "f _ = 1", "(Eq a, Show a) => a -> Int"},
		{"a signature", "f : a -> [b] -> a", "f : a -> [b] -> a\nf x _ = x", "a -> [b] -> a"},
		{"a signature with other names", "f : a -> [b] -> a", "f : b -> [a] -> b\nf x _ = x", "a -> [b] -> a"},
		{"a signature with the constraints in another order", "f : (Show a, Eq b) => a -> b -> Int", "f : (Eq y, Show x) => x -> y -> Int\nf _ _ = 1", "(Show a, Eq b) => a -> b -> Int"},
		{"a signature with what an alias stands for", "f : Pair Int -> Int", "f : (Int, Int) -> Int\nf (x, _) = x", "(Int, Int) -> Int"},
		{"an external", "f : a -> [b] -> a", "external f : x -> [y] -> x", "a -> [b] -> a"},
		{"a part of a pattern", "f : Int -> Int", "let (f, g) = (\\x -> x, 1)", "Int -> Int"},
		{"a signature in a let that shares its type variable", "f : a -> a", "f x =\n    let\n        y : a\n        y = x\n    in y", "a -> a"},
		{"it uses itself with other types", "f : a -> Int", "f x = if true then 1 else f [x]", "a -> Int"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := checkWith(map[string]string{"Main.native": tt.definition}, "type alias Pair a = (a, a)\n\nplatform "+tt.declaration+"\n\nmain _ = 0\n")
			if err != nil {
				t.Fatal(err)
			}
			if got := types.SchemeToString(p.typeOf(t, "f")); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// A use of the name gets the type of the declaration, whatever the definition could do.
func TestUsesOfPlatformDeclaration(t *testing.T) {
	const use = "platform f : Int -> Int\n\nmain _ =\n    let _ = f \"a\"\n    in 0\n"
	for _, definition := range []string{"f x = x", "external f : Int -> Int"} {
		_, err := checkWith(map[string]string{"Main.native": definition}, use)
		if err == nil || !strings.Contains(err.Error(), "argument 1 of 'f' must be Int, but this is String") {
			t.Errorf("%s: %v", definition, err)
		}
	}
}

func TestPlatformDefinitionThatDoesNotFit(t *testing.T) {
	const other = ", but Main.rex declares it as "
	for _, tt := range []struct {
		name, declaration, definition string
		line                          int
		want                          string
	}{
		{"another type", "f : Int -> String", "f x =\n    x + 1", 2, "Main.rex declares 'f' as Int -> String, so this must be String, but it is Int"},
		{"another constant", "f : Int", "\nf = \"a\"", 2, "Main.rex declares 'f' as Int, but this is String"},
		{"less general", "f : a -> a", "f x = x + 1", 1, "The declaration lets a be any type, but the code only works if it is"},
		{"two that have to be the same", "f : a -> b -> [a]", "f x y = [x, y]", 1, "The declaration lets a and b be different types"},
		{"a constraint that is missing", "f : a -> String", "\nf x = \"${x}\"", 2,
			"the body of 'f' needs Show a, but its declaration (line 1 of Main.rex) does not say so. Change the declaration to:\n\n    platform f : Show a => a -> String"},
		{"a constraint that is missing, exported", "f : Eq a => a -> String", "f x = \"${x}\"", 1, "Change the declaration to:\n\n    export platform f : (Eq a, Show a) => a -> String"},
		{"a constraint that both do not have", "f : a -> String", "f : a -> String\nf x = \"${x}\"", 1,
			"its signature does not say so. Change the signature to:\n\n    f : Show a => a -> String\n\nChange the declaration in the same way (line 1 of Main.rex)"},

		{"another signature", "f : Int -> Int", "\nf : Int -> String\nf x = \"a\"", 2,
			"the signature of 'f' is Int -> String" + other + "Int -> Int (line 1 of Main.rex). They have to be the same. Leave the signature out, or change one of them"},
		{"a signature that is more general", "f : Int -> Int", "f : a -> a\nf x = x", 1, "the signature of 'f' is a -> a" + other + "Int -> Int"},
		{"a signature that is less general", "f : a -> a", "f : Int -> Int\nf x = x", 1, "the signature of 'f' is Int -> Int" + other + "a -> a"},
		{"a signature with two variables for one", "f : a -> a -> a", "f : a -> b -> a\nf x _ = x", 1, "the signature of 'f' is a -> b -> a" + other + "a -> a -> a"},
		{"a signature with one variable for two", "f : a -> b -> a", "f : a -> a -> a\nf x _ = x", 1, "the signature of 'f' is a -> a -> a" + other + "a -> b -> a"},
		{"a signature with a constraint too many", "f : a -> Int", "f : Show a => a -> Int\nf _ = 1", 1, "the signature of 'f' is Show a => a -> Int" + other + "a -> Int"},
		{"a signature with a constraint too few", "f : (Show a, Eq a) => a -> Int", "f : Show a => a -> Int\nf _ = 1", 1, "the signature of 'f' is Show a => a -> Int" + other + "(Eq a, Show a) => a -> Int"},
		{"a constraint on another variable", "f : Show a => a -> b -> Int", "f : Show b => a -> b -> Int\nf _ _ = 1", 1, "the signature of 'f' is Show b => a -> b -> Int" + other + "Show a => a -> b -> Int"},

		{"another external", "f : Int -> Int", "\nexternal f : Int -> String", 2, "the type of the external 'f' is Int -> String" + other + "Int -> Int (line 1 of Main.rex). They have to be the same"},
		{"an external that is more general", "f : Int -> Int", "external f : a -> a", 1, "the type of the external 'f' is a -> a" + other + "Int -> Int"},

		{"an actor for every type", "f : Pid a", "import Std:Process (spawn, receive)\nf = spawn \\me ->\n    let _ = receive me\n    in ()", 2, "the declaration of 'f' (line 1 of Main.rex) says that a can be any type, but 'f' is one actor"},
		{"a new actor for each use", "f : Show a => [a]", "import Std:Process (spawn, receive)\nf =\n    let _ = spawn \\me ->\n        let _ = receive me\n        in ()\n    in []", 2,
			"the declaration of 'f' (line 1 of Main.rex) says that a can be any type with Show. Then 'f' is worked out again for each use"},
		{"a new actor for each use, what to write", "f : Show a => [a]", "import Std:Process (spawn, receive)\nf =\n    let _ = spawn \\me ->\n        let _ = receive me\n        in ()\n    in []", 2,
			"write f () where you use it:\n\n    platform f : Show a => () -> [a]\n    f _ = ..."},

		{"a constraint in a let that the declaration does not have", "f : a -> String", "\nf x =\n    let\n        g : Show a => a -> String\n        g y = show y\n    in g x", 4,
			"the signature asks for Show a, but a is the same type as in the declaration (line 1 of Main.rex) of 'f', which does not say so. Change the declaration to:\n\n    platform f : Show a => a -> String"},
		{"a signature in a let", "f : a -> Int", "f _ =\n    let\n        g : b -> b\n        g _ = 1\n    in g 1", 4, "The signature of 'g' lets b be any type, but the code only works if it is Int"},
		{"after a signature in a let", "f : a -> a", "f _ =\n    let\n        g : b -> b\n        g y = y\n    in g 1", 5, "The declaration lets a be any type, but the code only works if it is Int"},

		{"nonsense in the declaration", "f : Show b => a -> Int", "f _ = 1", -1, "the signature asks for Show b, but there is no b"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			export := ""
			if strings.HasSuffix(tt.name, "exported") {
				export = "export "
			}
			code := export + "platform " + tt.declaration + "\n\nimport Std:Process (Pid)\n\nmain _ = 0\n"
			_, err := checkWith(map[string]string{"Main.native": tt.definition}, code)
			if err == nil {
				t.Fatal("accepted")
			}
			d := diag.Of(err)
			file := "src/Main.native.rex"
			if tt.line < 0 {
				file = "src/Main.rex"
			}
			if d.File != file || d.Line != max(tt.line, -tt.line) {
				t.Errorf("at %s:%d", d.File, d.Line)
			}
			if got := strings.ReplaceAll(d.Msg, "src/", ""); !strings.Contains(got, tt.want) {
				t.Errorf("got\n%s\n\nwant\n%s", got, tt.want)
			}
		})
	}
}
