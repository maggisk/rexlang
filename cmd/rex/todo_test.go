package main

import (
	"strings"
	"testing"
)

// What is finished must not have a todo, wherever it is. Other warnings are for
// those who can do something about them.
func TestTodoInImportedModules(t *testing.T) {
	unreachable := "\nexport\npick x =\n    match x\n        when _ ->\n            1\n        when 2 ->\n            3\n"
	files := map[string]string{
		"app/rex.toml":     "[package]\nname = \"app\"\n\n[dependencies]\nlib = { path = \"../lib\" }\n",
		"app/src/Own.rex":  "export\nlater x = todo \"own\"\n" + unreachable,
		"app/src/Main.rex": "import Own (later)\n\nexport\nmain _ = if 1 == 2 then later 1 else 0\n\ntest \"t\" =\n    assert true\n",
		"app/src/Use.rex":  "import lib:Pack (later)\n\nexport\nmain _ = if 1 == 2 then later 1 else 0\n\ntest \"t\" =\n    assert true\n",
		"lib/rex.toml":     "[package]\nname = \"lib\"\n",
		"lib/src/Pack.rex": "export\nlater x = todo \"pack\"\n" + unreachable,
	}
	app := writeFiles(t, files) + "/app"
	for file, wants := range map[string]struct{ todo, other string }{
		"src/Main.rex": {"Warning: src/Own.rex:2: todo remains in code\n", "Warning: src/Own.rex:9: "},
		"src/Use.rex":  {"Warning: ../lib/src/Pack.rex:2: todo remains in code\n", ""},
	} {
		for _, tt := range []struct {
			args []string
			exit int
			want string
		}{
			{[]string{file}, 0, ""},
			{[]string{"--types", file}, 0, ""},
			{[]string{"--safe", file}, 1, "--safe: todo must be resolved"},
			{[]string{"build", file}, 1, "todo must be resolved before building"},
			{[]string{"--test", file}, 1, "todo must be resolved before building or testing"},
			{[]string{"--compile", "--target=browser", file}, 1, "todo must be resolved before building"},
		} {
			r := rex(t, app, tt.args...)
			if r.exit != tt.exit || strings.Count(r.stderr, wants.todo) != 1 || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("rex %v: %+v", tt.args, r)
			}
			if wants.other != "" && !strings.Contains(r.stderr, wants.other) || wants.other == "" && strings.Contains(r.stderr, "unreachable") {
				t.Errorf("rex %v: other warnings are wrong: %s", tt.args, r.stderr)
			}
		}
	}
	// Each is printed once, however many files import the module
	if r := rex(t, app, "--test", "src/Main.rex", "src/Main.rex", "src/Own.rex"); strings.Count(r.stderr, "src/Own.rex:2: todo") != 1 {
		t.Errorf("%+v", r)
	}
}
