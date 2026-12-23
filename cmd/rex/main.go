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
       rex test [<file.rex or dir>...]    run tests, those of all files in src if none is given.
                                          --only=<text> takes those with a name that contains it
       rex build <file.rex>               make a program that runs without rex. --out=<path> says where,
                                          and --keep-go keeps its Go code in <name>_go
       rex build --target=browser <file.rex>
                                          make JavaScript and a page. --out=<dir> says where, instead of dist, and
                                          --module=esm, cjs, global or global:<name> what kind of module
       rex check                          check the package in this directory and its companion files,
                                          for the targets in rex.toml or else for both
       rex types <file.rex>               show the types of all definitions
       rex graph <file.rex>               show what calls what, for Graphviz
       rex fmt <file.rex or dir>...       format files. --check and --diff only say what would change
       rex lsp                            start the language server, for editors
       rex init                           create a rex.toml
       rex install                        fetch the dependencies in rex.toml
       rex install <path>                 add a package in another directory
       rex install <git-url> <ref>        add a package from Git
       rex --version                      show the version
       rex --help                         show this

Options for every command that compiles. To run a program, they come before the file:
       --target=native or browser         what to compile for. A file such as Page.browser.rex says it itself
       --safe                             a todo that is left is an error
       --time                             show how long each step takes`

// commands has the words that are no file to run.
var commands = []string{
	"test", "build", "check", "types", "graph", "fmt", "lsp", "init", "install", "help", "--help", "-h", "--version", "-v",
}

// before has what some commands were called before. They still work, for scripts, but nothing mentions them.
var before = map[string][]string{
	"--test": {"test"}, "--types": {"types"}, "--graph": {"graph"}, "--compile": {"build"}, "--compile-go": {"build", "--keep-go"},
}

// options holds the flags that can stand anywhere on the command line, except after a program that is run.
type options struct {
	target      string // native or browser
	module      string // the kind of JavaScript module: esm, cjs, global or global:Name
	moduleGiven bool
	safe        bool // a todo that is left is an error
	finished    bool // the command makes something to keep, so the same holds
}

// readArgs takes the options of rex out of the command line. The rest starts with the command, or with the file
// of a program. What follows such a file is for the program, whatever it looks like.
func readArgs(all []string) (opts options, args []string) {
	forBrowser := false
	for i, a := range all {
		switch {
		case a == "--safe":
			opts.safe = true
		case strings.HasPrefix(a, "--target="):
			opts.target = strings.TrimPrefix(a, "--target=")
		case strings.HasPrefix(a, "--module="):
			opts.module, opts.moduleGiven = strings.TrimPrefix(a, "--module="), true
		case a == "--time":
			compileTiming.enabled = true
			compileTiming.start = time.Now()
		case a == "--help" || a == "-h": // also after a command
			return opts, []string{a}
		case len(args) == 0 && before[a] != nil:
			args = append(args, before[a]...)
			forBrowser = a == "--compile"
		case len(args) == 0 && !slices.Contains(commands, a):
			return opts, all[i:]
		default:
			args = append(args, a)
		}
	}
	if forBrowser && opts.target == "" {
		opts.target = "browser"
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

	if !opts.moduleGiven {
		opts.module = "esm"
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
	case "test":
		flags, files := readFlags("test", args, "--only=")
		opts.finished = true
		if !opts.test(files, flags["--only="]) {
			os.Exit(1)
		}
	case "build":
		flags, files := readFlags("build", args, "--out=", "--keep-go")
		_, keepGo := flags["--keep-go"]
		opts.finished = true
		opts.build(onlyFile(files, "Usage: rex build [--target=browser] [--out=<path>] <file.rex>"), flags["--out="], keepGo)
	case "types":
		_, files := readFlags("types", args)
		opts.showTypes(onlyFile(files, "Usage: rex types <file.rex>"))
	case "graph":
		_, files := readFlags("graph", args)
		opts.showGraph(onlyFile(files, "Usage: rex graph <file.rex>"))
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

// readFlags takes the options of one command out of its arguments. Those with a value end in '='.
func readFlags(command string, args []string, known ...string) (flags map[string]string, files []string) {
	flags = map[string]string{}
	for _, a := range args {
		name, value, hasValue := strings.Cut(a, "=")
		if hasValue {
			name += "="
		}
		switch {
		case !strings.HasPrefix(a, "-"):
			files = append(files, a)
		case slices.Contains(known, name):
			flags[name] = value
		default:
			failUsage("rex %s has no option %s. rex --help lists all of them", command, a)
		}
	}
	return flags, files
}

func onlyFile(args []string, usage string) string {
	if len(args) != 1 {
		exitUsage(usage)
	}
	return args[0]
}

// fileFor returns the file that a program starts with, and settles the target. A file for one target, such as
// Foo.browser.rex, stands for the module Foo on that target.
func (o *options) fileFor(path string) string {
	base, target := modules.SplitTarget(path)
	if o.target != "" && target != "" && o.target != target {
		failUsage("%s is for the %s target, not for %s. Leave out --target=%s", path, target, o.target, o.target)
	}
	o.target = cmp.Or(target, o.target, "native")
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
	if _, target := modules.SplitTarget(path); target == "browser" && o.target != "native" {
		failUsage("rex runs programs natively, and this one is for the browser. Write: rex build %s", path)
	} else if target == "" && o.target == "browser" {
		failUsage("rex runs programs natively, and this one is for the browser. Write: rex build --target=browser %s", path)
	}
	r := o.mustCheck(o.fileFor(path), compile.Program)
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

// build makes a native program, or JavaScript for a browser.
func (o options) build(path, out string, keepGo bool) {
	path = o.fileFor(path)
	if o.target == "browser" {
		if keepGo {
			failUsage("--keep-go keeps Go code, and this build is for the browser")
		}
		o.buildJavaScript(path, cmp.Or(out, "dist"))
		return
	}
	if o.moduleGiven {
		failUsage("--module is about JavaScript. Write: rex build --target=browser --module=%s %s", o.module, path)
	}
	if out == "" {
		out = strings.ToLower(strings.TrimSuffix(filepath.Base(path), ".rex"))
	}
	r := o.mustCheck(path, compile.Program)
	if real, err := filepath.EvalSymlinks(out); err == nil && !isProgram(real) {
		failUsage("%s is a file, but no compiled program, so this does not replace it. Give the program another name. Write: rex build --out=%[1]s-program %s", out, path)
	}
	if keepGo {
		binary, err := filepath.Abs(out)
		if err == nil {
			err = r.BuildGoIn(out+"_go", binary)
		}
		if err != nil {
			fail(err)
		}
		compileTiming.print()
		fmt.Printf("Built %s. Its Go code is in %s_go/\n", out, out)
		return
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

// isProgram reports whether a file is a compiled program, by its first bytes. A script is none: somebody wrote
// it. Anything that is no ordinary file, such as /dev/null, counts too, because nothing gets lost there.
func isProgram(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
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

func (o options) buildJavaScript(path, dir string) {
	r := o.mustCheck(path, compile.Program)
	if err := r.BuildJavaScript(dir, o.module); err != nil {
		fail(err)
	}
	compileTiming.print()
	fmt.Printf("Built %s/\n", strings.TrimSuffix(dir, "/"))
}

func (o options) showTypes(path string) {
	r := o.mustCheck(o.fileFor(path), compile.Library)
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
	r := o.mustCheck(o.fileFor(path), compile.Editing)
	prog, err := r.Reachable(r.Definitions())
	if err != nil {
		fail(err)
	}
	callgraph.Build(prog, r.Entry.ID).WriteDot(os.Stdout)
}
