// Command rex is the RexLang compiler and runtime.
package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/maggisk/rexlang/internal/callgraph"
	"github.com/maggisk/rexlang/internal/codegen"
	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/lsp"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/types"
)

// version is set at build time via -ldflags "-X main.version=v1.2.3".
// Falls back to "dev" for development builds and go install without ldflags.
var version = "dev"

// compileTiming tracks per-phase timing when --time is active.
var compileTiming = &timing{}

const usage = `Usage: rex <file.rex> [args...]           run a program. All that comes after the file belongs to it
       rex build <file.rex>               make a program that runs without rex. --out=<path> says where
       rex --test <file.rex>...           run tests. --only=<text> takes those with a name that contains it,
                                          and --target=browser runs them as JavaScript
       rex --compile --target=browser <file.rex>
                                          compile to JavaScript. --out=<dir> says where, instead of dist, and
                                          --module=esm, cjs, global or global:<name> what kind of module
       rex --compile-go <file.rex>        compile to Go, and keep the code in <name>_go
       rex --types <file.rex>             show the types of all definitions
       rex --graph <file.rex>             show what calls what, for Graphviz
       rex check                          check the package in this directory and its companion files.
                                          --target=browser is for those in JavaScript
       rex fmt <file.rex>...              format files. --check and --diff only say what would change
       rex lsp                            start the language server, for editors
       rex init                           create a rex.toml
       rex install                        fetch the dependencies in rex.toml
       rex install <path>                 add a package in another directory
       rex install <git-url> <ref>        add a package from Git
       rex --version                      show the version
       rex --help                         show this

Options for every command that compiles. To run a program, they come before the file:
       --safe                             a todo that is left is an error
       --time                             show how long each step takes`

// commands has the words that are no file to run.
var commands = []string{
	"build", "check", "fmt", "init", "install", "lsp", "help", "--help", "-h", "--version", "-v",
	"--test", "--compile", "--compile-go", "--types", "--graph",
}

// options holds the flags that can stand anywhere on the command line, except after a program that is run.
type options struct {
	target   string // native or browser
	module   string // the kind of JavaScript module: esm, cjs, global or global:Name
	safe     bool   // a todo that is left is an error
	finished bool   // the command makes something to keep, so the same holds
}

// readArgs takes the options of rex out of the command line. The rest starts with the command, or with the file
// of a program. What follows such a file is for the program, whatever it looks like.
func readArgs(all []string) (opts options, args []string) {
	opts.module = "esm"
	for i, a := range all {
		switch {
		case a == "--safe":
			opts.safe = true
		case strings.HasPrefix(a, "--target="):
			opts.target = strings.TrimPrefix(a, "--target=")
		case strings.HasPrefix(a, "--module="):
			opts.module = strings.TrimPrefix(a, "--module=")
		case a == "--time":
			compileTiming.enabled = true
			compileTiming.start = time.Now()
		case a == "--help" || a == "-h": // also after a command
			return opts, []string{a}
		case len(args) == 0 && !slices.Contains(commands, a):
			return opts, all[i:]
		default:
			args = append(args, a)
		}
	}
	return opts, args
}

func main() {
	opts, args := readArgs(os.Args[1:])
	if len(args) == 0 {
		exitUsage(usage)
	}
	if opts.target != "" && opts.target != "native" && opts.target != "browser" {
		failUsage("unknown target '%s'. Use --target=native or --target=browser.", opts.target)
	}

	if err := codegen.CheckModule(opts.module); err != nil {
		failUsage("%v", err)
	}

	command, args := args[0], args[1:]
	switch command {
	case "help", "--help", "-h":
		fmt.Println(usage)
	case "--version", "-v":
		fmt.Printf("rex %s\n", version)
	case "init":
		runInit()
	case "install":
		runInstall(args)
	case "fmt":
		runFmt(args)
	case "lsp":
		lsp.Run()
	case "check":
		opts.checkProject()
	case "build":
		out, file := outAndFile(args, "Usage: rex build [--out=<path>] <file.rex>")
		opts.finished = true
		opts.build(file, out)
	case "--compile":
		const usage = "Usage: rex --compile --target=browser [--out=<dir>] <file.rex>"
		if opts.target == "" {
			exitUsage(usage)
		}
		out, file := outAndFile(args, usage)
		opts.finished = true
		opts.compileJavaScript(file, out)
	case "--compile-go":
		opts.finished = true
		opts.compileGo(onlyFile(args, "Usage: rex --compile-go <file.rex>"))
	case "--types":
		opts.showTypes(onlyFile(args, "Usage: rex --types <file.rex>"))
	case "--graph":
		opts.showGraph(onlyFile(args, "Usage: rex --graph <file.rex>"))
	case "--test":
		var only string
		var files []string
		for _, a := range args {
			if pattern, ok := strings.CutPrefix(a, "--only="); ok {
				only = pattern
			} else {
				files = append(files, a)
			}
		}
		if len(files) == 0 {
			exitUsage("Usage: rex --test [--target=browser] [--safe] [--only=<pattern>] <file.rex> [file.rex ...]")
		}
		opts.finished = true
		if !opts.runTestFiles(files, only) {
			os.Exit(1)
		}
	default:
		if strings.HasPrefix(command, "-") {
			failUsage("there is no option %s. rex --help lists all of them", command)
		}
		opts.run(command, args)
	}
}

func exitUsage(text string) {
	fmt.Fprintln(os.Stderr, text)
	os.Exit(1)
}

// outAndFile reads --out= and the name of the only file.
func outAndFile(args []string, usage string) (out, file string) {
	var files []string
	for _, a := range args {
		if path, ok := strings.CutPrefix(a, "--out="); ok {
			out = path
		} else {
			files = append(files, a)
		}
	}
	return out, onlyFile(files, usage)
}

func onlyFile(args []string, usage string) string {
	if len(args) != 1 {
		exitUsage(usage)
	}
	return args[0]
}

// commandFor says how to make a program from a file for a target.
var commandFor = map[string]string{"native": "rex build", "browser": "rex --compile --target=browser"}

// fileFor returns the file that a program starts with, and settles the target. A
// file for one target, such as Foo.browser.rex, stands for the module Foo on that
// target. only is the target that the command is for, or "" if it is for all.
func (o *options) fileFor(path, only string) string {
	base, target := modules.SplitTarget(path)
	switch {
	case only != "" && o.target != "" && o.target != only:
		failUsage("this command is for the %s target, not for %s. Write: %s %s", only, o.target, commandFor[o.target], path)
	case only != "" && target != "" && target != only:
		failUsage("%s is for the %s target, and this command is for %s. Write: %s %s", path, target, only, commandFor[target], path)
	case o.target != "" && target != "" && o.target != target:
		failUsage("%s is for the %s target, not for %s. Leave out --target=%s", path, target, o.target, o.target)
	}
	o.target = cmp.Or(only, target, o.target, "native")
	if target == "" {
		return path
	}
	if _, err := os.Stat(base); err != nil {
		return path // the module is only for this target
	}
	fmt.Fprintf(os.Stderr, "Note: resolved %s → %s + %s overlay\n", filepath.Base(path), filepath.Base(base), target)
	return base
}

// failUsage ends the command because of how it was called.
func failUsage(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%sError%s: %s\n", colorRed, colorReset, fmt.Sprintf(format, args...))
	os.Exit(1)
}

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

func (o options) run(path string, programArgs []string) {
	r := o.mustCheck(o.fileFor(path, "native"), compile.Program)
	err := r.UseNative(func(binary string) error {
		compileTiming.print()
		cmd := exec.Command(binary, programArgs...)
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		return cmd.Run()
	})
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exitCode(exit, os.Stderr))
	} else if err != nil {
		fail(err)
	}
}

// exitCode returns the exit code of a program that failed. If it did not end by itself, it can not have
// said why. Then this does, and the code is the one that a shell would give it.
func exitCode(exit *exec.ExitError, stderr io.Writer) int {
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		fmt.Fprintf(stderr, "The program did not end by itself. A signal stopped it: %s\n", status.Signal())
		return 128 + int(status.Signal())
	}
	return exit.ExitCode()
}

func (o options) build(path, out string) {
	path = o.fileFor(path, "native")
	if out == "" {
		out = strings.ToLower(strings.TrimSuffix(filepath.Base(path), ".rex"))
	}
	r := o.mustCheck(path, compile.Program)
	if real, err := filepath.EvalSymlinks(out); err == nil && !isProgram(real) {
		failUsage("%s is a file, but no program, so this does not replace it. Give the program another name. Write: rex build --out=%[1]s-program %s", out, path)
	}
	var program []byte
	err := r.UseNative(func(binary string) (err error) {
		program, err = os.ReadFile(binary)
		return err
	})
	if err == nil {
		err = writeProgram(out, program)
	}
	if err != nil {
		fail(err)
	}
	compileTiming.print()
	fmt.Printf("Built %s\n", out)
}

// writeProgram makes a file that can be started, whatever was there before.
func writeProgram(path string, program []byte) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	// A new file has the right mode, and it can replace a program that is running
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return os.WriteFile(path, program, 0755)
}

// isProgram reports whether a file can be started, or could be if its mode said so. Anything that is no
// ordinary file, such as /dev/null, counts too, because nothing gets lost there.
func isProgram(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 != 0 || info.Size() == 0 {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	start := make([]byte, 4)
	io.ReadFull(f, start)
	// Linux, macOS (also for two processors at once) and Windows
	return slices.Contains([]string{"\x7fELF", "\xcf\xfa\xed\xfe", "\xca\xfe\xba\xbe"}, string(start)) || string(start[:2]) == "MZ"
}

// compileGo keeps the generated Go code in <name>_go/.
func (o options) compileGo(path string) {
	path = o.fileFor(path, "native")
	r := o.mustCheck(path, compile.Program)
	out := strings.TrimSuffix(filepath.Base(path), ".rex")
	dir := out + "_go"
	binary, err := filepath.Abs(out)
	if err == nil {
		err = r.BuildGoIn(dir, binary)
	}
	if err != nil {
		fail(err)
	}
	fmt.Printf("Compiled %s → %s (%s)\n", path, out, filepath.Join(dir, "main.go"))
}

func (o options) compileJavaScript(path, dir string) {
	path = o.fileFor(path, "browser")
	r := o.mustCheck(path, compile.Program)
	if dir == "" {
		dir = "dist"
	}
	if err := r.BuildJavaScript(dir, o.module); err != nil {
		fail(err)
	}
	fmt.Printf("Compiled %s → %s/\n", path, dir)
}

func (o options) showTypes(path string) {
	r := o.mustCheck(o.fileFor(path, ""), compile.Library)
	names := r.Definitions()
	schemes := make([]types.Scheme, len(names))
	for i, s := range names {
		schemes[i] = r.Types.Program.SchemeOf(s)
	}
	for i, ty := range (types.Printer{In: r.Entry.Names()}).Schemes(schemes...) {
		fmt.Printf("%s : %s\n", names[i].Name, ty)
	}
}

func (o options) showGraph(path string) {
	r := o.mustCheck(o.fileFor(path, ""), compile.Editing)
	prog, err := r.Reachable(r.Definitions())
	if err != nil {
		fail(err)
	}
	callgraph.Build(prog, r.Entry.ID).WriteDot(os.Stdout)
}

// checkProject checks the library in the current directory, and that the files
// that implement its externals fit.
func (o options) checkProject() {
	cwd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	p, err := compile.CheckProject(cwd, cmp.Or(o.target, "native"))
	if p != nil {
		for _, w := range p.Warnings {
			printWarning(w)
		}
	}
	if err != nil {
		fail(err)
	}
	fmt.Println("Rex type-check passed")

	// Those that only the other target has. That no target has one is only said when the files are written that companion files need
	others, problem := p.CheckExternals()
	if len(others) > 0 {
		other := "browser"
		if o.target == "browser" {
			other = "native"
		}
		fmt.Printf("Only for the %s target: %s\n", other, strings.Join(others, ", "))
	}

	if o.target == "browser" {
		written, err := p.CheckJavaScript()
		if err != nil {
			fail(err)
		}
		for _, path := range written {
			fmt.Printf("Generated %s\n", path)
		}
		if problem != nil {
			fail(problem)
		}
		fmt.Println("JS companion check passed")
		return
	}
	found, err := p.CheckGo()
	switch {
	case err != nil:
		fail(err)
	case problem != nil:
		fail(problem)
	case found:
		fmt.Println("Go compilation passed")
	default:
		fmt.Println("No Go companion files found — skipping Go compilation")
	}
}
