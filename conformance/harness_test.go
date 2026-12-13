package conformance

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	repoRoot       = ".."
	knownFile      = "known_failures.txt"
	compileTimeout = 3 * time.Minute // the first build on a machine compiles Go's own packages
	runTimeout     = 10 * time.Second
)

var targets = []string{"native", "browser"}

func TestMain(m *testing.M) {
	os.Setenv("REX_VERIFY", "1") // rex checks its own work, see compile.verifies
	code := m.Run()
	if rexDir != "" {
		os.RemoveAll(rexDir)
	}
	if !filtered() && reportUnusedKnownFailures() && code == 0 {
		code = 1
	}
	os.Exit(code)
}

// filtered reports whether only part of the suite was asked for.
func filtered() bool {
	for _, name := range []string{"test.run", "test.skip", "test.list"} {
		if flag.Lookup(name).Value.String() != "" {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Known failures
// ---------------------------------------------------------------------------

type knownFailure struct {
	id, target string
	step       int
	reason     string
	line       int
	seen       bool
}

var known struct {
	sync.Mutex
	once sync.Once
	list map[[2]string]*knownFailure // by id and target
	err  error
}

func loadKnownFailures() {
	known.list, known.err = parseKnownFailures(knownFile)
}

// parseKnownFailures reads lines of the form
//
//	id | native, browser or both | step that fixes it | reason
func parseKnownFailures(path string) (map[[2]string]*knownFailure, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	list := map[[2]string]*knownFailure{}
	scanner := bufio.NewScanner(f)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "|")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		if len(fields) != 4 || fields[0] == "" || fields[3] == "" {
			return nil, fmt.Errorf("%s:%d: want 'id | target | step | reason'", path, n)
		}
		step, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("%s:%d: step %q is not a number", path, n, fields[2])
		}
		lineTargets := []string{fields[1]}
		if fields[1] == "both" {
			lineTargets = targets
		} else if fields[1] != "native" && fields[1] != "browser" {
			return nil, fmt.Errorf("%s:%d: target %q is not native, browser or both", path, n, fields[1])
		}
		for _, target := range lineTargets {
			key := [2]string{fields[0], target}
			if list[key] != nil {
				return nil, fmt.Errorf("%s:%d: '%s' on %s is already on line %d", path, n, fields[0], target, list[key].line)
			}
			list[key] = &knownFailure{id: fields[0], target: target, step: step, reason: fields[3], line: n}
		}
	}
	return list, scanner.Err()
}

func lookupKnown(t *testing.T, id, target string) *knownFailure {
	t.Helper()
	known.once.Do(loadKnownFailures)
	if known.err != nil {
		t.Fatal(known.err)
	}
	known.Lock()
	defer known.Unlock()
	k := known.list[[2]string{id, target}]
	if k != nil {
		k.seen = true
	}
	return k
}

// check reports one result. problem is empty when the result was as expected.
func check(t *testing.T, id, target, problem string) {
	t.Helper()
	k := lookupKnown(t, id, target)
	switch {
	case k != nil && problem == "":
		t.Errorf("'%s' works on %s now. Take %s out of line %d of %s.", id, target, target, k.line, knownFile)
	case k != nil:
		t.Logf("known failure on %s, step %d: %s\n%s", target, k.step, k.reason, problem)
	case problem != "":
		t.Errorf("'%s' fails on %s:\n%s", id, target, problem)
	}
}

// reportUnusedKnownFailures prints the lines that name no existing check and
// reports whether there are any.
func reportUnusedKnownFailures() bool {
	known.once.Do(loadKnownFailures)
	if known.err != nil {
		fmt.Println(known.err)
		return true
	}
	found := false
	for _, k := range known.list {
		if !k.seen {
			fmt.Printf("%s:%d: there is no check '%s' on %s\n", knownFile, k.line, k.id, k.target)
			found = true
		}
	}
	return found
}

// ---------------------------------------------------------------------------
// Running programs
// ---------------------------------------------------------------------------

var (
	rexOnce sync.Once
	rexDir  string
	rexPath string
	rexErr  error
)

// rexBinary builds the rex command once per run.
func rexBinary(t *testing.T) string {
	t.Helper()
	rexOnce.Do(func() {
		if _, err := exec.LookPath("node"); err != nil {
			rexErr = errors.New("the browser target is tested on Node.js, but 'node' was not found on your PATH")
			return
		}
		// Reading the source tree here makes go test notice when a cached
		// result is out of date. It cannot see what other programs read.
		for _, dir := range []string{"cmd", "internal", "examples"} {
			err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(string, fs.DirEntry, error) error { return nil })
			if err != nil {
				rexErr = err
				return
			}
		}
		if rexDir, rexErr = os.MkdirTemp("", "rex-conformance-*"); rexErr != nil {
			return
		}
		rexPath = filepath.Join(rexDir, "rex")
		out, err := exec.Command("go", "build", "-o", rexPath, "../cmd/rex").CombinedOutput()
		if err != nil {
			rexErr = fmt.Errorf("cannot build rex: %v\n%s", err, out)
		}
	})
	if rexErr != nil {
		t.Fatal(rexErr)
	}
	return rexPath
}

type result struct {
	stdout, stderr string
	exit           int
	timedOut       bool
}

func (r result) String() string {
	var b strings.Builder
	if r.timedOut {
		b.WriteString("timed out\n")
	} else {
		fmt.Fprintf(&b, "exit code %d\n", r.exit)
	}
	if r.stdout != "" {
		fmt.Fprintf(&b, "stdout:\n%s", indent(r.stdout))
	}
	if r.stderr != "" {
		fmt.Fprintf(&b, "stderr:\n%s", indent(r.stderr))
	}
	return b.String()
}

// indent shows program output inside a message, cut to a readable length.
func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > 15 {
		lines = append(lines[:15:15], "...")
	}
	for i, line := range lines {
		if len(line) > 300 {
			lines[i] = line[:300] + "..."
		}
	}
	return "    " + strings.Join(lines, "\n    ") + "\n"
}

// killGroup makes a command that times out take everything it started with it.
// Without it a program that rex runs would keep running.
var killGroup func(*exec.Cmd)

func run(t *testing.T, dir string, timeout time.Duration, program string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second // do not wait for grandchildren that keep a pipe open
	if killGroup != nil {
		killGroup(cmd)
	}
	// -trimpath lets Go's build cache work across temporary directories.
	cmd.Env = append(os.Environ(), "GOFLAGS=-trimpath -ldflags=-w")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatalf("cannot run %s: %v", program, err)
	}
	r := result{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode(), ctx.Err() != nil}
	if r.inconsistent() {
		t.Errorf("rex found a mistake in its own work. This never counts as a known failure.\n%s", r)
	}
	return r
}

// inconsistent reports whether rex ended because its typed program or its IR make no
// sense, see compile.verifies.
func (r result) inconsistent() bool { return strings.Contains(r.stderr, "-- COMPILER ERROR") }

// compile compiles entry for one target. On success it also returns the
// command that runs the program.
func compile(t *testing.T, dir, target, entry string) (result, []string) {
	t.Helper()
	rex := rexBinary(t)
	if target == "browser" {
		return run(t, dir, compileTimeout, rex, "--compile", "--target=browser", "--out=dist", entry),
			[]string{"node", filepath.Join(dir, "dist", "Main.mjs")}
	}
	program := filepath.Join(dir, "program")
	return run(t, dir, compileTimeout, rex, "build", "--out="+program, entry), []string{program}
}

// TestInconsistentPrograms checks that the suite recognizes what rex prints then.
func TestInconsistentPrograms(t *testing.T) {
	source, err := os.ReadFile(filepath.Join(repoRoot, "internal", "compile", "compile.go"))
	if err != nil || !strings.Contains(string(source), `d.Kind = "Compiler error"`) {
		t.Errorf("errors of the compiler have another name now: %v", err)
	}
	r := result{stderr: "\n-- COMPILER ERROR \n\nMain: f: a mistake\n"}
	if !r.inconsistent() || (result{stderr: "\n-- TYPE ERROR ── a.rex \n"}).inconsistent() {
		t.Error("not recognized")
	}
}

// compilerBroke reports whether a failed compilation is the compiler's fault:
// Rex accepted the program and then produced Go code that does not build, or
// crashed.
func compilerBroke(r result) bool {
	return r.timedOut || strings.Contains(r.stderr, "go build failed") || strings.Contains(r.stderr, "goroutine ")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
