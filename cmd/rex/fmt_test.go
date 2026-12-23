package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatCommand(t *testing.T) {
	files := map[string]string{
		"src/Good.rex":            "x = 1\n",
		"src/A/Untidy.rex":        "x = 1  \n\n\n\n\ny = 2",
		"src/Wrong.rex":           "x = (1  \n",
		"src/Mixed.rex":           "f a =\n    let\n         b = a\n\t\t\tc = b\n    in c\n",
		"src/rex_modules/x/B.rex": "x = 1  \n",
		"src/.cache/C.rex":        "x = 1  \n",
		"empty/readme.txt":        "",
	}
	dir := writeFiles(t, files)
	content := func(file string) string {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if r := rex(t, dir, "fmt", "--check", "src/Good.rex"); r.exit != 0 || r.stdout+r.stderr != "" {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "fmt", "--check", "src/A"); r.exit != 1 || r.stderr != "src/A/Untidy.rex: not formatted\n" {
		t.Errorf("%+v", r)
	}
	if r := rex(t, dir, "fmt", "--diff", "src/A/Untidy.rex"); r.exit != 0 || r.stdout != "--- src/A/Untidy.rex\n+++ src/A/Untidy.rex (formatted)\n"+
		"    1 - x = 1  \n    1 + x = 1\n    4 - \n    5 - \n    5 + \n" && !strings.Contains(r.stdout, "    1 - x = 1  \n") {
		t.Errorf("%+v", r)
	}
	// It goes on after a file with a mistake, and leaves out what belongs to others
	r := rex(t, dir, "fmt", "src")
	if r.exit != 1 || r.stdout != "formatted src/A/Untidy.rex\n" || !strings.Contains(r.stderr, "-- PARSE ERROR ── src/Wrong.rex:1:") {
		t.Errorf("%+v", r)
	}
	if got := content("src/A/Untidy.rex"); got != "x = 1\n\n\ny = 2\n" {
		t.Errorf("%q", got)
	}
	for _, file := range []string{"src/Wrong.rex", "src/rex_modules/x/B.rex", "src/.cache/C.rex"} {
		if got := content(file); got != files[file] {
			t.Errorf("%s: %q", file, got)
		}
	}
	for args, want := range map[string]string{
		"fmt":             "Usage: rex fmt",
		"fmt --chekc src": "rex fmt has no option --chekc",
		"fmt empty":       "there are no .rex files in empty",
		"fmt missing.rex": "missing.rex",
	} {
		if r := rex(t, dir, strings.Fields(args)...); r.exit != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("rex %s: %+v", args, r)
		}
	}
}

func TestLineDiff(t *testing.T) {
	for _, tt := range []struct{ a, b, want string }{
		{"a\nb\nc\n", "a\nb\nc\n", ""},
		{"a\nb\nc\nd\n", "a\nc\nd\n", "    2 - b\n"},
		{"a\nc\nd\n", "a\nb\nc\nd\n", "    2 + b\n"},
		{"a\nx\nc\nd\n", "a\ny\nc\nd\n", "    2 - x\n    2 + y\n"},
		{"a", "a\n", "    2 + \n"},
	} {
		if got := lineDiff(tt.a, tt.b); got != tt.want {
			t.Errorf("%q and %q: %q, want %q", tt.a, tt.b, got, tt.want)
		}
	}
}
