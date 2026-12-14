package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What a target does not have, where it takes more than one program or a companion file to show it. The cases in
// errors/function-that-a-browser-does-not-have* have the rest.

// TestTestsThatATargetCannotRun checks that such tests say so, count as skipped and let the others run.
func TestTestsThatATargetCannotRun(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"rex.toml": "[package]\nname = \"app\"\n",
		"src/Page.rex": `import Std:Env (getEnv, getEnvOr)
import Std:IO (readFile)
import Std:Result (isErr)
import Host (onlyInGo, onlyInJS, both)

home _ = getEnvOr "REX_IS_NEVER_SET" "/"

size = both 1

test "both one" =
    assert size == 2

test "go environment" =
    assert home () == "/"

test "go file" =
    assert isErr (readFile "no such file")

test "go external" =
    assert onlyInGo 1 == 2

test "js external" =
    assert onlyInJS 1 == 2

test "both two" =
    assert both 2 == 3
`,
		"src/Host.rex": "export external onlyInGo : Int -> Int\n\nexport external onlyInJS : Int -> Int\n\nexport external both : Int -> Int\n",
		"src/Host.go":  "package app\n\nfunc app_Host_onlyInGo(n int64) int64 { return n + 1 }\n\nfunc app_Host_both(n int64) int64 { return n + 1 }\n",
		"src/Host.mjs": "const add = (n) => n + 1;\nexport { add as onlyInJS, add as both };\n",
	}
	const (
		environment = "SKIP: go environment — Std:Env.getEnvOr is not available on the browser target\n"
		file        = "SKIP: go file — Std:IO.readFile is not available on the browser target\n"
		inGo        = "SKIP: go external — Host.onlyInGo is not available on the browser target\n"
		inJS        = "SKIP: js external — Host.onlyInJS is not available on the native target\n"
	)
	for _, tt := range []struct {
		target, only, stdout, stderr string
	}{
		{"browser", "", "3 passed, 0 failed, 3 skipped\n", environment + file + inGo},
		{"native", "", "5 passed, 0 failed, 1 skipped\n", inJS},
		{"browser", "go", "0 passed, 0 failed, 6 skipped\n", environment + file + inGo},
		{"browser", "both", "2 passed, 0 failed, 4 skipped\n", ""},
		{"native", "js", "0 passed, 0 failed, 6 skipped\n", inJS},
	} {
		t.Run(tt.target+" "+tt.only, func(t *testing.T) {
			t.Parallel()
			_, r := command(t, files, "--test", "--target="+tt.target, "--only="+tt.only, "src/Page.rex")
			if r.exit != 0 || r.stdout != tt.stdout || r.stderr != tt.stderr {
				t.Errorf("want %s and %s: %s", tt.stdout, tt.stderr, r)
			}
		})
	}
}

// TestExternalWithANameOfTheLibrary checks that a file is not taken for a module of the standard library because of its name.
func TestExternalWithANameOfTheLibrary(t *testing.T) {
	t.Parallel()
	_, r := command(t, map[string]string{"Bitwise.rex": `export external bitNot : Int -> Int

test "uses it" =
    assert (bitNot 0 == -1)
`}, "--test", "--target=browser", "Bitwise.rex")
	if r.exit != 0 || r.stdout != "0 passed, 0 failed, 1 skipped\n" || r.stderr != "SKIP: uses it — Bitwise.bitNot is not available on the browser target\n" {
		t.Error(r)
	}
}

// TestExternalsThatATargetDoesNotHave checks the errors for those that a companion file should implement, and for what
// runs whenever the program starts.
func TestExternalsThatATargetDoesNotHave(t *testing.T) {
	t.Parallel()
	const (
		toml  = "[package]\nname = \"app\"\n"
		host  = "export external draw : Int -> String -> ()\n\nexport external width : Int\n"
		draws = "import Host (draw)\n\npicture n =\n    draw n \"x\"\n\nexport\nmain _ =\n    let _ = picture 1\n    in 0\n"
		inJS  = "export function draw(n, text) {}\n"
		inGo  = "package app\n\nfunc app_Host_draw(n int64, text string) {}\n"
	)
	compile := []string{"--compile", "--target=browser", "src/Main.rex"}
	for _, tt := range []struct {
		name string
		more map[string]string
		args []string
		want []string // nil if it works
	}{
		{"no file", map[string]string{"src/Host.go": inGo}, compile,
			[]string{"Host.draw is not available on the browser target", "main → picture → Host.draw", "no file src/Host.mjs", "export function draw(a1, a2) {", `4|     draw n "x"`}},
		{"a file without it", map[string]string{"src/Host.mjs": "// export function draw() {}\nexport const width = 5;\n"}, compile,
			[]string{"Host.draw is not available on the browser target", "src/Host.mjs", "export function draw(a1, a2) {", `4|     draw n "x"`}},
		{"a forgotten export without semicolons", map[string]string{"src/Host.mjs": "export const width = 1 + 4\nfunction draw(n, text) {\n    return width\n}\n"}, compile,
			[]string{"Host.draw is not available on the browser target", "src/Host.mjs", `4|     draw n "x"`}},
		{"a file with it", map[string]string{"src/Host.mjs": inJS}, compile, nil},
		{"a file with it after a template with a text in it", map[string]string{"src/Host.mjs": "export const width = 5,\n    visible = (on) => `${on ? \"block\" : \"none\"}`,\n    draw = (n, text) => {};\n"}, compile, nil},
		{"a file with it that starts with a byte order mark", map[string]string{"src/Host.mjs": "\ufeff" + inJS}, compile, nil},
		{"a constant", map[string]string{"src/Host.mjs": inJS, "src/Main.rex": "import Host (width)\n\nexport\nmain _ =\n    width\n"}, compile,
			[]string{"Host.width is not available on the browser target", "export const width =", "5|     width"}},
		{"only for browsers", map[string]string{"src/Host.mjs": inJS}, []string{"src/Main.rex"},
			[]string{"Host.draw is not available on the native target", "main → picture → Host.draw", "no file src/Host.go", "func app_Host_draw(a1 int64, a2 string) any {", `4|     draw n "x"`}},
		{"nobody has it", nil, []string{"src/Main.rex"},
			[]string{"the external 'draw' is a function in Go, but there is no file src/Host.go", "1| export external draw"}},
		{"in a file for one target", map[string]string{"src/Where.rex": "export\nplace _ = host ()\n", "src/Where.browser.rex": "import Host (draw)\n\nhost _ = draw 1 \"x\"\n",
			"src/Main.rex": "import Where (place)\n\nexport\nmain _ =\n    let _ = place ()\n    in 0\n"}, compile,
			[]string{"src/Where.browser.rex", "main → Where.place → Where.host → Host.draw. Leave it out here.", `3| host _ = draw 1 "x"`}},
		{"when the program starts", map[string]string{"src/Main.rex": "import Std:IO (readFile)\n\n_ = readFile \"settings\"\n\nexport\nmain _ = 0\n"}, compile,
			[]string{"Std:IO.readFile is not available on the browser target", `3| _ = readFile "settings"`}},
		{"when the tests start", map[string]string{"src/Main.rex": "import Std:IO (readFile)\n\n_ = readFile \"settings\"\n\ntest \"t\" =\n    assert true\n"},
			[]string{"--test", "--target=browser", "src/Main.rex"},
			[]string{"Std:IO.readFile is not available on the browser target", `3| _ = readFile "settings"`}},
		{"when a package starts", map[string]string{"rex.toml": toml + "\n[dependencies]\nlib = { path = \"lib\" }\n", "lib/rex.toml": "[package]\nname = \"lib\"\n",
			"lib/src/Log.rex": "import Std:IO (appendFile)\n\nbegin _ = appendFile \"log\" \"start\"\n\n_ = begin ()\n\nexport\nline = \"-\"\n",
			"src/Main.rex":    "import lib:Log (line)\n\nexport\nmain _ = 0\n"}, compile,
			[]string{"lib/src/Log.rex", "_ = ... → lib:Log.begin → Std:IO.appendFile", `3| begin _ = appendFile "log" "start"`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"rex.toml": toml, "src/Host.rex": host, "src/Main.rex": draws}
			for name, text := range tt.more {
				files[name] = text
			}
			_, r := command(t, files, tt.args...)
			if (r.exit == 0) != (tt.want == nil) {
				t.Error(r)
			}
			for _, want := range tt.want {
				if !strings.Contains(r.stderr, want) {
					t.Errorf("want %q: %s", want, r)
				}
			}
		})
	}
}

// TestCheckExternalsOfOneTarget checks a library that has some externals for one target only. rex check lists those of the other one, and it is
// an error if an external has no version at all.
func TestCheckExternalsOfOneTarget(t *testing.T) {
	t.Parallel()
	const host = "export external both : Int -> Int\n\nexport external onlyInGo : Int -> Int\n\nexport external onlyInJS : Int -> Int\n"
	complete := map[string]string{
		"rex.toml":     "[package]\nname = \"lib\"\nversion = \"0.1.0\"\n",
		"src/Host.rex": host,
		"src/Host.go":  "package lib\n\nfunc lib_Host_both(n int64) int64 { return n }\n\nfunc lib_Host_onlyInGo(n int64) int64 { return n }\n",
		"src/Host.mjs": "const same = (n) => n;\n// export const onlyInGo = same;\nexport { same as both, same as onlyInJS };\n",
		"src/Dom.rex":  "export external draw : Int -> ()\n",
		"src/Dom.mjs":  "export function draw(n) {}\n",
		"src/File.rex": "export external open : String -> Int\n",
		"src/File.go":  "package lib\n\nvar lib_File_open = func(path string) int64 { return 1 }\n",
	}
	for _, tt := range []struct {
		name, target, file, text string
		exit                     int
		want                     []string
	}{
		{"native", "native", "", "", 0, []string{"Only for the browser target: Dom.draw, Host.onlyInJS\n", "Go compilation passed\n"}},
		{"browser", "browser", "", "", 0, []string{"Only for the native target: File.open, Host.onlyInGo\n", "JS companion check passed\n"}},
		{"one that nobody has, natively", "native", "src/Host.rex", host + "\nexport external none : Int -> Int\n", 1, []string{"Host", "none", "src/Host.go", "src/Host.mjs"}},
		{"one that nobody has, browser", "browser", "src/Host.rex", host + "\nexport external none : Int -> Int\n", 1, []string{"Host", "none", "src/Host.go", "src/Host.mjs"}},
		{"a module without files, natively", "native", "src/New.rex", "export external draw : Int -> Int\n", 1, []string{"New", "draw", "src/New.go"}},
		{"a module without files, browser", "browser", "src/New.rex", "export external draw : Int -> Int\n", 1, []string{"New", "draw", "src/New.mjs"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			for name, text := range complete {
				files[name] = text
			}
			if tt.file != "" {
				files[tt.file] = tt.text
			}
			dir, r := command(t, files, "check", "--target="+tt.target)
			if r.exit != tt.exit {
				t.Error(r)
			}
			for _, want := range tt.want {
				if !strings.Contains(r.stdout+r.stderr, want) {
					t.Errorf("want %q: %s", want, r)
				}
			}
			if tt.exit == 1 && strings.Contains(r.stderr, "onlyIn") {
				t.Errorf("one target is enough: %s", r)
			}
			if tt.target == "native" { // the author needs this file to write the missing function
				if _, err := os.Stat(filepath.Join(dir, "src", "rex_runtime.go")); err != nil {
					t.Error(err)
				}
			}
		})
	}
}
