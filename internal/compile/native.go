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
	"strconv"
	"strings"
	"time"

	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/manifest"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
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
	prog, err = r.onlyAvailable(prog, func(ext *symbol.Symbol) bool {
		return !r.isHere(ext) && r.isForOtherTarget(ext)
	})
	if err != nil {
		return nil, err
	}
	companions, err := r.goCompanions(prog)
	if err != nil {
		return nil, err
	}
	emit := codegen.EmitGo
	if r.For == Tests {
		emit = codegen.EmitGoTests
	}
	code, err := emit(prog)
	if err != nil {
		return nil, errorf("%v", err)
	}
	files := Files(codegen.RuntimeFiles())
	files["main.go"] = code.Main
	files["go.mod"] = goMod("rex_program", r.goRequires()) // who is imported by that name
	if code.Externals != "" {
		files[externalsFile] = code.Externals
	}
	r.companions = map[string]*modules.File{}
	for _, m := range companions {
		// Go gives names such as x_test.go and x_windows.go a meaning, so they end
		// with something else. Some file systems ignore case
		name := strings.ToLower(notInNames.ReplaceAllString(strings.TrimPrefix(m.ID.Package+"_"+m.ID.Path, "_"), "_"))
		for files[name+"_rex.go"] != "" {
			name += "_"
		}
		files[name+"_rex.go"] = goPackageMain(m.Companion.Text)
		r.companions[name+"_rex.go"] = m.Companion
	}
	return files, nil
}

// externalsFile is the generated file with the functions that call those of companion files.
const externalsFile = "externals.go"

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
// form (//go:build ignore and package main) or the name of its own package. Every line stays where it is.
func goPackageMain(text string) string {
	if rest, ok := strings.CutPrefix(text, "//go:build ignore\n"); ok {
		text = "\n" + rest
	}
	return goPackage.ReplaceAllString(text, "package main")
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
// this one wants to use it. So if the binary is gone, this starts again. As long as
// use runs, nobody removes the build, see lockBuild.
func (r *Result) UseNative(use func(binary string) error) error {
	files, err := r.Go()
	if err != nil {
		return err
	}
	for try := 0; ; try++ {
		binary, unlock, err := r.buildNative(files)
		if err != nil {
			return err
		}
		err = use(binary)
		unlock()
		if !errors.Is(err, fs.ErrNotExist) || try == 3 {
			return err
		}
	}
}

// buildNative returns the path of the binary, and a function to call when nothing uses it any more.
func (r *Result) buildNative(files Files) (binary string, unlock func(), err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", nil, err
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
	binary = filepath.Join(dir, "program")
	use := func() error {
		unlock, _ = lockBuild(dir, false) // nothing happens if there is none
		now := time.Now()
		err := os.Chtimes(binary, now, now)
		if err != nil {
			unlock()
		}
		return err
	}
	if use() == nil { // it is there
		return binary, unlock, nil
	}

	if err := os.MkdirAll(cache, 0755); err != nil {
		return "", nil, errorf("cannot create the build folder: %v", err)
	}
	removeOldBuilds(cache)
	temp, err := os.MkdirTemp(cache, newBuild)
	if err != nil {
		return "", nil, errorf("cannot create the build folder: %v", err)
	}
	defer os.RemoveAll(temp)
	if err := r.goBuild(temp, files, filepath.Join(temp, "program")); err != nil {
		// Leave the source for a look at it
		failed := dir + "-failed"
		os.RemoveAll(failed)
		os.Rename(temp, failed)
		return "", nil, r.explain(err, files, failed, 0)
	}
	renamed := os.Rename(temp, dir)
	if err := use(); err != nil {
		return "", nil, errorf("cannot create the build folder: %v", cmp.Or(renamed, err))
	}
	return binary, unlock, nil // if it was not renamed, another command was faster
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
	const start = generatedMark + "\n\n"
	for name, text := range files {
		files[name] = start + text
	}
	others, err := removeGenerated(dir, files)
	if err != nil {
		return errorf("cannot clean up %s: %v", dir, err)
	}
	if err := r.goBuild(dir, files, binary); err != nil {
		hint := ""
		if len(others) > 0 {
			hint = fmt.Sprintf("\nThis version of rex did not write %s in %s. If nobody needs that, remove it", strings.Join(others, " and "), dir)
		}
		explained := *diag.Of(r.explain(err, files, dir, strings.Count(start, "\n")))
		explained.Msg += hint
		return &explained
	}
	return nil
}

// generatedMark is the first line of the files that BuildGoIn writes. Tools for
// Go know it as well.
const generatedMark = "// Code generated by rex. DO NOT EDIT."

// removeGenerated removes the Go files of the last time that are not needed any
// more. They would still be part of the program. It never removes a file without
// the mark, but returns the names of those.
func removeGenerated(dir string, files Files) (others []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if files[e.Name()] != "" || !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".go" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		text, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(string(text), generatedMark) {
			others = append(others, e.Name())
		} else if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	return others, nil
}

// goBuild writes files to a folder and builds them.
func (r *Result) goBuild(dir string, files Files, binary string) error {
	if err := files.write(dir); err != nil {
		return err
	}
	run := func(phase, what string, args ...string) error {
		defer r.phase(phase)()
		if out, err := goCommand(dir, args...).CombinedOutput(); err != nil {
			return &goError{what, err, string(out)}
		}
		return nil
	}
	if len(r.goRequires()) > 0 {
		if err := run("go mod tidy", "go mod tidy", "mod", "tidy"); err != nil {
			return err
		}
	}
	// Without these, the binary would depend on the folder and on the repository
	// that it is in
	return run("go build", "go build", "build", "-trimpath", "-buildvcs=false", "-o", binary, ".")
}

// goCommand returns a go command for a folder with generated code. That is a module of its own, and
// a workspace (go.work) in a folder above, which does not list it, must not make a difference.
func goCommand(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off")
	return cmd
}

// goError is a go command that failed.
type goError struct {
	command string
	err     error
	output  string
}

func (e *goError) Error() string { return fmt.Sprintf("%s failed: %v\n%s", e.command, e.err, e.output) }

// goMessage matches an error of the Go compiler: the file, the line and what is wrong.
var goMessage = regexp.MustCompile(`^(?:\./)?([\w.]+\.go):(\d+)(?::\d+)?: (.*)$`)

// goLine is a line of what Go says. If it is about no place, file is "".
type goLine struct {
	file string
	line int
	text string
}

// goErrors returns the errors in the output of go build, each with the lines after it that belong to it.
// Those start with a tab.
func goErrors(output string) [][]goLine {
	var found [][]goLine
	inError := false
	for _, text := range strings.Split(output, "\n") {
		rest, belongs := strings.CutPrefix(text, "\t")
		l := goLine{text: rest}
		if m := goMessage.FindStringSubmatch(rest); m != nil {
			l.file, l.text = m[1], m[3]
			l.line, _ = strconv.Atoi(m[2])
		}
		switch {
		case belongs && inError:
			found[len(found)-1] = append(found[len(found)-1], l)
		case !belongs:
			if inError = l.file != ""; inError {
				found = append(found, []goLine{l})
			}
		}
	}
	return found
}

// missingModule matches what Go says if a companion file imports a package that no module has that
// go.mod names.
var missingModule = regexp.MustCompile(`^(no required module provides package (\S+));`)

// explain says whose fault it is that go build fails: that of a companion file, of this compiler, or of
// something else, such as the installation of Go. dir has the code, and each file there has some lines more
// at its start than in files before.
func (r *Result) explain(err error, files Files, dir string, more int) error {
	failed, ok := err.(*goError)
	switch {
	case !ok:
		return errorf("%v", err)
	case errors.Is(failed.err, exec.ErrNotFound):
		return errorf("a native program is built with Go, but there is no command go. Install it from https://go.dev")
	case failed.command != "go build":
		return errorf("%v", err)
	}
	where := fmt.Sprintf("\n\nThe code of the program is in %s", dir)
	// place says where a line is, for the user: in a companion file or in the generated code
	place := func(l goLine) string {
		if c := r.companions[l.file]; c != nil {
			return fmt.Sprintf("%s, line %d: ", c.Name, l.line-more)
		}
		return fmt.Sprintf("%s, line %d: ", l.file, l.line)
	}
	// said returns an error as text. The reader knows the place of one of the lines. It comes first.
	said := func(lines []goLine, known int) string {
		text := "\n\n    " + lines[known].text
		for i, l := range lines {
			switch {
			case i == known:
			case l.file == "":
				text += "\n        " + l.text
			default:
				text += "\n    " + place(l) + l.text
			}
		}
		return text
	}
	found := goErrors(failed.output)
	// An error that has to do with a companion file is one of it, wherever Go finds it
	for _, lines := range found {
		i := slices.IndexFunc(lines, func(l goLine) bool { return r.companions[l.file] != nil })
		if i < 0 {
			continue
		}
		what, name := said(lines, i), r.companions[lines[i].file].Name
		if m := missingModule.FindStringSubmatch(lines[i].text); m != nil {
			what = fmt.Sprintf("\n\n    %s\n\nSay in the rex.toml of its package which Go module has it, and the version:\n\n    [go.requires]\n    %q = \"v1.2.3\"\n\nThat is right if %[2]s is a module itself. If it is only a package in one, write the path of the module, which is shorter.", m[1], m[2])
		}
		return errorf("%s does not compile. This is what Go says about line %d:%s%s", name, lines[i].line-more, what, where)
	}
	for _, lines := range found {
		if lines[0].file != externalsFile {
			continue
		}
		if ext := codegen.ExternalAt(files[externalsFile], lines[0].line, r.ir); ext != nil {
			head, _, _ := strings.Cut(codegen.GoSignature(*ext), " {\n")
			return r.sourceOf(ext.Sym.Module).Report(diag.Errorf("Wrong Go function", ext.Sym.Line,
				"the external '%s' and %s in its Go file have types that do not fit. For this external it has to be:\n\n    %s\n\nThis is what Go says:%s%s",
				ext.Sym.Name, codegen.CompanionName(ext.Sym), head, said(lines, 0), where))
		}
	}
	for _, lines := range found {
		if files[lines[0].file] != "" {
			lines[0].text = place(lines[0]) + lines[0].text
			return &diag.Diagnostic{Kind: compilerError, Msg: "Go cannot compile what rex made of this program. That is a mistake in rex and not in the program, so please report it. The first error is:" + said(lines, 0) + where}
		}
	}
	// Go does not complain about the code. It is too old, for example, or the disk is full
	return errorf("go build failed: %v\n\n%s\n%s", failed.err, strings.TrimRight(failed.output, "\n"), strings.TrimPrefix(where, "\n"))
}

// runGo runs a go command in a folder that the user knows.
func runGo(dir string, args ...string) error {
	if out, err := goCommand(dir, args...).CombinedOutput(); err != nil {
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
	fmt.Fprintln(h, runtime.GOOS, runtime.GOARCH, goVersion())
	for _, v := range []string{"GOFLAGS", "GOOS", "GOARCH", "CGO_ENABLED", "GOTOOLCHAIN"} {
		fmt.Fprintf(h, "%s=%s\n", v, os.Getenv(v))
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:16]
}

// goVersion returns the version of Go that is installed.
func goVersion() string {
	// Starting go takes longer than everything else that rex does for a program
	// that is built already, and it has its version in a file
	if path, err := exec.LookPath("go"); err == nil {
		if path, err = filepath.EvalSymlinks(path); err == nil {
			if version, err := os.ReadFile(filepath.Join(filepath.Dir(path), "..", "VERSION")); err == nil {
				return string(version)
			}
		}
	}
	version, _ := exec.Command("go", "env", "GOVERSION").Output()
	return string(version)
}

const (
	// maxBuilds is how many builds are kept. Those that were used a moment ago
	// do not count.
	maxBuilds  = 40
	recentTime = time.Minute

	// What these start with is never the name of a program
	newBuild = ".new-" // a folder that is not complete
	oldBuild = ".old-" // one that is being removed
	// leftover is how long such a folder can exist if nothing went wrong
	leftover = 24 * time.Hour
)

// isBuild matches the names of folders that this file creates: with a program or
// its tests, or not complete, or being removed.
var isBuild = regexp.MustCompile(`^(\.old-)?\w+(-tests)?-[0-9a-f]{16}(-failed)?$|^\.new-\d+$`)

// removeOldBuilds removes the builds that were not used for the longest time. It
// leaves everything alone that does not look like a build.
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
		if !e.IsDir() || !isBuild.MatchString(e.Name()) {
			continue
		}
		path := filepath.Join(cache, e.Name())
		age, err := sinceUsed(path)
		if err != nil {
			continue
		}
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
			removeBuild(b.path)
		}
	}
}

// sinceUsed returns how long ago a build was used. If it is not complete, its folder says so.
func sinceUsed(path string) (time.Duration, error) {
	info, err := os.Stat(filepath.Join(path, "program"))
	if err != nil {
		info, err = os.Stat(path)
	}
	if err != nil {
		return 0, err
	}
	return time.Since(info.ModTime()), nil
}

// removeBuild removes a build, unless something uses it or has done so a moment ago. That can have changed
// since its age was looked at, because removing others takes a while.
func removeBuild(path string) {
	if _, err := os.Stat(filepath.Join(path, "program")); err == nil {
		unlock, ok := lockBuild(path, true)
		defer unlock()
		if !ok {
			return
		}
	}
	if age, err := sinceUsed(path); err != nil || age <= recentTime {
		return
	}
	// Other commands never see half of it
	old := filepath.Join(filepath.Dir(path), oldBuild+filepath.Base(path))
	if os.Rename(path, old) == nil {
		os.RemoveAll(old)
	}
}

// lockBuild makes sure that nobody removes a build before the result is called. Many can have it like that at
// the same time. alone is for removing it, and says whether nobody has it. The system also takes the lock
// away when the process ends, whatever the reason is.
//
// Looking at the age is not enough. macOS checks a program that it does not know when it starts. If
// the file is moved then, even if it is moved back, it kills the program without a word or never lets it
// start, and the service that checks programs can crash, so that for minutes no new program starts at all.
func lockBuild(dir string, alone bool) (unlock func(), ok bool) {
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return func() {}, false
	}
	return func() { f.Close() }, lockFile(f, alone)
}
