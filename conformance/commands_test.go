package conformance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The checks in this file need more than compiling one program and looking at
// its output. They use known_failures.txt in the same way as the cases.

// command runs rex in a directory with the given files.
func command(t *testing.T, files map[string]string, args ...string) (dir string, r result) {
	t.Helper()
	dir = t.TempDir()
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	return dir, run(t, dir, compileTimeout, rexBinary(t), args...)
}

func TestProgramArguments(t *testing.T) {
	t.Parallel()
	_, r := command(t, map[string]string{"main.rex": `import Std:IO (println)
import Std:String (join)

export
main args =
    let _ = println (join "," args)
    in 0
`}, "main.rex", "one", "two words")
	problem := ""
	if r.exit != 0 || r.stdout != "one,two words\n" {
		problem = "main should get the arguments after the file name: " + r.String()
	}
	check(t, "commands/program-arguments", "native", problem)
}

// TestTwoProgramsInOneDirectory runs different programs at the same time in the
// same directory. Each has to run its own code.
func TestTwoProgramsInOneDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	names := []string{"a", "b", "c", "d"}
	for _, name := range names {
		writeFile(t, filepath.Join(dir, name+".rex"), fmt.Sprintf(`import Std:IO (println)

export
main _ =
    let _ = println "this is %s"
    in 0
`, name))
	}
	rex := rexBinary(t)
	problem := ""
	// One round can come out right by luck.
	for round := 0; round < 10 && problem == ""; round++ {
		results := make([]result, len(names))
		var wg sync.WaitGroup
		for i, name := range names {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i] = run(t, dir, compileTimeout, rex, name+".rex")
			}()
		}
		wg.Wait()
		for i, name := range names {
			if want := "this is " + name + "\n"; results[i].stdout != want {
				problem = fmt.Sprintf("running %s.rex: %s", name, results[i])
			}
		}
	}
	check(t, "commands/two-programs-in-one-directory", "native", problem)
}

// TestReproducibleOutput compiles one program several times. The generated code
// has to be the same each time, or builds are never served from a cache.
func TestReproducibleOutput(t *testing.T) {
	source := `import Std:IO (println)
import Std:Json (stringify, JNull)
import Std:Map as M

type Shape = Circle Int | Square Int

type Point = { x : Int, y : Int }

type Size = { w : Int, h : Int }

impl Show Shape where
    show s =
        match s
            when Circle r ->
                "circle ${r}"
            when Square a ->
                "square ${a}"

export
main _ =
    let
        point = Point 1 2
        _ = println "${M.size (M.fromList [(1, 2)])}${stringify JNull}"
        _ = println (show (Circle point.x))
    in 0
`
	tests := []struct {
		target string
		args   []string
		output string
		builds int // enough that equal output is never luck
	}{
		{"native", []string{"--compile-go", "main.rex"}, "main_go/main.go", 10},
		{"browser", []string{"--compile", "--target=browser", "main.rex"}, "dist/Main.mjs", 60},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()
			problem, first := "", ""
			for i := 0; i < tt.builds && problem == ""; i++ {
				dir, r := command(t, map[string]string{"main.rex": source}, tt.args...)
				if r.exit != 0 {
					t.Fatalf("does not compile: %s", r)
				}
				code, err := os.ReadFile(filepath.Join(dir, tt.output))
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					first = string(code)
				} else if string(code) != first {
					problem = fmt.Sprintf("build %d differs from the first one", i+1)
				}
			}
			check(t, "commands/reproducible-output", tt.target, problem)
		})
	}
}

// TestHelperThatEndsWithAssert runs tests that share a helper function whose
// last expression is an assert.
func TestHelperThatEndsWithAssert(t *testing.T) {
	files := map[string]string{"a.rex": `isPositive x =
    assert (x > 0)

test "helper" =
    isPositive 1
`}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			if _, r := command(t, files, "--test", "--target="+target, "a.rex"); r.exit != 0 || r.stdout != "1 passed, 0 failed\n" {
				problem = r.String()
			}
			check(t, "commands/test-helper-that-ends-with-assert", target, problem)
		})
	}
}

// packageWithCompanions is a project whose dependency implements an external
// in Go and in JavaScript.
var packageWithCompanions = map[string]string{
	"app/rex.toml":       "[package]\nname = \"app\"\nversion = \"0.1.0\"\n\n[dependencies]\nlib = { path = \"../lib\" }\n",
	"lib/rex.toml":       "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
	"lib/src/Native.rex": "export external twice : Int -> Int\n",
	"lib/src/Native.go":  "package lib\n\nfunc lib_Native_twice(n int64) int64 {\n\treturn n * 2\n}\n",
	"lib/src/Native.mjs": "export function twice(n) {\n    return n * 2;\n}\n",
	"app/src/Main.rex": `import Std:IO (println)
import lib:Native (twice)

export
main _ =
    let _ = println "${twice 21}"
    in 0

test "twice" =
    assert (twice 2 == 4)
`,
	"app/src/Other.rex": `import lib:Native (twice)

test "twice of twice" =
    assert (twice (twice 2) == 8)
`,
}

func TestPackageWithCompanions(t *testing.T) {
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, content := range packageWithCompanions {
				writeFile(t, filepath.Join(dir, name), content)
			}
			app := filepath.Join(dir, "app")

			compiled, program := compile(t, app, target, "src/Main.rex")
			problem := ""
			if compiled.exit != 0 {
				problem = "does not compile: " + compiled.String()
			} else if r := run(t, app, runTimeout, program[0], program[1:]...); r.exit != 0 || r.stdout != "42\n" {
				problem = "expected 42: " + r.String()
			}
			check(t, "commands/package-with-companion-files", target, problem)

			problem = ""
			r := run(t, app, compileTimeout, rexBinary(t), "--test", "--target="+target, "src/Main.rex")
			if r.exit != 0 || r.stdout != "1 passed, 0 failed\n" {
				problem = r.String()
			}
			check(t, "commands/test-package-with-companion-files", target, problem)

			problem = ""
			r = run(t, app, compileTimeout, rexBinary(t), "--test", "--target="+target, "src/Main.rex", "src/Other.rex")
			if r.exit != 0 || r.stdout != "1 passed, 0 failed\n1 passed, 0 failed\n" {
				problem = r.String()
			}
			check(t, "commands/test-several-files-with-companion-files", target, problem)
		})
	}
}

// TestCheckPackageThatImportsItself is what tea-rex does: its modules refer to
// each other by the name of the package.
func TestCheckPackageThatImportsItself(t *testing.T) {
	files := map[string]string{
		"rex.toml":       "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Greet.rex":  "import lib:Names (name)\n\nexport\ngreeting : String\ngreeting = \"hi \" ++ name\n",
		"src/Names.rex":  "export\nname : String\nname = \"Ann\"\n",
		"src/Native.rex": "export external twice : Int -> Int\n",
		"src/Native.go":  "package lib\n\nfunc lib_Native_twice(n int64) int64 {\n\treturn n * 2\n}\n",
		"src/Native.mjs": "export function twice(n) {\n    return n * 2;\n}\n",
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			problem := ""
			if _, r := command(t, files, "check", "--target="+target); r.exit != 0 {
				problem = r.String()
			}
			check(t, "commands/check-package-that-imports-itself", target, problem)
		})
	}
}

// TestLibraryWithMain covers a library in which main is a function like any
// other, as the one for <main> in an HTML library. Only a program starts with
// main.
func TestLibraryWithMain(t *testing.T) {
	t.Parallel()
	library := `%s
main : [String] -> String -> String
main children footer =
    match children
        when [child|_] ->
            "<main>" ++ child ++ "</main>" ++ footer
        when [] ->
            footer

test "main" =
    assert main ["text"] "!" == "<main>text</main>!"
`
	files := map[string]string{
		"rex.toml":        "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Html.rex":    fmt.Sprintf(library, "export"),
		"src/Private.rex": fmt.Sprintf(library, ""),
		"src/Main.rex": `import Html as H
import Std:IO (println)

export
main _ =
    let _ = println (H.main ["text"] "!")
    in 0
`,
	}
	const wrong = "main must have type"
	tests := []struct {
		args   string
		exit   int
		output string
	}{
		{"--test src/Html.rex", 0, "1 passed"},
		{"check", 0, ""},
		{"--types src/Private.rex", 0, "main : [String] -> String -> String"},
		{"src/Main.rex", 0, "<main>text</main>!"},
		{"--types src/Html.rex", 1, wrong},
		{"src/Html.rex", 1, wrong},
		{"build src/Html.rex", 1, wrong},
		{"--compile --target=browser src/Html.rex", 1, wrong},
	}
	problem := ""
	for _, tt := range tests {
		if _, r := command(t, files, strings.Fields(tt.args)...); r.exit != tt.exit || !strings.Contains(r.stdout+r.stderr, tt.output) {
			problem += fmt.Sprintf("rex %s: want exit %d and %q\n%s\n", tt.args, tt.exit, tt.output, r)
		}
	}
	check(t, "commands/library-with-main", "native", problem)
}

func TestFormatKeepsMultilineStrings(t *testing.T) {
	t.Parallel()
	source := "text =\n    \"\"\"\nimport b\nimport a\n\n\n\n\ttabbed   \n\"\"\"\n"
	dir, r := command(t, map[string]string{"a.rex": source}, "fmt", "a.rex")
	if r.exit != 0 {
		t.Fatal(r)
	}
	formatted, err := os.ReadFile(filepath.Join(dir, "a.rex"))
	if err != nil {
		t.Fatal(err)
	}
	problem := ""
	if string(formatted) != source {
		problem = fmt.Sprintf("the string changed.\nbefore: %q\nafter:  %q", source, formatted)
	}
	check(t, "commands/format-keeps-multiline-strings", "native", problem)
}

// TestEditorDiagnostics opens valid files in the language server, which should
// find nothing wrong with them.
func TestEditorDiagnostics(t *testing.T) {
	tests := []struct{ id, source string }{
		{"commands/editor-file-without-imports", "x = 1\n"},
		{"commands/editor-file-that-imports-a-module", "import Names (name)\n\ngreeting = \"hi \" ++ name\n"},
		{"commands/editor-file-that-imports-a-package", "import lib:Names (name)\n\ngreeting = \"hi \" ++ name\n"},
	}
	for _, tt := range tests {
		t.Run(filepath.Base(tt.id), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			names := "export\nname : String\nname = \"Ann\"\n"
			writeFile(t, filepath.Join(dir, "app/rex.toml"), packageWithCompanions["app/rex.toml"])
			writeFile(t, filepath.Join(dir, "lib/rex.toml"), packageWithCompanions["lib/rex.toml"])
			writeFile(t, filepath.Join(dir, "app/src/Names.rex"), names)
			writeFile(t, filepath.Join(dir, "lib/src/Names.rex"), names)
			file := filepath.Join(dir, "app/src/Open.rex")
			writeFile(t, file, tt.source)

			problem := ""
			messages, err := diagnose(rexBinary(t), filepath.Join(dir, "app"), file, tt.source)
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) > 0 {
				problem = "reported on a correct file: " + strings.Join(messages, "; ")
			}
			check(t, tt.id, "native", problem)
		})
	}
}

// diagnose opens one file in the language server and returns what it reports.
func diagnose(rex, dir, file, source string) ([]string, error) {
	cmd := exec.Command(rex, "lsp")
	cmd.Dir = dir
	var in strings.Builder
	send := func(message any) {
		body, _ := json.Marshal(message)
		fmt.Fprintf(&in, "Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	root := "file://" + filepath.ToSlash(dir)
	send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"rootUri": root}})
	send(map[string]any{"jsonrpc": "2.0", "method": "initialized", "params": map[string]any{}})
	send(map[string]any{"jsonrpc": "2.0", "method": "textDocument/didOpen", "params": map[string]any{
		"textDocument": map[string]any{"uri": "file://" + filepath.ToSlash(file), "languageId": "rex", "version": 1, "text": source},
	}})
	cmd.Stdin = strings.NewReader(in.String())
	timer := time.AfterFunc(30*time.Second, func() { cmd.Process.Kill() })
	defer timer.Stop()
	out, err := cmd.Output() // the server stops when its input ends
	if err != nil {
		return nil, fmt.Errorf("rex lsp: %w", err)
	}

	for _, part := range strings.Split(string(out), "Content-Length: ")[1:] {
		_, body, _ := strings.Cut(part, "\r\n\r\n")
		var message struct {
			Method string
			Params struct {
				Diagnostics []struct{ Message string }
			}
		}
		if err := json.Unmarshal([]byte(body), &message); err != nil {
			return nil, fmt.Errorf("rex lsp sent %q: %w", body, err)
		}
		if message.Method != "textDocument/publishDiagnostics" {
			continue
		}
		var messages []string
		for _, d := range message.Params.Diagnostics {
			messages = append(messages, d.Message)
		}
		return messages, nil
	}
	return nil, errors.New("rex lsp sent no diagnostics")
}
