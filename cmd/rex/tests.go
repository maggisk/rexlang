package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
)

// test runs the tests in some files and directories, or in those of the project, and reports whether all went well.
func (o options) test(paths []string, only string) bool {
	if len(paths) == 0 {
		if info, err := os.Stat("src"); err != nil || !info.IsDir() {
			exitUsage("Usage: rex test [--target=browser] [--safe] [--only=<text>] [<file.rex or dir>...]\nWithout files, it tests those in src, and there is no such directory here.")
		}
		paths = []string{"src"}
	}
	var files []string
	found := map[string]bool{} // files that nobody named
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			files = append(files, path)
			continue
		}
		for _, file := range filesWithTests(path, cmp.Or(o.target, "native")) {
			files, found[file] = append(files, file), true
		}
	}
	if len(files) == 0 {
		failUsage("there are no tests for the %s target in %s", cmp.Or(o.target, "native"), strings.Join(paths, ", "))
	}
	return o.runTestFiles(files, only, func(file string) bool { return found[file] })
}

var testBlock = regexp.MustCompile(`(?m)^test\s+"`)

// filesWithTests returns the files in a directory with the modules that exist for a target and have tests.
func filesWithTests(dir, target string) []string {
	hasTests := func(path string) bool {
		text, err := os.ReadFile(path)
		return err == nil && testBlock.Match(text)
	}
	var files []string
	for _, path := range rexFiles(dir) {
		base, only := modules.SplitTarget(path)
		overlay := strings.TrimSuffix(path, ".rex") + "." + target + ".rex"
		_, noBase := os.Stat(base)
		switch {
		case only == "" && (hasTests(path) || hasTests(overlay)), only == target && noBase != nil && hasTests(path):
			files = append(files, path)
		}
	}
	return files
}

// runTestFiles runs the tests in all files on one target and reports whether every file compiled and passed. If a file
// that nobody asked for by name needs what only the other target has, it is left out.
func (o options) runTestFiles(files []string, only string, optional func(file string) bool) bool {
	// An overlay file such as Foo.browser.rex picks its own target.
	targetOf := func(file string) string {
		_, target := modules.SplitTarget(file)
		return cmp.Or(target, o.target, "native")
	}
	paths := make([]string, len(files))
	for _, file := range files {
		if targetOf(file) != targetOf(files[0]) {
			failUsage("%s runs on the %s target and %s on the %s target. Test them in separate runs.", files[0], targetOf(files[0]), file, targetOf(file))
		}
	}
	for i, file := range files {
		paths[i] = o.fileFor(file)
	}
	run := runNativeTests
	if o.target == "browser" {
		node, err := exec.LookPath("node")
		if err != nil {
			failUsage("browser tests run on Node.js, but 'node' was not found on your PATH. Install it from https://nodejs.org and try again.")
		}
		run = func(r *compile.Result, only string, stdout, stderr io.Writer) bool {
			return runBrowserTests(node, r, only, stdout, stderr)
		}
	}

	compiled := make([]*compile.Result, len(files))
	left := make([]bool, len(files))
	for i, path := range paths {
		if optional(files[i]) && o.onlyForTheOther(path) {
			fmt.Fprintf(os.Stderr, "Note: %s is not for the %s, so its tests did not run\n", path, map[string]string{"native": "native target", "browser": "browser"}[o.target])
			left[i] = true
			continue
		}
		compiled[i], _ = o.check(path, compile.Tests)
	}
	if len(files) == 1 && !left[0] {
		return compiled[0] != nil && run(compiled[0], only, os.Stdout, os.Stderr)
	}

	// Run them in parallel, but print the results in order
	ok := make([]bool, len(files))
	outputs := make([]strings.Builder, len(files))
	var wg sync.WaitGroup
	limit := make(chan struct{}, 4)
	for i, r := range compiled {
		if r == nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			ok[i] = run(r, only, &outputs[i], &outputs[i])
		}()
	}
	wg.Wait()

	var failed []string
	for i, path := range paths {
		fmt.Print(outputs[i].String())
		if !ok[i] && !left[i] {
			failed = append(failed, path)
		}
	}
	if len(failed) > 0 {
		fmt.Fprintf(os.Stderr, "%s%d of %d files failed%s:\n  %s\n", colorRed, len(failed), len(files), colorReset, strings.Join(failed, "\n  "))
	}
	return len(failed) == 0
}

// onlyForTheOther reports whether a file does not compile because of things that only the other target has.
func (o options) onlyForTheOther(path string) bool {
	_, err := compile.Check(compile.Options{Path: path, Target: o.target, For: compile.Tests})
	return err != nil && !slices.ContainsFunc(diag.All(err), func(d *diag.Diagnostic) bool { return !d.NotHere })
}

func runNativeTests(r *compile.Result, only string, stdout, stderr io.Writer) bool {
	err := r.UseNative(func(binary string) error {
		compileTiming.print()
		return runTestProcess(binary, nil, only, stdout, stderr)
	})
	return passed(err, stderr)
}

// runBrowserTests compiles one test file to JavaScript and runs it under node.
func runBrowserTests(node string, r *compile.Result, only string, stdout, stderr io.Writer) bool {
	dir, err := os.MkdirTemp("", "rex-test-*")
	if err == nil {
		defer os.RemoveAll(dir)
		err = r.BuildJavaScript(dir, "esm")
	}
	if err == nil {
		err = runTestProcess(node, []string{filepath.Join(dir, "rex_tests.mjs")}, only, stdout, stderr)
	}
	return passed(err, stderr)
}

// runTestProcess runs a compiled test program. Both targets take the --only
// pattern as their last argument and exit with 1 when a test failed.
func runTestProcess(program string, args []string, only string, stdout, stderr io.Writer) error {
	if only != "" {
		args = append(args, only)
	}
	cmd := exec.Command(program, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

// passed reports whether tests ran without an error. It prints what went wrong,
// unless the tests did so already.
func passed(err error, stderr io.Writer) bool {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		exitCode(exit, stderr)
	} else if err != nil {
		printErrorTo(stderr, err)
	}
	return err == nil
}
