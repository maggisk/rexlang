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
	"unicode/utf8"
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
	return want.checkRun(run(t, dir, want.timeout, command[0], command[1:]...))
}

// ---------------------------------------------------------------------------
// Expectations
// ---------------------------------------------------------------------------

// expectation is what one case expects on one target.
type expectation struct {
	stdout  string
	rejects []string
	shows   []string
	marks   []string
	fails   []string
	logs    []string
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
		case "expect", "rejects", "shows", "marks", "fails", "logs", "may log", "warns",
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
		case "marks":
			e.marks = lines
		case "fails":
			e.fails = lines
		case "logs":
			e.logs = lines
		case "may log":
			e.mayLog = lines
		case "warns":
			e.warns = lines
		}
	}
	if e.rejects != nil && (e.stdout != "" || e.fails != nil || e.logs != nil || e.warns != nil) {
		return nil, 0, fmt.Errorf("a program that is rejected does not run")
	}
	rejected := slices.ContainsFunc(order, func(key string) bool { return strings.HasPrefix(key, "rejects") })
	if (e.shows != nil || e.marks != nil) && !rejected {
		return nil, 0, fmt.Errorf("'shows:' and 'marks:' go together with 'rejects:'")
	}
	if e.fails != nil && (e.logs != nil || e.exit != 0) {
		return nil, 0, fmt.Errorf("'fails:' says what is on stderr, and that the exit code is 1")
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
	if e.marks != nil {
		var marked []string
		for _, m := range markedSource.FindAllStringSubmatch(compiled.stderr, -1) {
			source, from := []rune(m[1]), utf8.RuneCountInString(m[2])
			marked = append(marked, string(source[from:from+len(m[3])]))
		}
		if !slices.Equal(marked, e.marks) {
			return fmt.Sprintf("the errors mark\n%sbut should mark\n%sThe whole output:\n%s",
				indent(strings.Join(marked, "\n")), indent(strings.Join(e.marks, "\n")), indent(compiled.stderr))
		}
	}
	return ""
}

// echoedSource matches the source line that an error shows below its message, with the marks below it,
// as in "  12| f x = x". A message has to make sense without it, so it does not
// count for rejects.
var echoedSource = regexp.MustCompile(`(?m)^[ ]*\d+\|.*\n([ ]*\|.*\n)?`)

// markedSource also has the line, what is in front of the marks, and the marks.
var markedSource = regexp.MustCompile(`(?m)^[ ]*\d+\| (.*)\n[ ]*\| (\s*)(\^+)$`)

func (e *expectation) checkRun(r result) string {
	switch {
	case r.timedOut:
		return fmt.Sprintf("did not finish within %s: %s", e.timeout, r)
	case r.stdout != e.stdout:
		return fmt.Sprintf("wrong output. Expected:\n%sGot: %s", indent(e.stdout), r)
	}
	want, exit := e.logs, e.exit
	if e.fails != nil {
		want, exit = e.fails, 1
	}
	var logged []string
	for _, line := range strings.Split(strings.TrimSuffix(r.stderr, "\n"), "\n") {
		if r.stderr != "" && !slices.Contains(e.mayLog, line) {
			logged = append(logged, line)
		}
	}
	switch {
	case r.exit != exit:
		return fmt.Sprintf("expected exit code %d: %s", exit, r)
	case !slices.Equal(logged, want):
		return fmt.Sprintf("wrong output on stderr. Expected:\n%sGot: %s", indent(strings.Join(want, "\n")), r)
	}
	return ""
}

func missingLines(where, text string, want []string) string {
	for _, line := range want {
		if !strings.Contains(text, line) {
			return fmt.Sprintf("%s does not mention %q:\n%s", where, line, indent(text))
		}
	}
	return ""
}
