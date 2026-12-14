package conformance

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/parser"
)

// TestRexTestsInBrowser runs the test blocks of the stdlib and the examples on
// the browser target. Tests of what a browser does not have (nativeOnly) are skipped there. Each test counts by itself in known_failures.txt. The
// native run of the same files is part of make test and has no known failures.
func TestRexTestsInBrowser(t *testing.T) {
	var files []string
	for _, pattern := range []string{
		"examples/*.rex",
		"examples/user_modules/src/*.rex",
		"internal/stdlib/rexfiles/*.rex",
		"internal/stdlib/rexfiles/*/*.rex",
	} {
		matches, err := filepath.Glob(filepath.Join(repoRoot, pattern))
		if err != nil || len(matches) == 0 {
			t.Fatalf("no files match %s (%v)", pattern, err)
		}
		files = append(files, matches...)
	}
	for _, file := range files {
		rel, err := filepath.Rel(repoRoot, file)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.ToSlash(rel)
		if len(testNames(t, file)) == 0 {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runRexTests(t, file, name)
		})
	}
}

func runRexTests(t *testing.T, file, name string) {
	dir, arg := repoRoot, name
	if project, src, ok := strings.Cut(name, "/src/"); ok {
		dir, arg = filepath.Join(repoRoot, project), path.Join("src", src)
	}
	r := run(t, dir, testsTimeout, rexBinary(t), "--test", "--target=browser", arg)

	names := testNames(t, file)
	problems := map[string]string{}
	for _, m := range failedTest.FindAllStringSubmatch(r.stderr, -1) {
		problems[m[1]] = m[2]
	}
	skipped := 0
	for _, m := range skippedTest.FindAllStringSubmatch(r.stderr, -1) {
		if skipped++; !nativeOnly[m[2]] {
			problems[m[1]] = "does not run: " + m[0]
		}
	}
	failed := len(failedTest.FindAllString(r.stderr, -1))
	// Unless the counts and the exit code agree with the failures it printed, it
	// is unknown which tests ran.
	want := fmt.Sprintf("%d passed, %d failed", len(names)-failed-skipped, failed)
	if skipped > 0 {
		want += fmt.Sprintf(", %d skipped", skipped)
	}
	wantExit := min(failed, 1)
	if r.timedOut || r.exit != wantExit || !slices.Contains(strings.Split(r.stdout, "\n"), want) {
		problems = map[string]string{}
		for _, test := range names {
			problems[test] = "the tests did not run: " + r.String()
		}
	}
	for _, test := range names {
		check(t, name+": "+test, "browser", problems[test])
		delete(problems, test)
	}
	for test, problem := range problems {
		t.Errorf("'%s' failed, but %s has no such test: %s", test, name, problem)
	}
}

var (
	failedTest = regexp.MustCompile(`(?m)^FAIL: (.*?) — (.*)$`)
	// skippedTest matches what a test says that uses something which the target does not have, with what that is
	skippedTest = regexp.MustCompile(`(?m)^SKIP: (.*?) — Std:(\S+) is not available on the browser target$`)
)

const testsTimeout = time.Minute

func testNames(t *testing.T, file string) []string {
	t.Helper()
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	exprs, err := parser.Parse(string(source))
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	var names []string
	for _, expr := range exprs {
		if test, ok := expr.(ast.TestDecl); ok {
			names = append(names, test.Name)
		}
	}
	return names
}
