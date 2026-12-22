package compile

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// node runs a JavaScript program in a directory and returns what it prints.
func node(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("node %s: %v", strings.Join(args, " "), err)
	}
	return string(out)
}

// Without --module=esm, a companion file becomes part of the program, and then the engine refuses an import or export that is left in it.
// So that is an error here, wherever it stands on its line.
func TestExportsThatOnlyModulesCanHave(t *testing.T) {
	main := `import Std:IO (println)

export external draw : Int -> Int

export
main _ =
    let _ = println "${draw 1}"
    in 0
`
	for _, tt := range []struct {
		name, file string
		left       string // what the error shows, or "" if there is none
	}{
		{"at the start of a line", "export const draw = (n) => n;", ""},
		{"after a blank", " export const draw = (n) => n;", "export const draw = (n) => n;"},
		{"after a statement", "const a = 1; export const draw = (n) => n + a;", "const a = 1; export const draw = (n) => n + a;"},
		{"after a comment", "/* it draws */ export function draw(n) { return n; }", "/* it draws */ export function draw(n) { return n; }"},
		{"a list after a blank", "const draw = (n) => n;\n  export { draw };", "export { draw };"},
		{"an import after a blank", " import { nothing } from './rex_prelude.mjs';\nexport const draw = (n) => n;", "import { nothing } from './rex_prelude.mjs';"},
		{"an import for what it does", "export const draw = (n) => n; import './other.mjs';", "export const draw = (n) => n; import './other.mjs';"},
		{"a default import", "export const draw = (n) => n;\n\timport other from 'other';", "import other from 'other';"},
		{"what only a module knows about itself", "export const draw = (n) => import.meta.url.length;", "export const draw = (n) => import.meta.url.length;"},
		{"other uses of the words", "const o = { import: 1, export: (x) => x }; class A { export(n) { return n; } import(n) { return n; } }\n" +
			"export const draw = (n) => o.export(o.import) && new A().export(n); // export { draw }\nconst load = () => import('./other.mjs');\nimport('node:fs');", ""},
	} {
		dir := project(t, map[string]string{"rex.toml": "[package]\nname = \"app\"\n", "src/Main.rex": main, "src/Main.mjs": tt.file})
		r := check(t, filepath.Join(dir, "src/Main.rex"), "browser")
		for _, mode := range []string{"cjs", "global"} {
			err := r.BuildJavaScript(filepath.Join(dir, mode), mode)
			if tt.left != "" && (err == nil || !strings.Contains(err.Error(), "\n\n    "+tt.left+"\n\n")) {
				t.Errorf("%s, %s: %v", tt.name, mode, err)
			} else if tt.left == "" && err != nil {
				t.Errorf("%s, %s: %v", tt.name, mode, err)
			}
		}
	}
}

// Companion files are part of the program in every kind of module, with the
// generated files that they import.
func TestModuleKinds(t *testing.T) {
	files := map[string]string{
		"rex.toml": "[package]\nname = \"app\"\n",
		"src/Shapes.rex": `import Std:Maybe (Maybe)

export type Shape = Circle Int | Dot

export external parse : String -> Maybe Shape

export external sizes : Shape -> [Int]
`,
		"src/Shapes.mjs": `/*
import { x } from "./somewhere.mjs" is what this file does not do.
export default neither. It's "quoted.
*/
// import { x } from "./somewhere.mjs"
import {
    just as some,
    nothing,
    arrayToList,
} from './rex_prelude.mjs';
import * as Types from "./Shapes.types.mjs";

const parsers = { dot: () => Types.Dot };

const text = ` + "`${[`\n" + `import nothing` + "\n` /* ` */].length}\n" + `export { nothing }
` + "`" + `, quote = /["'/*]/, half = text.length / 2 / 1, rest = "/* \" import";

export function parse(text) {
    const n = Number(text);
    return Number.isInteger(n) ? some(Types.Circle(n)) : text in parsers ? some(parsers[text]()) : nothing;
}

export const sizes = (shape) => arrayToList(shape.$tag === "Circle" ? [shape._0] : []);
`,
		"src/Main.rex": `import Std:IO (println)
import Std:Maybe (Just, Nothing)
import Shapes (Circle, Dot, parse, sizes)

text s =
    match parse s
        when Just (Circle n) ->
            "circle ${n} ${sizes (Circle n)}"
        when Just Dot ->
            "dot"
        when Nothing ->
            "nothing"

export
main _ =
    let _ = println "${text "3"}, ${text "dot"}, ${text "x"}"
    in 0
`,
	}
	// The same file with an import at its start, after a byte order mark
	marked := maps.Clone(files)
	marked["src/Shapes.mjs"] = "\ufeff" + files["src/Shapes.mjs"][strings.Index(files["src/Shapes.mjs"], "import {\n"):]
	const want = "circle 3 [3], dot, nothing\n"
	for _, tt := range []struct {
		mode, file string
		args       []string
	}{
		{"esm", "Main.mjs", []string{"Main.mjs"}},
		{"cjs", "Main.cjs", []string{"-e", `require("./Main.cjs").main()`}},
		{"global", "Main.js", []string{"Main.js"}},
		{"global:App", "Main.js", []string{"Main.js"}},
	} {
		for _, files := range []map[string]string{files, marked} {
			dir := project(t, files)
			r := check(t, filepath.Join(dir, "src/Main.rex"), "browser")
			out := filepath.Join(dir, "out")
			if err := r.BuildJavaScript(out, tt.mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(out, "Main.mjs"), filepath.Join(out, tt.file)); err != nil {
				t.Fatal(err)
			}
			if got := node(t, out, tt.args...); got != want {
				t.Errorf("%s: %s", tt.mode, got)
			}
		}
	}

	// Other files exist only next to an ES module
	files["src/Shapes.mjs"] = "import { helper } from \"./helper.mjs\";\n" + files["src/Shapes.mjs"]
	dir := project(t, files)
	for _, mode := range []string{"cjs", "global"} {
		err := check(t, filepath.Join(dir, "src/Main.rex"), "browser").BuildJavaScript(filepath.Join(dir, "out"), mode)
		if err == nil || !strings.Contains(err.Error(), `import { helper } from "./helper.mjs"`) || !strings.Contains(err.Error(), "--module=esm") {
			t.Errorf("%s: %v", mode, err)
		}
	}
}
