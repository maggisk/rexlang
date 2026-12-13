package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/maggisk/rexlang/internal/compile"
	"github.com/maggisk/rexlang/internal/modules"
)

// runTestFiles runs the tests in all files on one target and reports whether
// every file compiled and passed.
func (o options) runTestFiles(files []string, only string) bool {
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
		paths[i] = o.fileFor(file, "")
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
	for i, path := range paths {
		compiled[i], _ = o.check(path, compile.Tests)
	}
	if len(files) == 1 {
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
		if !ok[i] {
			failed = append(failed, path)
		}
	}
	if len(failed) > 0 {
		fmt.Fprintf(os.Stderr, "%s%d of %d files failed%s:\n  %s\n", colorRed, len(failed), len(files), colorReset, strings.Join(failed, "\n  "))
	}
	return len(failed) == 0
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
