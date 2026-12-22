package compile

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
)

const app = "[package]\nname = \"app\"\n"

// build builds a program in a project and returns what it prints.
func build(t *testing.T, dir, file string) (string, error) {
	t.Helper()
	t.Chdir(dir)
	var out []byte
	err := check(t, file, "native").UseNative(func(binary string) (err error) {
		out, err = exec.Command(binary).CombinedOutput()
		return err
	})
	return string(out), err
}

func hello(text string) string {
	return fmt.Sprintf("import Std:IO (println)\n\nexport\nmain _ =\n    let _ = println %q\n    in 0\n", text)
}

// builds returns the folders with builds, without their hashes.
func builds(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, ".cache", "rex-build"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		for _, part := range strings.Split(name, "-") {
			if len(part) == 16 {
				name = strings.Replace(name, part, "#", 1)
			}
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// The names of these programs are also what folders of unfinished and old
// builds were called.
func TestBuildFolders(t *testing.T) {
	dir := project(t, map[string]string{"rex.toml": app, "src/new.rex": hello("n"), "src/old.rex": hello("o")})
	for range 2 {
		for file, want := range map[string]string{"src/new.rex": "n\n", "src/old.rex": "o\n"} {
			if got, err := build(t, dir, file); got != want || err != nil {
				t.Errorf("%s: %q, %v", file, got, err)
			}
		}
		// Those that are old are builds like others
		cache := filepath.Join(dir, ".cache", "rex-build")
		entries, _ := os.ReadDir(cache)
		for _, e := range entries {
			old := time.Now().Add(-30 * 24 * time.Hour)
			os.Chtimes(filepath.Join(cache, e.Name(), "program"), old, old)
			os.Chtimes(filepath.Join(cache, e.Name()), old, old)
		}
		removeOldBuilds(cache)
	}
	if got := builds(t, dir); !slices.Equal(got, []string{"new-#", "old-#"}) {
		t.Errorf("builds: %v", got)
	}
}

func TestRemoveOldBuilds(t *testing.T) {
	cache := t.TempDir()
	make := func(name string, age time.Duration, program bool) {
		dir := filepath.Join(cache, name)
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if program {
			if err := os.WriteFile(filepath.Join(dir, "program"), nil, 0755); err != nil {
				t.Fatal(err)
			}
			os.Chtimes(filepath.Join(dir, "program"), at, at)
			at = time.Now() // only the program counts
		}
		os.Chtimes(dir, at, at)
	}
	named := func(name string, i int) string { return fmt.Sprintf("%s-%016x", name, i) }
	for i := range maxBuilds + 3 {
		make(named("a", i), time.Duration(i+2)*time.Hour, true)
	}
	for i := range 5 { // another command may be using these
		make(named("recent-tests", i), time.Second, true)
	}
	make(named("b", 0)+"-failed", time.Hour, false)
	make(newBuild+"123", 2*leftover, false)
	make(newBuild+"456", time.Hour, false)
	make(oldBuild+named("c", 0), 2*leftover, true)
	// If the folder is a link to somewhere, these can be there
	others := []string{"Documents", "Photos-2024", ".new-ideas", ".old-letters", "a-0", "main.go"}
	for _, name := range others {
		make(name, 100*leftover, false)
	}

	removeOldBuilds(cache)
	entries, _ := os.ReadDir(cache)
	left := map[string]bool{}
	for _, e := range entries {
		left[e.Name()] = true
	}
	for name, want := range map[string]bool{
		named("a", 0): true, named("a", maxBuilds-2): true, named("a", maxBuilds-1): false, named("a", maxBuilds+2): false,
		named("recent-tests", 0): true, named("recent-tests", 4): true, named("b", 0) + "-failed": true,
		newBuild + "123": false, newBuild + "456": true, oldBuild + named("c", 0): false,
	} {
		if left[name] != want {
			t.Errorf("%s: still there: %v, want %v", name, left[name], want)
		}
	}
	for _, name := range others {
		if !left[name] {
			t.Errorf("%s is gone", name)
		}
	}
	if len(left) != maxBuilds+5+1+len(others) {
		t.Errorf("%d folders are left", len(left))
	}

	// A command that found out about the age of a build before another one used it
	for name, want := range map[string]bool{named("recent-tests", 0): true, named("a", 0): false} {
		removeBuild(filepath.Join(cache, name))
		if _, err := os.Stat(filepath.Join(cache, name)); (err == nil) != want {
			t.Errorf("%s: still there: %v, want %v", name, err == nil, want)
		}
	}
}

// Nobody moves or removes a build as long as a program from it runs, or is being started, whatever the age
// of the build says.
func TestBuildInUse(t *testing.T) {
	dir := project(t, map[string]string{"rex.toml": app, "src/Main.rex": hello("x")})
	t.Chdir(dir)
	old := time.Now().Add(-time.Hour)
	var folder string
	err := check(t, "src/Main.rex", "native").UseNative(func(binary string) error {
		folder = filepath.Dir(binary)
		if err := os.Chtimes(binary, old, old); err != nil {
			return err
		}
		removeBuild(folder)
		// Another command can use it at the same time
		err := check(t, "src/Main.rex", "native").UseNative(func(again string) error {
			if again != binary {
				t.Errorf("used %s and %s", binary, again)
			}
			return os.Chtimes(binary, old, old)
		})
		removeBuild(folder)
		if out, err := exec.Command(binary).CombinedOutput(); string(out) != "x\n" || err != nil {
			t.Errorf("%q, %v", out, err)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	removeBuild(folder)
	if got := builds(t, dir); len(got) != 0 {
		t.Errorf("builds: %v", got)
	}
}

// A build that fails leaves its source, and nothing that looks like a build. The error says what has
// to change.
func TestFailedBuild(t *testing.T) {
	const right = "package app\n\nfunc app_Nat_f(n int64) int64 { return n + 1 }\n"
	for _, tt := range []struct {
		name, file string
		want       []string
	}{
		{"a mistake", "//go:build ignore\n\npackage app\n\nfunc app_Nat_f(n int64) int64 { return n + }\n",
			[]string{"src/Nat.go does not compile. This is what Go says about line 5:\n\n    syntax error"}},
		{"a wrong type in it", "package app\n\nfunc app_Nat_f(n int64) int64 {\n\treturn \"\"\n}\n",
			[]string{"src/Nat.go does not compile", "about line 4:\n\n    cannot use \"\""}},
		{"something that the program has too", right + "\nfunc rexInit() {}\n",
			[]string{"src/Nat.go does not compile", "about line 5:\n\n    ", "rexInit"}},
		{"a type that the program has too", right + "\ntype RexList struct{}\n",
			[]string{"src/Nat.go does not compile. This is what Go says about line 5:\n\n    ", "\n    runtime.go, line ", "RexList redeclared in this block"}},
		{"the same as in another companion file", right + "\nfunc helper() {}\n",
			[]string{"src/Nat.go does not compile. This is what Go says about line 5:\n\n    helper redeclared in this block\n    src/Also.go, line 5: other declaration of helper\n"}},
		{"a package that does not exist", "package app\n\nimport \"example.invalid/a/b\"\n\nfunc app_Nat_f(n int64) int64 { return b.F(n) }\n",
			[]string{"src/Nat.go does not compile. This is what Go says about line 3:\n\n    no required module provides package example.invalid/a/b\n\n", "in the rex.toml of its package", "\n    [go.requires]\n    \"example.invalid/a/b\" = \"v1.2.3\"\n\nThat is right if example.invalid/a/b is a module itself. If it is only a package in one, write the path of the module, which is shorter."}},
		{"too few arguments", "package app\n\nfunc app_Nat_f(n int64) int64 { return g(n) }\n\nfunc g(a, b int64) int64 { return a }\n",
			[]string{"about line 3:\n\n    not enough arguments in call to g\n        have (int64)\n        want (int64, int64)\n"}},
		{"another parameter", "package app\n\nfunc app_Nat_f(n string) int64 { return 1 }\n",
			[]string{"the external 'f' and app_Nat_f in its Go file have types that do not fit", "\n    func app_Nat_f(a1 int64) int64\n", "cannot use a0"}},
		{"one parameter more", "package app\n\nfunc app_Nat_f(n, m int64) int64 { return 1 }\n",
			[]string{"have types that do not fit", "\n    func app_Nat_f(a1 int64) int64\n", "not enough arguments in call to app_Nat_f\n        have (int64)\n        want (int64, int64)\n"}},
		{"another result", "package app\n\nfunc app_Nat_f(n int64) (int64, error) { return 1, nil }\n",
			[]string{"have types that do not fit", "\n    func app_Nat_f(a1 int64) int64\n"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := project(t, map[string]string{
				"rex.toml":     app,
				"src/Nat.rex":  "export external f : Int -> Int\n",
				"src/Nat.go":   tt.file,
				"src/Also.rex": "export external g : Int -> Int\n",
				"src/Also.go":  "package app\n\nfunc app_Also_g(n int64) int64 { return n }\n\nfunc helper() {}\n",
				"src/Main.rex": "import Nat (f)\nimport Also (g)\n\nexport\nmain _ = g (f (-1))\n",
			})
			for range 2 {
				_, err := build(t, dir, "src/Main.rex")
				if err == nil {
					t.Fatal("no error")
				}
				for _, want := range tt.want {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("want %q, got %v", want, err)
					}
				}
				_, source, _ := strings.Cut(err.Error(), "The code of the program is in ")
				if _, err := os.Stat(filepath.Join(source, "main.go")); err != nil {
					t.Error(err)
				}
				if got := builds(t, dir); !slices.Equal(got, []string{"Main-#-failed"}) {
					t.Errorf("builds: %v", got)
				}
			}
			r := check(t, filepath.Join(dir, "src/Main.rex"), "native")
			if err := r.BuildGoIn(filepath.Join(dir, "go"), filepath.Join(dir, "program")); err == nil || !strings.Contains(err.Error(), tt.want[0]) {
				t.Errorf("--compile-go: %v", err)
			}
			if err := os.WriteFile(filepath.Join(dir, "src/Nat.go"), []byte(right), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := build(t, dir, "src/Main.rex"); err != nil {
				t.Error(err)
			}
		})
	}
}

// A companion function gets records, tuples and functions as any. Those that the program has in
// another form would have another type, so it is an error if it asks for the one that they have now.
func TestCompanionFunctionsGetAny(t *testing.T) {
	for rex, goType := range map[string]string{"P": "Rex_P", "(Int, Int)": "Tuple2", "(Int -> Int)": "func(any) any"} {
		dir := project(t, map[string]string{
			"rex.toml":     app,
			"src/Nat.rex":  "export type P = { x : Int }\n\nexport external f : " + rex + " -> Int\n",
			"src/Nat.go":   "package app\n\nfunc app_Nat_f(x " + goType + ") int64 { return 1 }\n",
			"src/Main.rex": "import Nat (f)\n\nexport\nmain _ = f (error \"\")\n",
		})
		if _, err := build(t, dir, "src/Main.rex"); err == nil || !strings.Contains(err.Error(), "func app_Nat_f(a1 any) int64") {
			t.Errorf("%s as %s: %v", rex, goType, err)
		}
	}
}

// If the mistake is in no companion file, the compiler made it.
func TestMistakeOfTheCompiler(t *testing.T) {
	r := &Result{companions: map[string]*modules.File{"app_nat_rex.go": {Name: "src/Nat.go"}}}
	output := "# rex_program\n./main.go:76:6: declared and not used: x_2\n./main.go:80:2: undefined: y\n"
	files := Files{"main.go": "package main\n", "app_nat_rex.go": "package main\n"}
	err := r.explain(&goError{"go build", errors.New("exit status 1"), output}, files, "/build", 0)
	for _, want := range []string{"That is a mistake in rex and not in the program", "\n\n    main.go, line 76: declared and not used: x_2\n", "is in /build"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if d := diag.Of(err); d.Kind != compilerError {
		t.Errorf("kind: %s", d.Kind)
	}
	for _, output := range []string{ // this is about a file that is not in the program, or about no file
		"# rex_program\n./extra.go:3:1: undefined: z\n",
		"go: downloading go1.23.0 (darwin/arm64)\ngo: download go1.23.0: no such host\n",
		"failed to initialize build cache at /cache: mkdir /cache: permission denied\n",
		"# rex_program\nruntime.main_main·f: write /tmp/x: no space left on device\n",
	} {
		err := r.explain(&goError{"go build", errors.New("exit status 1"), output}, files, "/build", 0)
		if d := diag.Of(err); d == nil || d.Kind == compilerError || !strings.Contains(d.Msg, output) || !strings.Contains(d.Msg, "go build failed: exit status 1") || strings.Contains(d.Msg, "mistake in rex") {
			t.Errorf("after %q, got %v", output, err)
		}
	}
	err = r.explain(&goError{"go build", &exec.Error{Name: "go", Err: exec.ErrNotFound}, ""}, files, "/build", 0)
	if err == nil || !strings.Contains(err.Error(), "there is no command go") {
		t.Errorf("without Go: %v", err)
	}
}

// A build does not depend on the repository that the project is in.
func TestBuildInBrokenRepository(t *testing.T) {
	dir := project(t, map[string]string{"rex.toml": app, "src/Main.rex": hello("x"), ".git/HEAD": "nonsense"})
	if got, err := build(t, dir, "src/Main.rex"); got != "x\n" || err != nil {
		t.Errorf("%q, %v", got, err)
	}
}

// The code is a Go module of its own, so a workspace around the project does not matter.
func TestBuildInWorkspace(t *testing.T) {
	dir := project(t, map[string]string{
		"go.work":          "go 1.24\n\nuse ./other\n",
		"other/go.mod":     "module other\n\ngo 1.24\n",
		"app/rex.toml":     app,
		"app/src/Main.rex": "external double : Int -> Int\n" + strings.ReplaceAll(hello("${double 21}"), `\"`, `"`),
		"app/src/Main.go":  "package app\n\nfunc app_Main_double(n int64) int64 { return 2 * n }\n",
	})
	t.Setenv("GOWORK", "") // found from the current directory
	if got, err := build(t, filepath.Join(dir, "app"), "src/Main.rex"); got != "42\n" || err != nil {
		t.Errorf("%q, %v", got, err)
	}
	p, err := CheckProject(filepath.Join(dir, "app"), "native")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.CheckGo(); err != nil {
		t.Error(err)
	}
}

// The folder of --compile-go belongs to the user, who can also put files there.
// Only those from the last time have to go.
func TestBuildGoTwice(t *testing.T) {
	dir := project(t, map[string]string{
		"rex.toml":     app,
		"src/Nat.rex":  "export external f : Int -> Int\n",
		"src/Nat.go":   "//go:build ignore\n\npackage app\n\nfunc app_Nat_f(n int64) int64 { return n + 1 }\n\nfunc helper() *Tuple4 { return nil }\n",
		"src/Main.rex": "import Nat (f)\n\nexport\nmain _ = f (-1)\n",
		"go/notes.txt": "mine",
		"go/extra.go":  "package main\n\nvar mine = 1\n",
	})
	out, binary := filepath.Join(dir, "go"), filepath.Join(dir, "program")
	names := func() []string {
		entries, _ := os.ReadDir(out)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}
	if err := check(t, filepath.Join(dir, "src/Main.rex"), "native").BuildGoIn(out, binary); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"actors.go", "app_nat_rex.go", "externals.go", "extra.go", "go.mod", "main.go", "notes.txt", "runtime.go", "who"}) {
		t.Errorf("first: %v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "src/Main.rex"), []byte(hello("second")), 0644); err != nil {
		t.Fatal(err)
	}
	r := check(t, filepath.Join(dir, "src/Main.rex"), "native")
	if err := r.BuildGoIn(out, binary); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"actors.go", "externals.go", "extra.go", "go.mod", "main.go", "notes.txt", "runtime.go", "std_io_rex.go", "who"}) {
		t.Errorf("second: %v", got)
	}
	if got, err := exec.Command(binary).Output(); string(got) != "second\n" || err != nil {
		t.Errorf("%q, %v", got, err)
	}

	// Files without the mark of the compiler stay, also when they are in the way
	other := filepath.Join(out, "stdlib_json.go")
	if err := os.WriteFile(other, []byte("package main\n\nfunc f() { missing() }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := r.BuildGoIn(out, binary); err == nil || !strings.Contains(err.Error(), "This version of rex did not write extra.go and stdlib_json.go in ") {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}
}
