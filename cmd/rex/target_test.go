package main

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Every command is for certain targets, and says what to run instead when a flag
// or a file asks for another one.
func TestCommandsAndTargets(t *testing.T) {
	const main = "import Std:IO (println)\n\nexport\nmain _ =\n    let _ = println \"hi\"\n    in 0\n"
	files := map[string]string{
		"src/Main.rex":         main,
		"src/Main.browser.rex": "web = 1\n",
		"src/Main.native.rex":  "server = 1\n",
		"src/Web.browser.rex":  main,
	}
	const run = "rex runs programs natively, and this one is for the browser. Write: rex build "
	const kinds = "Use --module=esm (the default), --module=cjs, --module=global or --module=global:Name"
	tests := []struct {
		args, want string // want is part of the error, or "" if it works
	}{
		{"src/Main.rex", ""},
		{"src/Main.native.rex", ""},
		{"--target=native src/Main.rex", ""},
		{"--target=browser src/Main.rex", run + "--target=browser src/Main.rex"},
		{"src/Main.browser.rex", run + "src/Main.browser.rex"},
		{"src/Web.browser.rex", run + "src/Web.browser.rex"},
		{"--target=browser src/Main.native.rex", "Leave out --target=browser"},
		{"build src/Main.native.rex", ""},
		{"build --target=browser src/Main.rex", ""},
		{"build src/Main.browser.rex", ""},
		{"build src/Web.browser.rex", ""},
		{"build --target=browser src/Main.browser.rex", ""},
		{"build --target=browser src/Main.native.rex", "Leave out --target=browser"},
		{"build --target=native src/Main.browser.rex", "Leave out --target=native"},
		{"build --keep-go src/Main.native.rex", ""},
		{"build --keep-go --target=browser src/Main.rex", "--keep-go keeps Go code, and this build is for the browser"},
		{"build --keep-go src/Main.browser.rex", "--keep-go keeps Go code, and this build is for the browser"},
		{"build", "Usage: rex build"},
		{"build src/Main.rex src/Web.browser.rex", "Usage: rex build"},
		{"types --target=browser src/Main.rex", ""},
		{"types src/Main.browser.rex", ""},
		{"types --target=browser src/Main.native.rex", "Leave out --target=browser"},
		{"graph src/Main.browser.rex", ""},
		{"graph --target=native src/Main.browser.rex", "Leave out --target=native"},
		{"test --target=native src/Main.native.rex", ""},
		{"test --target=browser src/Main.native.rex", "Leave out --target=browser"},
		{"--target=wasm src/Main.rex", "unknown target 'wasm'"},
		{"build --module=esm src/Web.browser.rex", ""},
		{"build --module=cjs src/Web.browser.rex", ""},
		{"build --module=global src/Web.browser.rex", ""},
		{"build --module=global:$my_App2 src/Web.browser.rex", ""},
		{"build --module=global:Þór src/Web.browser.rex", ""},
		{"build --module=cjs src/Main.rex", "--module is about JavaScript. Write: rex build --target=browser --module=cjs src/Main.rex"},
		{"build --module=weird src/Web.browser.rex", kinds},
		{"build --module= src/Web.browser.rex", kinds},
		{"build --module=Global:X src/Web.browser.rex", kinds},
		{"build --module=global: src/Web.browser.rex", "'' cannot be the name of a variable in JavaScript"},
		{"build --module=global:a;b src/Web.browser.rex", "'a;b' cannot be the name of a variable in JavaScript"},
		{"build --module=global:My.App src/Web.browser.rex", "'My.App' cannot be the name of a variable in JavaScript"},
		{"build --module=global:2x src/Web.browser.rex", "'2x' cannot be the name of a variable in JavaScript"},
		{"build --module=global:class src/Web.browser.rex", "'class' cannot be the name of a variable in JavaScript"},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			t.Parallel()
			r := rex(t, writeFiles(t, files), strings.Fields(tt.args)...)
			if tt.want == "" && r.exit != 0 || tt.want != "" && (r.exit != 1 || !strings.Contains(r.stderr, tt.want)) {
				t.Errorf("want %q: %+v", tt.want, r)
			}
			// What it says to run works
			if _, command, ok := strings.Cut(r.stderr, "Write: rex "); ok {
				if r := rex(t, writeFiles(t, files), strings.Fields(command)...); r.exit != 0 {
					t.Errorf("rex %s: %+v", command, r)
				}
			}
		})
	}
}

// What comes after the file of a program that is run is for the program. For other commands,
// options can be anywhere.
func TestOptionsAndArguments(t *testing.T) {
	const main = "import Std:IO (println)\n\nexport\nmain args =\n    let _ = println \"${args}\"\n    in 0\n"
	files := map[string]string{
		"src/Main.rex": main,
		"src/Todo.rex": "export\nmain _ = todo\n",
		"src/Test.rex": "test \"one\" =\n    assert true\n\ntest \"two\" =\n    assert true\n",
	}
	for _, tt := range []struct {
		args   string
		exit   int
		output string // of both kinds
	}{
		{"src/Main.rex a --safe b --module=x c --target=prod --time --help -v", 0, "[a, --safe, b, --module=x, c, --target=prod, --time, --help, -v]\n"},
		{"src/Main.rex a -- b", 0, "[a, --, b]\n"},
		{"src/Main.rex -- --safe", 0, "[--, --safe]\n"},
		{"src/Main.rex build", 0, "[build]\n"},
		{"--safe --target=native src/Main.rex --safe", 0, "[--safe]\n"},
		{"--safe src/Todo.rex", 1, "todo"},
		{"--saef src/Main.rex", 1, "there is no option --saef. rex --help lists all of them"},
		{"test src/Test.rex --only=one --target=browser", 0, "1 passed"},
		{"build src/Main.rex --out=out --target=browser", 0, "Built out/"},
		{"build src/Main.rex --out=program --target=native", 0, "Built program\n"},
		{"build src/Main.rex --keep-go", 0, "Built main. Its Go code is in main_go/\n"},
		{"types src/Main.rex --time", 0, "main : "},
		{"test --saef src/Test.rex", 1, "rex test has no option --saef"},
		{"types --out=x src/Main.rex", 1, "rex types has no option --out=x"},
		// What these commands were called before
		{"--test src/Test.rex --only=one", 0, "1 passed"},
		{"--compile src/Main.rex --out=out --target=browser", 0, "Built out/"},
		{"--compile src/Main.rex", 0, "Built dist/"},
		{"--compile-go src/Main.rex", 0, "Built main. Its Go code is in main_go/\n"},
		{"--types src/Main.rex", 0, "main : "},
		{"--graph src/Main.rex", 0, "digraph"},
	} {
		t.Run(tt.args, func(t *testing.T) {
			t.Parallel()
			r := rex(t, writeFiles(t, files), strings.Fields(tt.args)...)
			if r.exit != tt.exit || !strings.Contains(r.stdout+r.stderr, tt.output) {
				t.Errorf("want %q: %+v", tt.output, r)
			}
		})
	}
}

// The usage has every command, and it is no error to ask for it.
func TestHelp(t *testing.T) {
	for _, args := range []string{"--help", "-h", "help", "build --help", "test -h", "--test --help"} {
		r := rex(t, t.TempDir(), strings.Fields(args)...)
		if r.exit != 0 || r.stdout != usage+"\n" || r.stderr != "" {
			t.Errorf("rex %s: %+v", args, r)
		}
	}
	for _, command := range commands {
		if command != "help" && len(command) > 2 && !strings.Contains(usage, " "+command+" ") {
			t.Errorf("the usage lacks %s", command)
		}
	}
	if r := rex(t, t.TempDir()); r.exit != 1 || r.stderr != usage+"\n" {
		t.Errorf("without arguments: %+v", r)
	}
}

// Some editors write a byte order mark at the start of a file. It is no part of the text.
func TestByteOrderMark(t *testing.T) {
	const mark, code = "\ufeff", "import Lib (f)\nimport Std:IO (println)\n\nmain _ =\n    let _ = println \"${f 1}\"\n    in 0\n"
	files := map[string]string{
		"rex.toml":      "[package]\nname = \"app\"\n",
		"src/Main.rex":  mark + code,
		"src/Lib.rex":   mark + "export external f : Int -> Int\n",
		"src/Lib.go":    mark + "//go:build ignore\n\npackage app\n\nfunc app_Lib_f(n int64) int64 { return n + 1 }\n",
		"src/Lib.mjs":   mark + "export function f(n) { return n + 1; }\n",
		"src/Wrong.rex": mark + "f x = )\n",
		"src/Type.rex":  mark + "f = 1 + \"\"\n",
	}
	dir := writeFiles(t, files)
	if r := rex(t, dir, "src/Main.rex"); r.stdout != "2\n" || r.exit != 0 {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "build", "--keep-go", "src/Main.rex"); r.exit != 0 {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "build", "--target=browser", "src/Main.rex"); r.exit != 0 {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "types", "src/Wrong.rex"); !strings.Contains(r.stderr, "src/Wrong.rex:1:7 \n") || !strings.Contains(r.stderr, "1| f x = )\n") {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "types", "src/Type.rex"); !strings.Contains(r.stderr, "1| f = 1 + \"\"\n") {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "fmt", "--check", "src/Main.rex"); r.exit != 0 {
		t.Errorf("%+v", r)
	}
}

// Building makes a program that can be started, and replaces only programs.
func TestBuildReplacesOnlyPrograms(t *testing.T) {
	dir := writeFiles(t, map[string]string{"src/Notes.rex": "main _ = 7\n"})
	program := filepath.Join(dir, "notes")
	build := func(args ...string) cliResult { return rex(t, dir, append([]string{"build"}, args...)...) }
	runs := func(what, path string) {
		t.Helper()
		if err := exec.Command(path).Run(); err == nil || err.Error() != "exit status 7" {
			t.Errorf("%s: %v", what, err)
		}
	}
	for _, before := range []struct {
		what string
		file func() error
	}{
		{"nothing there", func() error { return nil }},
		{"the same program", func() error { return nil }},
		{"it cannot be started", func() error { return os.Chmod(program, 0644) }},
	} {
		if err := before.file(); err != nil {
			t.Fatal(err)
		}
		if r := build("src/Notes.rex"); r.exit != 0 || r.stdout != "Built notes\n" {
			t.Errorf("%s: %+v", before.what, r)
		}
		runs(before.what, program)
	}
	// A link stays one
	if err := os.Symlink("notes", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if r := build("--out=link", "src/Notes.rex"); r.exit != 0 {
		t.Errorf("a link: %+v", r)
	}
	if to, err := os.Readlink(filepath.Join(dir, "link")); to != "notes" || err != nil {
		t.Errorf("the link is gone: %s, %v", to, err)
	}
	runs("a link", filepath.Join(dir, "link"))
	if r := build("--out="+os.DevNull, "src/Notes.rex"); r.exit != 0 {
		t.Errorf("no file: %+v", r)
	}

	for _, before := range []struct {
		text string
		mode os.FileMode
	}{{"my notes", 0644}, {"#!/bin/sh\necho hi\n", 0755}, {"", 0644}} {
		if err := cmp.Or(os.Remove(program), os.WriteFile(program, []byte(before.text), before.mode)); err != nil {
			t.Fatal(err)
		}
		r := build("src/Notes.rex")
		text, _ := os.ReadFile(program)
		if r.exit != 1 || string(text) != before.text || !strings.Contains(r.stderr, "Write: rex build --out=notes-program src/Notes.rex") {
			t.Errorf("%q: %.20q: %+v", before.text, text, r)
		}
	}
	if r := build("--out=notes-program", "src/Notes.rex"); r.exit != 0 {
		t.Errorf("%+v", r)
	}
	runs("another name", program+"-program")
}
