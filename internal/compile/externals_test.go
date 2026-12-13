package compile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
)

// project writes files to a temporary directory and returns it.
func project(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// check checks a program that is expected to be right.
func check(t *testing.T, path, target string) *Result {
	t.Helper()
	r, err := Check(Options{Path: path, Target: target, For: Program})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// What is missing in Go files is reported where the external is, because the
// program that go build sees is not what anybody wrote.
func TestExternalsWithoutGoFunction(t *testing.T) {
	const db = `import Std:Maybe (Maybe)
import Std:Result (Result)

export external type Connection

export external open : String -> Int -> Result Connection String

export external find : Connection -> [Int] -> Maybe Float

export external close : Connection -> Result () String

export external version : String
`
	main := func(use string) string {
		return "import Db as Db\n\nexport\nmain _ =\n    let f = Db." + use + "\n    in 0\n"
	}
	tests := []struct {
		name, use, goFile string
		line              int // 0 if nothing is missing
		want              []string
	}{
		{"no file", "open", "", 6, []string{"there is no file", "Db.go", "package app\n\nfunc app_Db_open(a1 string, a2 int64) (any, error) {"}},
		{"no function", "find", "package app\n\n// app_Db_find is not here\n", 8, []string{"Db.go does not have it", "func app_Db_find(a1 any, a2 *RexList) *float64 {"}},
		{"only an error", "close", "package app\n\nfunc app_Db_closed() {}\n", 10, []string{"func app_Db_close(a1 any) error {"}},
		{"a method", "close", "package app\n\ntype T int\n\nfunc (T) app_Db_close(c any) error { return nil }\n", 10, []string{"does not have it"}},
		{"no variable", "version", "package app\n", 12, []string{"var app_Db_version string"}},
		{"function", "close", "package app\n\nfunc app_Db_close(c any) error { return nil }\n", 0, nil},
		{"variable", "version", "package app\n\nvar app_Db_version = \"1\"\n", 0, nil},
		{"in a group", "version", "package app\n\nvar (\n\tx, app_Db_version = 1, \"1\"\n)\n", 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{"rex.toml": "[package]\nname = \"app\"\n", "src/Db.rex": db, "src/Main.rex": main(tt.use)}
			if tt.goFile != "" {
				files["src/Db.go"] = tt.goFile
			}
			dir := project(t, files)
			_, err := check(t, filepath.Join(dir, "src/Main.rex"), "native").Go()
			if tt.line == 0 {
				if err != nil {
					t.Error(err)
				}
				return
			}
			if err == nil {
				t.Fatal("accepted")
			}
			d := diag.Of(err)
			if filepath.Base(d.File) != "Db.rex" || d.Line != tt.line {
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

// A file that is in no src directory cannot have a Go file.
func TestExternalInScript(t *testing.T) {
	dir := project(t, map[string]string{"tool.rex": "external f : Int -> Int\n\nexport\nmain _ = f 1\n", "tool.go": "package main\n"})
	_, err := check(t, filepath.Join(dir, "tool.rex"), "native").Go()
	if err == nil || !strings.Contains(err.Error(), "Only modules in the src directory") {
		t.Errorf("got %v", err)
	}
}

// Companion files are called after the module, so two modules can ask for the
// same function.
func TestExternalsWithOneGoFunction(t *testing.T) {
	const external = "export external f : Int -> Int\n"
	for _, tt := range []struct{ first, second, importing, want string }{
		{"A/B", "A_B", "import A.B (f)\nimport A_B as O\n", "app_A_B_f"},
		{"A/B", "C", "import A.B (f)\nimport C as O\n", ""},
	} {
		dir := project(t, map[string]string{
			"rex.toml":                  "[package]\nname = \"app\"\n",
			"src/" + tt.first + ".rex":  external,
			"src/" + tt.first + ".go":   "package app\n\nfunc app_A_B_f(n int64) int64 { return n }\n",
			"src/" + tt.second + ".rex": external,
			"src/" + tt.second + ".go":  "package app\n\nfunc app_" + tt.second + "_f(n int64) int64 { return n }\n",
			"src/Main.rex":              tt.importing + "\nexport\nmain _ = f (O.f 1)\n",
		})
		_, err := check(t, filepath.Join(dir, "src/Main.rex"), "native").Go()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("want %q, got %v", tt.want, err)
		}
	}
}
