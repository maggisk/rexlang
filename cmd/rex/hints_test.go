package main

import (
	"strings"
	"testing"
)

// A hint to import something has to work in the module with the error: its
// package may call another one by a different name, or not know it.
func TestImportHints(t *testing.T) {
	const types = "export type Msg = Click Int\n\nexport type Point = { px : Int }\n\nexport\nclick = Click 1\n\nexport\npoint = Point 1\n"
	files := map[string]string{
		"app/rex.toml":        "[package]\nname = \"app\"\n\n[dependencies]\nlib = { path = \"../lib\" }\nui = { path = \"../core\" }\n",
		"app/src/A.rex":       types,
		"app/src/Own.rex":     "import A (click)\n\nf : Msg -> Int\nf _ = 1\n",
		"app/src/Pack.rex":    "import ui:Use (use)\n\nf : Deep -> Int\nf _ = 1\n",
		"app/src/Broken.rex":  "import A (click)\nimport lib:Broken (x)\n",
		"app/src/Sibling.rex": "import lib:Sibling (x)\n",
		"app/src/Field.rex":   "import A (point)\n\nf p = p.px\n",
		"app/scripts/run.rex": "import app:A (click)\n\nf : Msg -> Int\nf _ = 1\n",
		"lib/rex.toml":        "[package]\nname = \"lib\"\n",
		"lib/src/Broken.rex":  "export\nx = 1\n\nf : Msg -> Int\nf _ = 1\n",
		"lib/src/Types.rex":   "export type Shape = Circle\n\nexport\nc = Circle\n",
		"lib/src/Sibling.rex": "import Types (c)\n\nexport\nx = 1\n\nf : Shape -> Int\nf _ = 1\n",
		"core/rex.toml":       "[package]\nname = \"core\"\n",
		"core/src/Types.rex":  "export type Deep = Deep Int\n",
		"core/src/Use.rex":    "import Types (Deep)\n\nexport\nuse = Deep 1\n",
	}
	app := writeFiles(t, files) + "/app"
	for file, want := range map[string]string{
		"src/Own.rex":     "unknown type 'Msg'. To use the one of A, add it to the import: import A (Msg, click)\n",
		"src/Pack.rex":    "unknown type 'Deep'. There is one in ui:Types. To use it, write: import ui:Types (Deep)\n",
		"src/Broken.rex":  "unknown type 'Msg'\n",
		"src/Sibling.rex": "unknown type 'Shape'. To use the one of lib:Types, add it to the import: import Types (Shape, c)\n",
		"src/Field.rex":   "no record type has field 'px'. If this is the Point of A, say so in a signature, or import the type\n",
		"scripts/run.rex": "unknown type 'Msg'. To use the one of A, add it to the import: import app:A (Msg, click)\n",
	} {
		if r := rex(t, app, "--types", file); r.exit != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: want %s got %s", file, want, r.stderr)
		}
	}
	// A script names the modules of the project with the name of the project
	dir := writeFiles(t, map[string]string{
		"rex.toml": "[package]\nname = \"app\"\n", "src/A.rex": types, "src/B.rex": "import A (click)\n\nexport\nb = 1\n",
		"run.rex": "import app:B (b)\n\nf : Msg -> Int\nf _ = 1\n",
	})
	if r := rex(t, dir, "--types", "run.rex"); !strings.Contains(r.stderr, "There is one in app:A. To use it, write: import app:A (Msg)\n") {
		t.Errorf("%+v", r)
	}
}
