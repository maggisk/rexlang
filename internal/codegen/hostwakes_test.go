package codegen_test

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/compile"
)

// TestHostCanWake checks from which externals the compiler concludes that a companion file could wake an actor.
func TestHostCanWake(t *testing.T) {
	for _, tt := range []struct {
		external string
		want     bool
	}{
		{"Int -> Maybe String", false},
		{"Int", false},
		{"Handle -> [(Int, Plain)] -> Result Handle String", false},
		{"Tree Int -> Tree Int", false},
		{"(Int -> Int) -> Int", true},
		{"Pid Int -> ()", true},
		{"a -> ()", true},
		{"[a] -> Int", true},
		{"Int -> Maybe (Int -> Int)", true}, // it gets a function once that is called
		{"() -> Pid Int", true},
		{"() -> a", true},
		{"Ops -> Int", true},
		{"Int -> [(Int, Tree Ops)]", true},
		{"Tree (Pid Int) -> Int", true},
		{"Rose -> Int", true},
	} {
		main := writeProject(t, map[string]string{
			"rex.toml": "[package]\nname = \"app\"\n",
			"src/Host.rex": `import Std:Maybe (Maybe)
import Std:Process (Pid)
import Std:Result (Result)

export external type Handle

export type Plain = { name : String, size : Int }

export type Ops = { run : Int -> Int, size : Int }

export type Tree a = Leaf | Node (Tree a) a (Tree a)

export type Rose = Rose Int [Rose] | Tip (Maybe (Pid Int))

export external it : ` + tt.external + `

export external unused : (Int -> Int) -> ()
`,
			"src/Host.go":  "package app\n\nfunc app_Host_it() {}\n",
			"src/Main.rex": "import Host (it)\nimport Std:Http.Server (serve, ok)\n\nignore _ = serve 1 (\\_ -> ok \"\")\n\n_ = ignore it\n\nexport\nmain _ = 0\n",
		})
		r, err := compile.Check(compile.Options{Path: main, Target: "native", For: compile.Program})
		if err != nil {
			t.Fatal(err)
		}
		files, err := r.Go()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(files["main.go"], "const rexHostCanWake = true"); got != tt.want {
			t.Errorf("%s: %t", tt.external, got)
		}
		if got := strings.Contains(files["externals.go"], "rexEnterHost"); !got {
			t.Errorf("%s: httpServe does not say that it calls a function", tt.external)
		}
	}
}
