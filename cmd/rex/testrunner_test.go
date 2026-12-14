package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The test binary doubles as the rex command, so these tests drive the real
// command line without building it separately.
func TestMain(m *testing.M) {
	os.Setenv("REX_VERIFY", "1") // rex checks its own work, see compile.verifies
	if os.Getenv("REX_TEST_AS_CLI") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type cliResult struct {
	exit           int
	stdout, stderr string
}

// rex runs the command in dir.
func rex(t *testing.T, dir string, args ...string) cliResult {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "REX_TEST_AS_CLI=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return cliResult{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const mixedTests = `import Std:IO (println)
import Std:Maybe (Just, Nothing)

double x = x * 2

test "doubles" =
    let y = double 4
    assert (y == 8)
    assert (double y == 16)

test "fails" =
    assert (double 4 == 8)
    assert (double 4 == 9)

test "raises" =
    assert (error "boom" == 1)

test "prints" =
    let _ = println "from a test"
    in assert true

test "says it's a \\ slash" =
    assert (Just 1 == Nothing)
`

// Every case must behave identically on both targets: same stdout, same
// stderr, same exit code.
func TestRunnerSameOnBothTargets(t *testing.T) {
	const ok = "test \"ok\" =\n    assert true\n"
	const bad = "test \"no\" =\n    assert false\n"
	const typeError = "x : Int\nx = \"one\"\n\ntest \"t\" =\n    assert true\n"
	typeErrorOutput := func(file string) string {
		return "\n-- TYPE ERROR ── " + file + " \n\n" +
			"type annotation mismatch for 'x': declared Int but inferred String\n\n" +
			"     2| x = \"one\"\n\n"
	}

	tests := []struct {
		name   string
		files  map[string]string
		args   []string
		exit   int
		stdout string
		stderr string
	}{
		{
			name:   "passing and failing tests",
			files:  map[string]string{"a.rex": mixedTests},
			args:   []string{"a.rex"},
			exit:   1,
			stdout: "from a test\n2 passed, 3 failed\n",
			stderr: "FAIL: fails — assert failed at line 13\nFAIL: raises — error: boom\nFAIL: says it's a \\ slash — assert failed at line 23\n",
		},
		{
			name:   "all passing",
			files:  map[string]string{"a.rex": ok},
			args:   []string{"a.rex"},
			stdout: "1 passed, 0 failed\n",
		},
		{
			name:   "no tests",
			files:  map[string]string{"a.rex": "x = 1\n"},
			args:   []string{"a.rex"},
			stdout: "0 passed, 0 failed\n",
		},
		{
			name:   "only",
			files:  map[string]string{"a.rex": mixedTests},
			args:   []string{"--only=doub", "a.rex"},
			stdout: "1 passed, 0 failed, 4 skipped\n",
		},
		{
			name:   "type error",
			files:  map[string]string{"a.rex": typeError},
			args:   []string{"a.rex"},
			exit:   1,
			stderr: typeErrorOutput("a.rex"),
		},
		{
			name:   "several files, all passing",
			files:  map[string]string{"a.rex": ok, "b.rex": mixedTests},
			args:   []string{"--only=o", "a.rex", "b.rex"},
			stdout: "1 passed, 0 failed\n1 passed, 0 failed, 4 skipped\n",
		},
		{
			name:   "several files, one failing",
			files:  map[string]string{"a.rex": ok, "b.rex": bad},
			args:   []string{"a.rex", "b.rex"},
			exit:   1,
			stdout: "1 passed, 0 failed\nFAIL: no — assert failed at line 2\n0 passed, 1 failed\n",
			stderr: "1 of 2 files failed:\n  b.rex\n",
		},
		{
			// A file that did not compile used to be dropped from the result.
			name:   "several files, one with a type error",
			files:  map[string]string{"a.rex": ok, "b.rex": typeError},
			args:   []string{"a.rex", "b.rex"},
			exit:   1,
			stdout: "1 passed, 0 failed\n",
			stderr: typeErrorOutput("b.rex") + "1 of 2 files failed:\n  b.rex\n",
		},
		{
			name:   "several files, one missing",
			files:  map[string]string{"a.rex": ok},
			args:   []string{"a.rex", "b.rex"},
			exit:   1,
			stdout: "1 passed, 0 failed\n",
			stderr: "\n-- ERROR ── b.rex \n\ncannot read the file: no such file or directory\n\n1 of 2 files failed:\n  b.rex\n",
		},
	}
	for _, tt := range tests {
		for _, target := range []string{"native", "browser"} {
			t.Run(tt.name+"/"+target, func(t *testing.T) {
				t.Parallel()
				dir := writeFiles(t, tt.files)
				got := rex(t, dir, append([]string{"--test", "--target=" + target}, tt.args...)...)
				if want := (cliResult{tt.exit, tt.stdout, tt.stderr}); got != want {
					t.Errorf("got  %+q\nwant %+q", got, want)
				}
			})
		}
	}
}

// The system can end a program, which then says nothing itself.
func TestEndedBySignal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there are no signals")
	}
	files := map[string]string{
		"rex.toml":     "[package]\nname = \"app\"\n",
		"src/End.rex":  "export external end : Int -> Int\n\ntest \"ends\" =\n    assert (end 1 == 1)\n",
		"src/End.go":   "package app\n\nimport \"os\"\n\nfunc app_End_end(n int64) int64 {\n\tself, _ := os.FindProcess(os.Getpid())\n\tself.Kill()\n\tselect {}\n}\n",
		"src/End.mjs":  "export function end(n) {\n    process.kill(process.pid, \"SIGKILL\");\n    while (true) {}\n}\n",
		"src/Fine.rex": "test \"fine\" =\n    assert true\n",
		"src/Main.rex": "import End (end)\n\nexport\nmain _ = end 0\n",
	}
	const ended = "The program did not end by itself. A signal stopped it: killed\n"
	for _, tt := range []struct {
		args []string
		want cliResult
	}{
		{[]string{"src/Main.rex"}, cliResult{137, "", ended}},
		{[]string{"--test", "src/End.rex"}, cliResult{1, "", ended}},
		{[]string{"--test", "--target=browser", "src/End.rex"}, cliResult{1, "", ended}},
		{[]string{"--test", "src/End.rex", "src/Fine.rex"}, cliResult{1, ended + "1 passed, 0 failed\n", "1 of 2 files failed:\n  src/End.rex\n"}},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()
			if got := rex(t, writeFiles(t, files), tt.args...); got != tt.want {
				t.Errorf("got  %+q\nwant %+q", got, tt.want)
			}
		})
	}
}

func TestBrowserRunnerProblems(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		args  []string
		want  []string // each must appear in the output
	}{
		{
			name: "builtin without a JavaScript version",
			files: map[string]string{"a.rex": `import Std:Env (getEnvOr)

test "uses it" =
    assert (getEnvOr "REX_IS_NEVER_SET" "" == "")

test "does not use it" =
    assert true
`},
			args: []string{"a.rex"},
			want: []string{"FAIL: uses it — error: Std:Env.getEnvOr is not available on the browser target", "1 passed, 1 failed"},
		},
		{
			// A file is not taken for a stdlib module because of its name.
			name: "external without an implementation",
			files: map[string]string{"Bitwise.rex": `export external bitNot : Int -> Int

test "uses it" =
    assert (bitNot 0 == -1)
`},
			args: []string{"Bitwise.rex"},
			want: []string{"FAIL: uses it — error: Bitwise.bitNot is not available on the browser target", "0 passed, 1 failed"},
		},
		{
			name: "waiting for a message outside an actor",
			files: map[string]string{"a.rex": `import Std:Process (spawn, receive)

test "waits" =
    let pid = spawn (\_ -> ())
    let msg = receive pid
    assert (msg == 1)
`},
			args: []string{"a.rex"},
			want: []string{"FAIL: waits — error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox\n", "0 passed, 1 failed"},
		},
		{
			name: "calling an actor that never answers",
			files: map[string]string{"a.rex": `import Std:Process (spawn, call)

test "calls" =
    let pid = spawn (\_ -> ())
    assert (call pid (\me -> me) != 1)
`},
			args: []string{"a.rex"},
			want: []string{"FAIL: calls — error: call got no answer, because the actor has ended\n", "0 passed, 1 failed"},
		},
		{
			name: "a constant that fails while loading",
			files: map[string]string{"a.rex": `x = error "boom"

test "t" =
    assert (x == 1)
`},
			args: []string{"a.rex"},
			want: []string{"FAIL: the tests did not start — error: boom"},
		},
		{
			name:  "files for different targets",
			files: map[string]string{"a.rex": "test \"t\" =\n    assert true\n", "b.native.rex": "test \"u\" =\n    assert true\n"},
			args:  []string{"a.rex", "b.native.rex"},
			want:  []string{"a.rex runs on the browser target and b.native.rex on the native target. Test them in separate runs."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := rex(t, writeFiles(t, tt.files), append([]string{"--test", "--target=browser"}, tt.args...)...)
			if got.exit != 1 {
				t.Errorf("exit code %d, want 1", got.exit)
			}
			for _, want := range tt.want {
				if !strings.Contains(got.stdout+got.stderr, want) {
					t.Errorf("missing %q in output:\n%s%s", want, got.stdout, got.stderr)
				}
			}
		})
	}
}

func TestBrowserRunnerUsesOverlayFiles(t *testing.T) {
	files := map[string]string{
		"Where.rex":         "name = \"anywhere\"\n",
		"Where.browser.rex": "test \"in the browser\" =\n    assert (name == \"anywhere\")\n",
	}
	// Naming the overlay file is enough to select its target.
	for _, args := range [][]string{{"--test", "--target=browser", "Where.rex"}, {"--test", "Where.browser.rex"}} {
		got := rex(t, writeFiles(t, files), args...)
		if got.exit != 0 || got.stdout != "1 passed, 0 failed\n" {
			t.Errorf("rex %v: %+q", args, got)
		}
	}
}

// A failed assert says where it is, also if that is another file than the one
// that was asked for.
func TestRunnerSaysWhereAssertsAre(t *testing.T) {
	check := "\nexport\ncheck x =\n    let _ = assert (x == 1)\n    in ()\n"
	files := map[string]string{
		"src/Foo.rex":         "import Lib (check)\n\nhere x =\n    let _ = assert x\n    in ()\n\ntest \"base\" =\n    assert false\n\ntest \"helper\" =\n    here false\n\ntest \"module\" =\n    check 2\n",
		"src/Foo.browser.rex": "\ntest \"overlay\" =\n    assert false\n",
		"src/Foo.native.rex":  "\ntest \"overlay\" =\n    assert false\n",
		"src/Lib.rex":         check,
		"src/Web.browser.rex": "test \"only\" =\n    assert false\n",
	}
	dir := writeFiles(t, files)
	for _, target := range []string{"native", "browser"} {
		got := rex(t, dir, "--test", "--target="+target, "src/Foo.rex")
		want := "FAIL: base — assert failed at line 8\nFAIL: helper — assert failed at line 4\nFAIL: module — assert failed at line 4 of src/Lib.rex\nFAIL: overlay — assert failed at line 3 of src/Foo." + target + ".rex\n"
		if got.stderr != want {
			t.Errorf("%s: got\n%swant\n%s", target, got.stderr, want)
		}
	}
	if got := rex(t, dir, "--test", "src/Web.browser.rex"); got.stderr != "FAIL: only — assert failed at line 2\n" {
		t.Errorf("%+v", got)
	}
}

func TestBrowserRunnerWithoutNode(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.rex": "test \"t\" =\n    assert true\n"})
	t.Setenv("PATH", t.TempDir())
	got := rex(t, dir, "--test", "--target=browser", "a.rex")
	if got.exit != 1 || !strings.Contains(got.stderr, "'node' was not found on your PATH") {
		t.Errorf("%+q", got)
	}
}

func TestRunnerRejectsUnknownTarget(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.rex": "test \"t\" =\n    assert true\n"})
	got := rex(t, dir, "--test", "--target=js", "a.rex")
	if got.exit != 1 || !strings.Contains(got.stderr, "unknown target 'js'") {
		t.Errorf("%+q", got)
	}
}
