package codegen_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/programtest"
)

// What the runtime, the program and the companion files of the standard library call something at package level, or
// import, no other companion file can use, because all are in one Go package. So these names start in a way
// that the author of a companion file knows about.
var reservedInGo = regexp.MustCompile(`^(rex|Rex|Std_|Tuple[0-9]+$|main$)`)

// namesOfTheirOwn are what Go always has, but for what Rex needs. A companion file can declare them, as many do with min or cap.
var namesOfTheirOwn = slices.DeleteFunc(types.Universe.Names(), func(name string) bool { return slices.Contains(codegen.NamesOfGo, name) })

// TestNamesThatCompanionFilesCannotUse goes through everything that is in one package with a companion file.
func TestNamesThatCompanionFilesCannotUse(t *testing.T) {
	used := map[string]bool{}
	files := codegen.RuntimeFiles()
	companions, err := filepath.Glob("../stdlib/rexfiles/*.go")
	if err != nil || len(companions) == 0 {
		t.Fatal("no companion files: ", err)
	}
	for _, path := range companions {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(path)] = string(text)
	}
	large := make([]string, 300) // constructors, so many that it takes a larger number to tell them apart
	for i := range large {
		large[i] = fmt.Sprint("L", i)
	}
	for _, purpose := range []compile.Purpose{compile.Program, compile.Tests} {
		r, err := compile.Check(compile.Options{Path: programtest.Path("Main"), Target: "native", For: purpose, Contents: programtest.Contents(map[string]string{"Main": `
import Std:Map (fromList, toList)
import Std:Process (spawn)
import Std:String as S
import Std:Math (pi)

trait Sized a where
    size : a -> Int
    name : a -> String

type Shape a = Circle Float | Square a (Shape a) | Nothing

type Color = Red | Green

type Large = ` + strings.Join(large, " | ") + `

type Point = { x : Int, y : Float }

type One = One Int

impl Sized Int where
    size n = n
    name _ = "Int"

impl Sized (Shape a) where
    size s =
        match s
            when Square a _ ->
                size a
            when _ ->
                0
    name _ = "Shape"

total : (Sized a, Ord a) => [a] -> a -> Int
total xs least =
    match xs
        when [] ->
            0
        when [x | rest] ->
            if x < least then total rest least else size x + total rest least

long = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36]

all = "${fromList [(1, Red), (2, Green)]} ${(1, 2, 3, 4, 5, 6)} ${Point { x = S.length "x", y = pi }} ${One 1} ${total [Square 1 Nothing] Nothing} ${total long 1}"

pid = spawn \_ -> ()

test "all" =
    assert (all == "")

export
main _ = S.length all
`})})
		if err != nil {
			t.Fatal(err)
		}
		code, err := r.Go()
		if err != nil {
			t.Fatal(err)
		}
		files["main.go of "+strconv.Itoa(int(purpose))] = code["main.go"]
		files["externals.go of "+strconv.Itoa(int(purpose))] = code["externals.go"]
	}
	for name, text := range files {
		if strings.HasPrefix(name, "who/") { // a package of its own
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, text, 0)
		if err != nil {
			t.Fatal(err)
		}
		check := func(n *ast.Ident, what string) {
			if !reservedInGo.MatchString(n.Name) && n.Name != "_" {
				t.Errorf("%s: %s is %s", fset.Position(n.Pos()), n.Name, what)
			}
		}
		for _, i := range file.Imports {
			if i.Name == nil {
				i.Name = &ast.Ident{Name: strings.Trim(i.Path.Value, `"`), NamePos: i.Pos()}
			}
			check(i.Name, "the name of an import")
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					check(d.Name, "a function")
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						check(s.Name, "a type")
					case *ast.ValueSpec:
						for _, n := range s.Names {
							check(n, "a variable or constant")
						}
					}
				}
			}
		}
		for _, n := range file.Unresolved {
			if used[n.Name] = true; slices.Contains(namesOfTheirOwn, n.Name) {
				t.Errorf("%s: this uses %s of Go, which a companion file can replace", fset.Position(n.Pos()), n.Name)
			}
		}
	}
	for _, name := range codegen.NamesOfGo {
		if !used[name] {
			t.Errorf("nothing uses %s of Go, so a companion file could declare it", name)
		}
	}
}

// TestCompanionFileWithCommonNames builds a program whose companion file calls its own things as people do, and which
// rex check accepts.
func TestCompanionFileWithCommonNames(t *testing.T) {
	names := []string{"atomic", "compare", "debug", "e", "failure", "fmt", "goruntime", "http", "impl_Show_Int_show", "json", "jsonToRex", "list", "math",
		"mergeSort", "monitor", "mostKept", "os", "program", "runtime", "send", "strconv", "strings", "sync", "time", "trait_Show", "dict_Show_Int", "who"}
	code := "package app\n\nimport \"errors\"\n\nvar " + strings.Join(names, ", ") + " string\n\n"
	for _, name := range namesOfTheirOwn {
		code += "func " + name + "(a, b string) error { return errors.New(a + b) }\n\n"
	}
	code += `func app_Host_tried(f any, n int64) (int64, error) {
	err := rex_fail("small")
	if n > 10 {
		err = cap("lar", "ge")
	}
	if n > 100 {
		return rex__apply(f, n).(int64), nil
	}
	return 0, err
}
`
	main := writeProject(t, map[string]string{
		"rex.toml":     "[package]\nname = \"app\"\n",
		"src/Host.rex": "import Std:Result (Result)\n\nexport external tried : (Int -> Int) -> Int -> Result Int String\n",
		"src/Host.go":  code,
		"src/Main.rex": `import Std:IO (println)
import Std:Json (parse)
import Std:List (sort, map)
import Std:Process (spawn, receive, send, call)
import Std:String (toUpper)
import Host (tried)

export
main _ =
    let
        double = spawn \me ->
            let (n, reply) = receive me
            in send reply (2 * n)
        _ = println "${map (tried \n -> call double (\reply -> (n, reply))) (sort [1000, 1, 20])} ${parse "[1]"} ${toUpper "a"}"
    in 0
`,
	})
	r, err := compile.Check(compile.Options{Path: main, Target: "native", For: compile.Program})
	if err != nil {
		t.Fatal(err)
	}
	if exit, out := runNative(t, r); exit != 0 || out != "[Err small, Err large, Ok 2000] Ok JArr [JNum 1.0] A\n" {
		t.Error(exit, out)
	}
}

// writeProject writes the files of a project, and returns the path of src/Main.rex.
func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "src", "Main.rex")
}
