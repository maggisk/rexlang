package compile

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
)

// The compiler checks its own work in these tests.
func init() { os.Setenv("REX_VERIFY", "1") }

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

// The companion files for the other target are read once, also in a library with many externals.
func TestCompanionsOfTheOtherTargetAreKept(t *testing.T) {
	files := map[string]string{"rex.toml": "[package]\nname = \"lib\"\n"}
	for _, module := range []string{"A", "B"} {
		files["src/"+module+".rex"] = "export external f : Int -> Int\n\nexport external g : Int -> Int\n"
	}
	both := map[string]map[string]string{
		"native":  {"src/A.mjs": "export const f = 1, g = 2;\n", "src/B.mjs": "export const f = 1, g = 2;\n"},
		"browser": {"src/A.go": "package lib\n\nvar lib_A_f, lib_B_g = 1, 2\n\nfunc lib_A_g() {}\n", "src/B.go": "package lib\n\nfunc lib_B_f() {}\n"},
	}
	for target, others := range both {
		maps.Copy(others, files)
		t.Chdir(project(t, others))
		p, err := CheckProject(".", target)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 { // the second time without the files
			found, err := p.CheckExternals()
			if got := strings.Join(found, " "); got != "A.f A.g B.f B.g" || err != nil {
				t.Errorf("for %s, only the other target has %q: %v", target, got, err)
			}
			for name := range others {
				os.Remove(name)
			}
		}
	}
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
		return "import Db as Db\n\nignore _ = 0\n\nexport\nmain _ =\n    ignore Db." + use + "\n"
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

// The code in the message can be pasted, whatever the type of the external is.
func TestSuggestedGoFunctionsWork(t *testing.T) {
	dir := project(t, map[string]string{
		"rex.toml": "[package]\nname = \"my-app\"\n",
		"src/Deep/Db.rex": `import Std:Maybe (Maybe)
import Std:Result (Result)

export external type Connection

export type Row = Row Int | Empty

export external version : String

export external rows : [Row]

export external unit : () -> ()

export external open : String -> Int -> Float -> Bool -> Result Connection String

export external close : Connection -> Result () String

export external find : (Int, Row) -> [Int] -> Maybe Row

export external list : (Row -> Int) -> Maybe [Int]

export external own : Int -> Result Int Row

export external generic : a -> b -> Maybe a
`,
		"src/Main.rex": `import Deep.Db as Db

used = ((Db.version, Db.rows, Db.unit), (Db.open, Db.close, Db.find), (Db.list, Db.own, Db.generic))

export
main _ =
    match used
        when _ -> 0
`,
	})
	file := filepath.Join(dir, "src/Deep/Db.go")
	for range 9 {
		_, err := check(t, filepath.Join(dir, "src/Main.rex"), "native").Go()
		if err == nil {
			t.Fatal("no error")
		}
		_, code, _ := strings.Cut(diag.Of(err).Msg, ":\n\n")
		old, _ := os.ReadFile(file)
		if err := os.WriteFile(file, append(old, "\n"+code+"\n"...), 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	if files, err := check(t, "src/Main.rex", "native").Go(); err != nil {
		t.Error(err)
	} else if err := (&Result{Source: &modules.Program{}}).goBuild(t.TempDir(), files, filepath.Join(dir, "program")); err != nil {
		text, _ := os.ReadFile(file)
		t.Errorf("%v\n%s", err, text)
	}
}

// All Go files of a program are one package, so a function can be in the file of
// another module.
func TestExternalsInOtherFiles(t *testing.T) {
	const external = "export external %s : Int -> Int\n"
	function := func(module, name, body string) string {
		return fmt.Sprintf("\nfunc app_%s_%s(n int64) int64 { return %s }\n", module, name, body)
	}
	base := map[string]string{
		"rex.toml":  "[package]\nname = \"app\"\n",
		"src/A.rex": fmt.Sprintf(external, "f"),
		"src/B.rex": fmt.Sprintf(external, "g"),
		"src/B.go":  "package app\n" + function("B", "g", "n * 2") + function("A", "f", "n + 1"),
	}
	for _, tt := range []struct{ name, main, aGo string }{
		{"both used, A has no file", "import A (f)\nimport B (g)\n\nexport\nmain _ = g (f 2) - 6\n", ""},
		{"both used, A has another file", "import A (f)\nimport B (g)\n\nexport\nmain _ = g (f 2) - 6\n", "package app\n\nvar unrelated = 1\n"},
		{"only A is used", "import A (f)\nimport B as B\n\nexport\nmain _ = f 2 - 3\n", ""},
	} {
		files := maps.Clone(base)
		files["src/Main.rex"] = tt.main
		if tt.aGo != "" {
			files["src/A.go"] = tt.aGo
		}
		if _, err := build(t, project(t, files), "src/Main.rex"); err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	files := maps.Clone(base)
	files["src/Main.rex"] = "import A (f)\n\nexport\nmain _ = f 2\n"
	if _, err := build(t, project(t, files), "src/Main.rex"); err == nil || !strings.Contains(err.Error(), "there is no file src/A.go") {
		t.Errorf("B is not part of the program: %v", err)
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

// rex check gives types the names that they have in a program.
func TestCheckNamesOfTypes(t *testing.T) {
	const row = "export type Row = Row Int | Empty\n\nexport type Model = { n : Int }\n"
	goFile := func(body string) string {
		return "package lib\n\nfunc lib_Db_make(n int64) any { return " + body + " }\n"
	}
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string // part of the error, or ""
	}{
		{"types of one name without companion files", map[string]string{
			"src/A.rex": row, "src/B.rex": row, "src/Db.rex": "export external make : Int -> Int\n", "src/Db.go": goFile("n"),
		}, ""},
		{"own type", map[string]string{"src/Db.rex": row + "\nexport external make : Int -> Row\n", "src/Db.go": goFile("Rex_Row_Row{F0: n}"), "src/A.rex": row}, ""},
		{"type of a module without a companion file", map[string]string{
			"src/A.rex": row, "src/Db.rex": "import A (Row)\n\nexport external make : Int -> Row\n", "src/Db.go": goFile("Rex_Row_Row{F0: n}"),
		}, "undefined: Rex_Row_Row"},
		{"two public types of one name", map[string]string{
			"src/A.rex": row + "\nexport external f : Int -> Int\n", "src/A.go": "package lib\n\nfunc lib_A_f(n int64) int64 { return n }\n",
			"src/Db.rex": row + "\nexport external make : Int -> Row\n", "src/Db.go": goFile("nil"),
		}, "both have a type called Row"},
		{"Go files only in folders", map[string]string{
			"src/Deep/Db.rex": row + "\nexport external make : Int -> Row\n", "src/Deep/Db.go": strings.Replace(goFile("Rex_Row_Empty{}"), "lib_Db", "lib_Deep_Db", 1), "src/Other.rex": row,
		}, ""},
		{"mistake in a folder", map[string]string{
			"src/Deep/Db.rex": row + "\nexport external make : Int -> Row\n", "src/Deep/Db.go": goFile("missing"), "src/Db.rex": "export external make : Int -> Int\n", "src/Db.go": goFile("n"),
		}, "undefined: missing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.files["rex.toml"] = "[package]\nname = \"lib\"\n"
			dir := project(t, tt.files)
			t.Chdir(dir)
			// Twice, because the second time the generated files are there
			for range 2 {
				p, err := CheckProject(dir, "native")
				if err != nil {
					t.Fatal(err)
				}
				_, err = p.CheckGo()
				if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
					t.Errorf("want %q, got %v", tt.want, err)
				}
			}
		})
	}
}

// A companion file cannot declare what the code of Rex needs of Go. rex check and the compiler say the same about it.
func TestNamesOfGoInCompanionFiles(t *testing.T) {
	for _, tt := range []struct {
		declares string
		want     string // a part of the error, or ""
	}{
		{"func len(text string) int { return 1 }", "src/Db.go, line 5: a companion file cannot declare len. "},
		{"type (\n\trow struct{}\n\terror interface{ text() string }\n)", "src/Db.go, line 7: a companion file cannot declare error. "},
		{"const x, true = 1, 2", "cannot declare true"},
		{"func main() {}", "cannot declare main"},
		{"func cap(text string) string { return text }\n\ntype uint32 string\n\ntype row struct{}\n\nfunc (row) len() int { return 1 }", ""},
		{"func size() int {\n\tlen := 1\n\treturn len\n}", ""},
	} {
		dir := project(t, map[string]string{
			"rex.toml":     "[package]\nname = \"lib\"\n",
			"src/Db.rex":   "export external make : Int -> Int\n",
			"src/Db.go":    "package lib\n\nfunc lib_Db_make(n int64) int64 { return n }\n\n" + tt.declares + "\n",
			"src/Main.rex": "import Db (make)\n\nexport\nmain _ = make 0\n",
		})
		t.Chdir(dir)
		_, programErr := check(t, filepath.Join(dir, "src/Main.rex"), "native").Go()
		p, err := CheckProject(dir, "native")
		if err != nil {
			t.Fatal(err)
		}
		_, checkErr := p.CheckGo()
		for _, err := range []error{programErr, checkErr} {
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("want %q, got %v", tt.want, err)
			}
		}
	}
}
