package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// generated returns the files that a command has added, by their paths.
func generated(t *testing.T, dir string, files map[string]string) []string {
	t.Helper()
	var added []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		if _, ok := files[filepath.ToSlash(name)]; !ok && !d.IsDir() {
			added = append(added, filepath.ToSlash(name))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(added)
	return added
}

// rex check looks at both targets, unless it is told to look at one.
func TestCheckBothTargets(t *testing.T) {
	const toml = "[package]\nname = \"lib\"\n"
	const goFile = "package lib\n\nfunc lib_Host_size(s string) int64 { return 1 }\n"
	const noGo, noJS = "No Go companion files found — skipping Go compilation\n", "No JavaScript companion files found — skipping the files for them\n"
	page := map[string]string{
		"rex.toml":             toml,
		"src/Page.rex":         "export type Page = Page Int\n\nexport platform open : Page -> Int\n",
		"src/Page.native.rex":  "open _ = 1\n",
		"src/Page.browser.rex": "import Std:Js (JsRef)\n\nopen (Page n) = n\n",
	}
	for _, tt := range []struct {
		name  string
		files map[string]string // "" takes one of page away
		args  string
		exit  int
		// All of stdout, and what stderr contains. DIR stands for the directory of the project
		stdout string
		stderr []string
		added  []string
	}{
		{"for both", nil, "", 0,
			"native: Rex type-check passed\nnative: " + noGo + "browser: Rex type-check passed\nbrowser: " + noJS, nil, nil},
		{"one of them", nil, "--target=native", 0, "Rex type-check passed\n" + noGo, nil, nil},
		{"the other one", nil, "--target=browser", 0, "Rex type-check passed\n" + noJS, nil, nil},

		{"an error for one target", map[string]string{"src/Page.browser.rex": "\nopen (Page n) = \"${n}\"\n"}, "", 1,
			"native: Rex type-check passed\nnative: " + noGo, []string{"browser: there is an error\n\n-- TYPE ERROR ── src/Page.browser.rex", "2| open (Page n)", "Error: rex check failed for the browser target\n"}, nil},
		{"an error for the first target", map[string]string{"src/Page.native.rex": "open = 1\n"}, "", 1,
			"browser: Rex type-check passed\nbrowser: " + noJS, []string{"native: there is an error\n\n-- TYPE ERROR ── src/Page.native.rex", "Error: rex check failed for the native target\n"}, nil},
		{"an error for the target that is not checked", map[string]string{"src/Page.browser.rex": "\nopen (Page n) = \"${n}\"\n"}, "--target=native", 0, "Rex type-check passed\n" + noGo, nil, nil},
		{"no file for one target", map[string]string{"src/Page.browser.rex": ""}, "", 1,
			"native: Rex type-check passed\nnative: " + noGo, []string{"there is no file src/Page.browser.rex to define 'open'"}, nil},
		{"the same error for both", map[string]string{"src/Page.rex": "x = 1 + \"\"\n\nexport type Page = Page Int\n\nplatform open : Page -> Int\n"}, "", 1, "",
			[]string{"native: there is an error\n\n-- TYPE ERROR ── src/Page.rex", "browser: the same error\n", "Error: rex check failed for both targets\n"}, nil},
		{"two errors", map[string]string{"src/Page.native.rex": "open = 1\n", "src/Page.browser.rex": "open = 2\n"}, "", 1, "",
			[]string{"── src/Page.native.rex", "browser: there is an error\n\n-- TYPE ERROR ── src/Page.browser.rex", "failed for both targets"}, nil},

		{"modules for one target", map[string]string{"src/Dom.browser.rex": "import Std:Js (JsRef)\n\nexport\nfirst : [JsRef] -> Int\nfirst _ = 1\n", "src/Server.native.rex": "size = 1\n"}, "", 0,
			"native: Rex type-check passed\nnative: " + noGo + "browser: Rex type-check passed\nbrowser: " + noJS, nil, nil},
		{"an error in a module for one target", map[string]string{"src/Dom.browser.rex": "size = 1 + \"\"\n"}, "", 1,
			"native: Rex type-check passed\nnative: " + noGo, []string{"browser: there is an error\n\n-- TYPE ERROR ── src/Dom.browser.rex"}, nil},
		{"all modules for one target", map[string]string{"src/Page.rex": "", "src/Page.native.rex": "", "src/Page.browser.rex": "size = 1\n"}, "", 0,
			"native: No module is for this target\nbrowser: Rex type-check passed\nbrowser: " + noJS, nil, nil},
		{"a module for all that needs one for one target", map[string]string{"src/Main.rex": "import Std:Js (JsRef)\n\nx = 1\n"}, "", 1,
			"browser: Rex type-check passed\nbrowser: " + noJS,
			[]string{"the module Std:Js is only for the browser target, and this is the native target. What needs it belongs in src/Main.browser.rex", "failed for the native target"}, nil},

		{"with Go code", map[string]string{"src/Host.rex": "export external size : String -> Int\n", "src/Host.go": goFile}, "", 0,
			"native: Rex type-check passed\nnative: Go compilation passed\nbrowser: Rex type-check passed\nbrowser: Only for the native target: Host.size\nbrowser: " + noJS, nil,
			[]string{"go.mod", "src/rex_runtime.go"}},
		{"with JavaScript code", map[string]string{"src/Host.rex": "export external size : String -> Int\n", "src/Host.mjs": "export const size = (s) => 1;\n"}, "", 0,
			"native: Rex type-check passed\nnative: Only for the browser target: Host.size\nnative: " + noGo +
				"browser: Rex type-check passed\nbrowser: Generated DIR/src/rex_prelude.mjs\nbrowser: Generated DIR/src/Page.types.mjs\nbrowser: JS companion check passed\n", nil,
			[]string{"src/Page.types.mjs", "src/rex_prelude.mjs"}},
		{"only generated JavaScript", map[string]string{"src/rex_prelude.mjs": "// rex_prelude.mjs\n", "src/Old.types.mjs": "// old\n"}, "--target=browser", 0, "Rex type-check passed\n" + noJS, nil, nil},
		{"with code for both", map[string]string{"src/Host.rex": "export external size : String -> Int\n", "src/Host.go": goFile, "src/Host.mjs": "export const size = (s) => 1;\n"}, "", 0,
			"native: Rex type-check passed\nnative: Go compilation passed\n" +
				"browser: Rex type-check passed\nbrowser: Generated DIR/src/rex_prelude.mjs\nbrowser: Generated DIR/src/Page.types.mjs\nbrowser: JS companion check passed\n", nil,
			[]string{"go.mod", "src/Page.types.mjs", "src/rex_prelude.mjs", "src/rex_runtime.go"}},
		{"an external that nobody has", map[string]string{"src/Host.rex": "export external size : String -> Int\n"}, "", 1,
			"native: Rex type-check passed\nbrowser: Rex type-check passed\n",
			[]string{"has externals that neither src/Host.go nor src/Host.mjs has:\n\n    size\n", "browser: the same error\n"}, nil},
		{"a todo", map[string]string{"src/Page.rex": "size : Int\nsize = todo \"later\"\n", "src/Page.native.rex": "", "src/Page.browser.rex": ""}, "", 0,
			"native: Rex type-check passed\nnative: " + noGo + "browser: Rex type-check passed\nbrowser: " + noJS, []string{"Warning: src/Page.rex:2: "}, nil},

		{"no name", map[string]string{"rex.toml": "[package]\n"}, "", 1, "", []string{"rex.toml must have [package] name for rex check"}, nil},
		{"no modules", map[string]string{"src/Page.rex": "", "src/Page.native.rex": "", "src/Page.browser.rex": "", "src/a.txt": "x"}, "", 1, "", []string{"no .rex files found in src/"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			for name, text := range page {
				files[name] = text
			}
			for name, text := range tt.files {
				if files[name] = text; text == "" {
					delete(files, name)
				}
			}
			dir := writeFiles(t, files)
			r := rex(t, dir, append([]string{"check"}, strings.Fields(tt.args)...)...)
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				r.stdout, r.stderr = strings.ReplaceAll(r.stdout, real, "DIR"), strings.ReplaceAll(r.stderr, real, "DIR")
			}
			r.stdout, r.stderr = strings.ReplaceAll(r.stdout, dir, "DIR"), strings.ReplaceAll(r.stderr, dir, "DIR")
			if r.exit != tt.exit || r.stdout != tt.stdout {
				t.Errorf("want exit %d and\n%s\ngot %+v", tt.exit, tt.stdout, r)
			}
			for _, want := range tt.stderr {
				if strings.Count(r.stderr, want) != 1 {
					t.Errorf("want %q once: %s", want, r.stderr)
				}
			}
			if tt.stderr == nil && r.stderr != "" {
				t.Errorf("stderr: %s", r.stderr)
			}
			if added := generated(t, dir, files); !slices.Equal(added, tt.added) {
				t.Errorf("generated %q, want %q", added, tt.added)
			}
		})
	}
}
