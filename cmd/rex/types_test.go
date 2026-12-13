package main

import "testing"

// The types that --types prints are what the module would write in a signature.
func TestTypesOfOtherModules(t *testing.T) {
	files := map[string]string{
		"src/Pages/Home.rex":  "export type Model = { n : Int }\n\nexport\nhome = Model 1\n",
		"src/Pages/About.rex": "export type Model = { s : String }\n\nexport\nabout = Model \"a\"\n",
		"src/Lib.rex":         "export trait Show a where\n    show : a -> Int\n",
		"src/Main.rex": `import Pages.Home (home)
import Pages.About as X
import Lib as L

type Model = Mine

type Int = One

own = Mine

mine _ = One

mixed a b = (a == Mine, b == home, X.about, 1)

shown x = (L.show x, show x)
`,
		"src/Other.rex": "import Pages.Home (home)\nimport Pages.About (about)\n\na = home\n\nb = about\n\nc = (home, about)\n",
	}
	dir := writeFiles(t, files)
	for file, want := range map[string]string{
		"src/Main.rex": `own : Model
mine : a -> Int
mixed : Model -> Pages.Home.Model -> (Bool, Bool, X.Model, built-in Int)
shown : (L.Show a, Show a) => a -> (built-in Int, String)
`,
		"src/Other.rex": "a : Pages.Home.Model\nb : Pages.About.Model\nc : (Pages.Home.Model, Pages.About.Model)\n",
	} {
		if r := rex(t, dir, "--types", file); r.stdout != want {
			t.Errorf("%s:\n%s%s", file, r.stdout, r.stderr)
		}
	}
}
