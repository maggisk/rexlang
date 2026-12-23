package main

import (
	"strings"
	"testing"
)

// Without a file, all tests of a project run that are for the target.
func TestTestsInDirectories(t *testing.T) {
	test := func(name string) string { return "\ntest \"" + name + "\" =\n    assert true\n" }
	files := map[string]string{
		"rex.toml":             "[package]\nname = \"app\"\n",
		"src/A.rex":            "a = 1\n" + test("a"),
		"src/Pages/B.rex":      "import A as A\n" + test("b1") + test("b2"),
		"src/NoTests.rex":      "x = 1\n",
		"src/Both.rex":         "export platform p : Int\n" + test("both"),
		"src/Both.native.rex":  "p = 1\n" + test("natively"),
		"src/Both.browser.rex": "p = 2\n",
		"src/Page.browser.rex": "import Std:Js (jsGlobal)\n" + test("page"),
		"src/Files.rex":        "import Page (x)\n\ny = x\n" + test("files"),
		"src/Page.native.rex":  "export x = 1\n",
		"src/Server.rex":       "import Std:Http.Server (text)\n" + test("server"),
		"other/C.rex":          test("c"),
	}
	dir := writeFiles(t, files)
	for _, tt := range []struct{ args, stdout, stderr string }{
		{"test", "2 passed, 0 failed\n1 passed, 0 failed\n", ""},
		{"test src/Pages", "2 passed, 0 failed\n", ""},
		{"test src/Pages other", "2 passed, 0 failed\n1 passed, 0 failed\n", ""},
		{"test --target=browser", "1 passed, 0 failed\n", "Note: src/Files.rex is not for the browser, so its tests did not run\n"},
	} {
		r := rex(t, dir, strings.Fields(tt.args)...)
		if r.exit != 0 || !strings.Contains(r.stdout, tt.stdout) || !strings.Contains(r.stderr, tt.stderr) {
			t.Errorf("rex %s: %+v", tt.args, r)
		}
	}
	if r := rex(t, dir, "test"); strings.Count(r.stdout, "passed") != 5 {
		t.Errorf("natively: %+v", r)
	}
	if r := rex(t, dir, "test", "--target=browser"); strings.Count(r.stdout, "passed") != 5 {
		t.Errorf("in the browser: %+v", r)
	}
	// Somebody who names the file wants to know why
	if r := rex(t, dir, "test", "--target=browser", "src/Files.rex"); r.exit != 1 || !strings.Contains(r.stderr, "src/Files.rex:1") {
		t.Errorf("%+v", r)
	}
	// Other mistakes count
	broken := writeFiles(t, map[string]string{"src/A.rex": "a = b\n" + test("a")})
	if r := rex(t, broken, "test"); r.exit != 1 || !strings.Contains(r.stderr, "unbound variable: b") {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "test", "src/NoTests.rex"); r.exit != 0 {
		t.Errorf("%+v", r)
	}
	for args, want := range map[string]string{"test": "Usage: rex test", "test src": "there are no tests"} {
		in := writeFiles(t, map[string]string{"a.rex": "x = 1\n"})
		if args != "test" {
			in = writeFiles(t, map[string]string{"src/a.rex": "x = 1\n"})
		}
		if r := rex(t, in, strings.Fields(args)...); r.exit != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("rex %s: %+v", args, r)
		}
	}
}
