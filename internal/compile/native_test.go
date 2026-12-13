package compile

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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
	for i := range maxBuilds + 3 {
		make(fmt.Sprintf("a-%02d", i), time.Duration(i+2)*time.Hour, true)
	}
	for i := range 5 { // another command may be using these
		make(fmt.Sprintf("recent-%d", i), time.Second, true)
	}
	make("b-failed", time.Hour, false)
	make(newBuild+"interrupted", 2*leftover, false)
	make(newBuild+"running", time.Hour, false)
	make(oldBuild+"interrupted", 2*leftover, true)

	removeOldBuilds(cache)
	entries, _ := os.ReadDir(cache)
	left := map[string]bool{}
	for _, e := range entries {
		left[e.Name()] = true
	}
	for name, want := range map[string]bool{
		"a-00": true, fmt.Sprintf("a-%02d", maxBuilds-2): true, fmt.Sprintf("a-%02d", maxBuilds-1): false, fmt.Sprintf("a-%02d", maxBuilds+2): false,
		"recent-0": true, "recent-4": true, "b-failed": true,
		newBuild + "interrupted": false, newBuild + "running": true, oldBuild + "interrupted": false,
	} {
		if left[name] != want {
			t.Errorf("%s: still there: %v, want %v", name, left[name], want)
		}
	}
	if len(left) != maxBuilds+5+1 {
		t.Errorf("%d folders are left", len(left))
	}
}

// A build that fails leaves its source, and nothing that looks like a build.
func TestFailedBuild(t *testing.T) {
	files := map[string]string{
		"rex.toml":     app,
		"src/Nat.rex":  "export external f : Int -> Int\n",
		"src/Nat.go":   "package app\n\nfunc app_Nat_f(n int64) int64 { return n + }\n",
		"src/Main.rex": "import Nat (f)\n\nexport\nmain _ = f (-1)\n",
	}
	dir := project(t, files)
	for range 2 {
		_, err := build(t, dir, "src/Main.rex")
		if err == nil || !strings.Contains(err.Error(), "go build failed") {
			t.Fatalf("got %v", err)
		}
		_, source, _ := strings.Cut(err.Error(), "Generated Go source: ")
		if _, err := os.Stat(strings.TrimSpace(source)); err != nil {
			t.Error(err)
		}
		if got := builds(t, dir); !slices.Equal(got, []string{"Main-#-failed"}) {
			t.Errorf("builds: %v", got)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "src/Nat.go"), []byte("package app\n\nfunc app_Nat_f(n int64) int64 { return n + 1 }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := build(t, dir, "src/Main.rex"); err != nil {
		t.Error(err)
	}
}

// A build does not depend on the repository that the project is in.
func TestBuildInBrokenRepository(t *testing.T) {
	dir := project(t, map[string]string{"rex.toml": app, "src/Main.rex": hello("x"), ".git/HEAD": "nonsense"})
	if got, err := build(t, dir, "src/Main.rex"); got != "x\n" || err != nil {
		t.Errorf("%q, %v", got, err)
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
	if got := names(); !slices.Equal(got, []string{"app_nat_rex.go", "extra.go", "go.mod", "main.go", "notes.txt", "runtime.go"}) {
		t.Errorf("first: %v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "src/Main.rex"), []byte(hello("second")), 0644); err != nil {
		t.Fatal(err)
	}
	r := check(t, filepath.Join(dir, "src/Main.rex"), "native")
	if err := r.BuildGoIn(out, binary); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"extra.go", "go.mod", "main.go", "notes.txt", "runtime.go", "std_io_rex.go"}) {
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
	if err := r.BuildGoIn(out, binary); err == nil || !strings.Contains(err.Error(), "rex did not write extra.go and stdlib_json.go") {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}
}
