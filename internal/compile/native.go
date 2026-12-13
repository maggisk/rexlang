package compile

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/manifest"
)

// Files holds the contents of generated files by name, which can have folders.
type Files map[string]string

// Go returns the files of the program as a Go module.
func (r *Result) Go() (Files, error) {
	prog, err := r.IR()
	if err != nil {
		return nil, err
	}
	defer r.phase("Go code")()
	if err := r.checkGoFunctions(prog); err != nil {
		return nil, err
	}
	emit := codegen.EmitGo
	if r.For == Tests {
		emit = codegen.EmitGoTests
	}
	main, err := emit(prog)
	if err != nil {
		return nil, errorf("%v", err)
	}
	files := Files{
		"main.go":    main,
		"runtime.go": codegen.RuntimeSource(),
		"go.mod":     goMod("rex_program", r.goRequires()),
	}
	for _, m := range codegen.CompanionModules(prog) {
		file := r.sourceOf(m).Companion
		// Go gives names such as x_test.go and x_windows.go a meaning, so they end
		// with something else. Some file systems ignore case
		name := strings.ToLower(notInNames.ReplaceAllString(strings.TrimPrefix(m.Package+"_"+m.Path, "_"), "_"))
		for files[name+"_rex.go"] != "" {
			name += "_"
		}
		files[name+"_rex.go"] = goPackageMain(file.Text)
	}
	return files, nil
}

// notInNames matches what the names of generated files do not contain.
var notInNames = regexp.MustCompile(`\W`)

// goMod returns a go.mod file.
func goMod(module string, requires map[string]string) string {
	text := fmt.Sprintf("module %s\n\ngo 1.24\n", module)
	if len(requires) > 0 {
		text += "\nrequire (\n"
		for _, path := range slices.Sorted(maps.Keys(requires)) {
			text += fmt.Sprintf("\t%s %s\n", path, requires[path])
		}
		text += ")\n"
	}
	return text
}

var goPackage = regexp.MustCompile(`(?m)^package\s+\w+`)

// goPackageMain makes a companion file part of the program. It can have the old
// form (//go:build ignore and package main) or the name of its own package.
func goPackageMain(text string) string {
	return goPackage.ReplaceAllString(strings.TrimPrefix(text, "//go:build ignore\n"), "package main")
}

// ---------------------------------------------------------------------------
// Building
// ---------------------------------------------------------------------------

// UseNative builds the program and calls use with the path of the binary.
//
// Every version of every program has a folder of its own in .cache, named after
// everything that the binary depends on. If it is there, nothing has to be built.
// A new one is created somewhere else and then moved there, so it is always
// complete, and any number of commands can do this at the same time.
//
// Another command can remove a build that was not used for a while, just when
// this one wants to use it. So if the binary is gone, this starts again.
func (r *Result) UseNative(use func(binary string) error) error {
	files, err := r.Go()
	if err != nil {
		return err
	}
	for try := 0; ; try++ {
		binary, err := r.buildNative(files)
		if err != nil {
			return err
		}
		if err := use(binary); !errors.Is(err, fs.ErrNotExist) || try == 3 {
			return err
		}
	}
}

func (r *Result) buildNative(files Files) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root := manifest.FindProjectRoot(cwd)
	if root == "" {
		root = cwd
	}
	cache := filepath.Join(root, ".cache", "rex-build")
	program := notInNames.ReplaceAllString(r.Entry.ID.Path, "_")
	if r.For == Tests {
		program += "-tests"
	}
	dir := filepath.Join(cache, program+"-"+files.hash())
	binary := filepath.Join(dir, "program")
	now := time.Now()
	if err := os.Chtimes(binary, now, now); err == nil { // it exists, and is used
		return binary, nil
	}

	if err := os.MkdirAll(cache, 0755); err != nil {
		return "", errorf("cannot create the build folder: %v", err)
	}
	removeOldBuilds(cache)
	temp, err := os.MkdirTemp(cache, newBuild)
	if err != nil {
		return "", errorf("cannot create the build folder: %v", err)
	}
	defer os.RemoveAll(temp)
	if err := r.goBuild(temp, files, filepath.Join(temp, "program")); err != nil {
		// Leave the source for a look at it
		failed := dir + "-failed"
		os.RemoveAll(failed)
		os.Rename(temp, failed)
		return "", errorf("%v\nGenerated Go source: %s", err, filepath.Join(failed, "main.go"))
	}
	if err := os.Rename(temp, dir); err != nil {
		// Another command was faster
		if _, missing := os.Stat(binary); missing != nil {
			return "", errorf("cannot create the build folder: %v", err)
		}
	}
	return binary, nil
}

// BuildGoIn writes the Go files to a folder that the user can look at, and
// builds them.
func (r *Result) BuildGoIn(dir, binary string) error {
	files, err := r.Go()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return errorf("cannot create %s: %v", dir, err)
	}
	if err := r.goBuild(dir, files, binary); err != nil {
		return errorf("%v\nGenerated Go source: %s", err, filepath.Join(dir, "main.go"))
	}
	return nil
}

// goBuild writes files to a folder and builds them.
func (r *Result) goBuild(dir string, files Files, binary string) error {
	if err := files.write(dir); err != nil {
		return err
	}
	run := func(phase, what string, args ...string) error {
		defer r.phase(phase)()
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s failed: %v\n%s", what, err, out)
		}
		return nil
	}
	if len(r.goRequires()) > 0 {
		if err := run("go mod tidy", "go mod tidy", "mod", "tidy"); err != nil {
			return err
		}
	}
	// Without -trimpath, the folder would be part of the binary
	return run("go build", "go build", "build", "-trimpath", "-o", binary, ".")
}

// runGo runs a go command in a folder that the user knows.
func runGo(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return errorf("go %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return nil
}

func (f Files) write(dir string) error {
	for name, text := range f {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			return err
		}
	}
	return nil
}

// hash returns a name for what is in the files and how Go builds them.
func (f Files) hash() string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(f)) {
		fmt.Fprintf(h, "%s %d\n%s", name, len(f[name]), f[name])
	}
	fmt.Fprintln(h, runtime.GOOS, runtime.GOARCH)
	for _, v := range []string{"GOFLAGS", "GOOS", "GOARCH", "CGO_ENABLED", "GOTOOLCHAIN"} {
		fmt.Fprintf(h, "%s=%s\n", v, os.Getenv(v))
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:16]
}

const (
	// maxBuilds is how many builds are kept. Those that were used a moment ago
	// do not count.
	maxBuilds  = 40
	recentTime = time.Minute

	newBuild = "new-" // starts the name of a folder that is not complete
	oldBuild = "old-" // of one that is being removed
	// leftover is how long such a folder can exist if nothing went wrong
	leftover = 24 * time.Hour
)

// removeOldBuilds removes the builds that were not used for the longest time.
func removeOldBuilds(cache string) {
	entries, err := os.ReadDir(cache)
	if err != nil {
		return
	}
	type build struct {
		path string
		age  time.Duration
	}
	var builds []build
	for _, e := range entries {
		path := filepath.Join(cache, e.Name())
		info, err := os.Stat(filepath.Join(path, "program"))
		if err != nil {
			info, err = e.Info()
		}
		if err != nil {
			continue
		}
		age := time.Since(info.ModTime())
		if strings.HasPrefix(e.Name(), newBuild) || strings.HasPrefix(e.Name(), oldBuild) {
			if age > leftover {
				os.RemoveAll(path)
			}
		} else if age > recentTime {
			builds = append(builds, build{path, age})
		}
	}
	slices.SortFunc(builds, func(a, b build) int { return cmp.Compare(a.age, b.age) })
	for i, b := range builds {
		if i >= maxBuilds {
			// Other commands never see half of it
			old := filepath.Join(cache, oldBuild+filepath.Base(b.path))
			if os.Rename(b.path, old) == nil {
				os.RemoveAll(old)
			}
		}
	}
}
