package conformance

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestCases runs every case under cases/ on both targets.
func TestCases(t *testing.T) {
	cases, err := findCases("cases")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases found")
	}
	for _, c := range cases {
		for _, target := range targets {
			t.Run(c.id+"/"+target, func(t *testing.T) {
				t.Parallel()
				check(t, c.id, target, runCase(t, c, target))
			})
		}
	}
}

type testCase struct {
	id   string
	path string // a .rex file or a directory
}

func findCases(root string) ([]testCase, error) {
	var cases []testCase
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		id := filepath.ToSlash(strings.TrimSuffix(strings.TrimPrefix(path, root+string(filepath.Separator)), ".rex"))
		switch {
		case d.IsDir() && entryOf(path) != "":
			cases = append(cases, testCase{id, path})
			return fs.SkipDir
		case !d.IsDir() && filepath.Ext(path) == ".rex":
			cases = append(cases, testCase{id, path})
		case !d.IsDir():
			return fmt.Errorf("%s is neither a case nor part of one", path)
		}
		return nil
	})
	return cases, err
}

// entryOf returns the entry file of a directory case, relative to it, or "".
func entryOf(dir string) string {
	for _, entry := range []string{"app/src/Main.rex", "src/Main.rex"} {
		if _, err := os.Stat(filepath.Join(dir, entry)); err == nil {
			return entry
		}
	}
	return ""
}

// runCase returns what went differently from what the case expects, or "".
func runCase(t *testing.T, c testCase, target string) string {
	// t.TempDir would put the name of the case into every path, where it could
	// match the text an error has to contain.
	root, err := os.MkdirTemp("", "rex-case-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	dir := root
	entry := entryOf(c.path)
	if entry == "" {
		source, err := os.ReadFile(c.path)
		if err != nil {
			t.Fatal(err)
		}
		entry = "main.rex"
		writeFile(t, filepath.Join(dir, entry), string(source))
	} else if err := os.CopyFS(dir, os.DirFS(c.path)); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(dir, entry))
	if err != nil {
		t.Fatal(err)
	}
	want, header, err := parseExpectation(string(source), target)
	if err != nil {
		t.Fatalf("%s: %v", c.path, err)
	}
	// Blank the header for the same reason. Line numbers stay as they are.
	program := strings.SplitAfterN(string(source), "\n", header+1)
	writeFile(t, filepath.Join(dir, entry), strings.Repeat("\n", header)+program[header])
	if rest, ok := strings.CutPrefix(entry, "app/"); ok {
		dir, entry = filepath.Join(dir, "app"), rest
	}

	compiled, command := compile(t, dir, target, entry)
	if want.rejects != nil {
		return want.checkRejection(compiled)
	}
	if compiled.exit != 0 || compiled.timedOut {
		return "does not compile: " + compiled.String()
	}
	if problem := missingLines("the compiler output", compiled.stderr, want.warns); problem != "" {
		return problem
	}
	if want.warns == nil && compiled.stderr != "" {
		return "compiled with unexpected output: " + compiled.String()
	}
	return want.checkRun(run(t, dir, want.timeout, command[0], command[1:]...), target)
}

// ---------------------------------------------------------------------------
// Expectations
// ---------------------------------------------------------------------------

// expectation is what one case expects on one target.
type expectation struct {
	stdout  string
	rejects []string
	shows   []string
	fails   []string
	mayLog  []string
	warns   []string
	exit    int
	timeout time.Duration
}

// parseExpectation reads the header: the comment block at the top of a case. It
// also returns how many lines that is.
func parseExpectation(source, target string) (e *expectation, header int, err error) {
	e = &expectation{timeout: runTimeout}
	blocks := map[string][]string{}
	differs := ""
	var order []string
	block := ""
	for _, line := range strings.Split(source, "\n") {
		comment, ok := strings.CutPrefix(line, "--")
		if !ok {
			break
		}
		header++
		if text, ok := strings.CutPrefix(comment, "   "); ok && block != "" {
			blocks[block] = append(blocks[block], text)
			continue
		}
		if comment == "" && block != "" {
			blocks[block] = append(blocks[block], "")
			continue
		}
		block = ""
		key, value, ok := strings.Cut(strings.TrimSpace(comment), ":")
		value = strings.TrimSpace(value)
		if !ok {
			continue
		}
		switch key {
		case "expect", "rejects", "shows", "fails", "may log", "warns",
			"expect native", "expect browser", "rejects native", "rejects browser", "fails native", "fails browser":
			if value != "" {
				return nil, 0, fmt.Errorf("the text for '%s:' goes on the next line", key)
			}
			block = key
			blocks[block] = []string{}
			order = append(order, key)
		case "exit":
			e.exit, err = strconv.Atoi(value)
		case "timeout":
			e.timeout, err = time.ParseDuration(value)
		case "differs":
			differs = value
		default:
			if value == "" {
				return nil, 0, fmt.Errorf("'%s:' is not something a case can say (see doc.go)", key)
			}
		}
		if err != nil {
			return nil, 0, err
		}
	}

	targeted := false
	for _, key := range order {
		kind, only := key, ""
		for _, t := range targets {
			if rest, ok := strings.CutSuffix(key, " "+t); ok {
				kind, only = rest, t
			}
		}
		if only != "" {
			targeted = true
			if only != target {
				continue
			}
		}
		lines := blocks[key]
		if kind == "expect" {
			e.stdout = strings.Join(append(lines, ""), "\n")
			if len(lines) == 0 {
				e.stdout = ""
			}
			continue
		}
		if len(lines) == 0 {
			return nil, 0, fmt.Errorf("'%s:' needs some text", key)
		}
		switch kind {
		case "rejects":
			e.rejects = lines
		case "shows":
			e.shows = lines
		case "fails":
			e.fails = lines
		case "may log":
			e.mayLog = lines
		case "warns":
			e.warns = lines
		}
	}
	if e.rejects != nil && (e.stdout != "" || e.fails != nil || e.warns != nil) {
		return nil, 0, fmt.Errorf("a program that is rejected does not run")
	}
	if e.shows != nil && e.rejects == nil {
		return nil, 0, fmt.Errorf("'shows:' goes together with 'rejects:'")
	}
	if targeted != (differs != "") {
		return nil, 0, fmt.Errorf("'differs:' goes together with an expectation for one target")
	}
	if len(order) == 0 && e.exit == 0 {
		return nil, 0, fmt.Errorf("the case does not say what to expect")
	}
	return e, header, nil
}

func (e *expectation) checkRejection(compiled result) string {
	switch {
	case compiled.exit == 0:
		return "compiles, but should be rejected with: " + strings.Join(e.rejects, " / ")
	case compilerBroke(compiled):
		return "is not rejected by Rex itself: " + compiled.String()
	}
	message := echoedSource.ReplaceAllString(compiled.stderr, "")
	if problem := missingLines("the error", message, e.rejects); problem != "" {
		return problem
	}
	echoed := strings.Join(echoedSource.FindAllString(compiled.stderr, -1), "")
	if problem := missingLines("the source line in the error", echoed, e.shows); problem != "" {
		return problem + "The whole error:\n" + indent(compiled.stderr)
	}
	return ""
}

// echoedSource matches the source line that an error shows below its message,
// as in "  12| f x = x". A message has to make sense without it, so it does not
// count for rejects.
var echoedSource = regexp.MustCompile(`(?m)^\s*\d+\s*\|.*\n?`)

func (e *expectation) checkRun(r result, target string) string {
	switch {
	case r.timedOut:
		return fmt.Sprintf("did not finish within %s: %s", e.timeout, r)
	case r.stdout != e.stdout:
		return fmt.Sprintf("wrong output. Expected:\n%sGot: %s", indent(e.stdout), r)
	}
	if e.fails != nil {
		message, controlled := errorMessage(r.stderr, target)
		switch {
		case r.exit == 0:
			return "succeeded, but should fail with: " + strings.Join(e.fails, " / ")
		case !controlled:
			return "crashed inside the generated program: " + r.String()
		}
		return missingLines("the error", message, e.fails)
	}
	if target == "browser" && r.exit != 0 || target == "native" && r.exit != e.exit {
		return fmt.Sprintf("expected exit code %d: %s", e.exit, r)
	}
	for _, line := range strings.Split(strings.TrimSpace(r.stderr), "\n") {
		if line != "" && !slices.ContainsFunc(e.mayLog, func(text string) bool { return strings.Contains(line, text) }) {
			return "printed an error: " + r.String()
		}
	}
	return ""
}

var uncaughtError = regexp.MustCompile(`(?ms)^(?:Uncaught )?(\w*Error): (.*?)(?:^    at |\z)`)

// errorMessage finds the message in what a failed program printed, without the
// stack traces and file names around it. controlled is false when the program
// did not stop itself: Go's runtime or the JavaScript engine did.
func errorMessage(stderr, target string) (message string, controlled bool) {
	if target == "native" {
		return stderr, !strings.Contains(stderr, "goroutine ")
	}
	m := uncaughtError.FindStringSubmatch(stderr)
	if m == nil {
		return "", false
	}
	return m[2], m[1] == "Error"
}

func missingLines(where, text string, want []string) string {
	for _, line := range want {
		if !strings.Contains(text, line) {
			return fmt.Sprintf("%s does not mention %q:\n%s", where, line, indent(text))
		}
	}
	return ""
}
