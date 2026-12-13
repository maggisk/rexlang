package main

import (
	"strings"
	"testing"
)

// Every command is for certain targets, and says what to run instead when a flag
// or a file asks for another one.
func TestCommandsAndTargets(t *testing.T) {
	const main = "import Std:IO (println)\n\nexport\nmain _ =\n    let _ = println \"hi\"\n    in 0\n"
	files := map[string]string{
		"src/Main.rex":         main,
		"src/Main.browser.rex": "web = 1\n",
		"src/Main.native.rex":  "server = 1\n",
		"src/Web.browser.rex":  main,
	}
	const compile, build = "Write: rex --compile --target=browser ", "Write: rex build "
	tests := []struct {
		args, want string // want is part of the error, or "" if it works
	}{
		{"src/Main.rex", ""},
		{"src/Main.native.rex", ""},
		{"--target=native src/Main.rex", ""},
		{"--target=browser src/Main.rex", compile + "src/Main.rex"},
		{"src/Main.browser.rex", compile + "src/Main.browser.rex"},
		{"src/Web.browser.rex", compile + "src/Web.browser.rex"},
		{"build src/Main.native.rex", ""},
		{"build --target=browser src/Main.rex", compile + "src/Main.rex"},
		{"build src/Main.browser.rex", compile + "src/Main.browser.rex"},
		{"--compile-go src/Main.native.rex", ""},
		{"--compile-go --target=browser src/Main.rex", compile + "src/Main.rex"},
		{"--compile-go src/Main.browser.rex", compile + "src/Main.browser.rex"},
		{"--compile --target=browser src/Main.browser.rex", ""},
		{"--compile --target=browser src/Main.native.rex", build + "src/Main.native.rex"},
		{"--compile --target=native src/Main.rex", build + "src/Main.rex"},
		{"--compile src/Main.rex", "Usage: rex --compile --target=browser"},
		{"--types --target=browser src/Main.rex", ""},
		{"--types src/Main.browser.rex", ""},
		{"--types --target=browser src/Main.native.rex", "Leave out --target=browser"},
		{"--graph src/Main.browser.rex", ""},
		{"--graph --target=native src/Main.browser.rex", "Leave out --target=native"},
		{"--test --target=native src/Main.native.rex", ""},
		{"--test --target=browser src/Main.native.rex", "Leave out --target=browser"},
		{"--target=wasm src/Main.rex", "unknown target 'wasm'"},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			t.Parallel()
			r := rex(t, writeFiles(t, files), strings.Fields(tt.args)...)
			if tt.want == "" && r.exit != 0 || tt.want != "" && (r.exit != 1 || !strings.Contains(r.stderr, tt.want)) {
				t.Errorf("want %q: %+v", tt.want, r)
			}
			// What it says to run works
			if _, command, ok := strings.Cut(r.stderr, "Write: rex "); ok {
				if r := rex(t, writeFiles(t, files), strings.Fields(command)...); r.exit != 0 {
					t.Errorf("rex %s: %+v", command, r)
				}
			}
		})
	}
}
