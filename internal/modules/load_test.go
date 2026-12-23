package modules

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
)

// project writes files to a temporary directory and makes cwd, a directory in
// it, the current one.
func project(t *testing.T, cwd string, files map[string]string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, cwd), 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, cwd))
}

func load(target string, entries ...string) (*Program, error) {
	return Load(Config{Target: target, Entries: entries})
}

// names returns the names of all modules but those of the standard library.
func names(p *Program) []string {
	var out []string
	for _, m := range p.Modules {
		if m.ID.Package != "Std" {
			out = append(out, m.ID.String())
		}
	}
	return out
}

const libToml = "[package]\nname = \"lib\"\n"

func appToml(deps ...string) string {
	return "[package]\nname = \"app\"\n\n[dependencies]\n" + strings.Join(deps, "\n") + "\n"
}

func TestLoadOrder(t *testing.T) {
	project(t, "app", map[string]string{
		"app/rex.toml":       appToml(`lib = { path = "../lib" }`),
		"app/src/Main.rex":   "import B (b)\nimport lib:Page (page)\nimport Html (h)\n",
		"app/src/B.rex":      "import Html (h)\nexport b = 1\n",
		"app/src/Html.rex":   "export h = 1\n",
		"lib/rex.toml":       libToml,
		"lib/src/Page.rex":   "import Html (h)\nimport lib:Html as H\nexport page = h\n",
		"lib/src/Html.rex":   "export h = 2\n",
		"lib/src/Unused.rex": "this is not parsed (\n",
	})
	p, err := load("native", "src/Main.rex")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Html", "B", "lib:Html", "lib:Page", "Main"}
	if got := names(p); !slices.Equal(got, want) {
		t.Errorf("modules %v, want %v", got, want)
	}
	if p.Modules[0] != p.Prelude {
		t.Error("the Prelude does not come first")
	}
	page := p.Modules[4]
	if page.Imports["Html"] != page.Imports["lib:Html"] {
		t.Error("a package that names itself gets another module")
	}
	main := p.Entries[0]
	if main.Imports["Html"] == page.Imports["Html"] {
		t.Error("app and package share the module Html")
	}
	if main.ID.Package != "app" || !main.ID.Own || page.ID.Own {
		t.Errorf("wrong identity: %+v %+v", main.ID, page.ID)
	}
	if len(p.Packages) != 2 {
		t.Errorf("%d packages, want 2", len(p.Packages))
	}
}

// A test may use modules that use the tested one.
func TestImportsInTests(t *testing.T) {
	project(t, ".", map[string]string{
		"src/Shape.rex":   "import Math (m)\nexport s = 1\ntest \"t\" =\n    import Drawing (draw)\n    assert draw\n",
		"src/Drawing.rex": "import Shape (s)\nexport draw = true\ntest \"t\" =\n    import Missing (x)\n    assert x\n",
		"src/Math.rex":    "export m = 1\n",
	})
	p, err := load("native", "src/Shape.rex")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(p), []string{"Math", "Shape", "Drawing"}; !slices.Equal(got, want) {
		t.Errorf("modules %v, want %v", got, want)
	}
	if drawing := p.Modules[3]; drawing.Imports["Shape"] != p.Entries[0] {
		t.Error("the test and the module it imports see different modules")
	}
}

func TestOverlay(t *testing.T) {
	project(t, ".", map[string]string{
		"src/Main.rex":         "import Where (name)\n",
		"src/Where.rex":        "-- base\nexport\nname = host\n",
		"src/Where.native.rex": "-- native\nhost = \"native\"\n\nlet (a, b) = host\n",
		"src/Where.mjs":        "",
		"src/Dom.browser.rex":  "export external dom : Int\n",
		"src/Dom.mjs":          "export const dom = 1;\n",
		"src/Both.rex":         "import Dom (dom)\n",
	})
	p, err := load("native", "src/Main.rex")
	if err != nil {
		t.Fatal(err)
	}
	where := p.Modules[1]
	if len(where.Files) != 2 {
		t.Fatalf("%d files, want 2", len(where.Files))
	}
	host := where.Decls[slices.IndexFunc(where.Decls, func(e ast.Expr) bool { l, ok := e.(ast.Let); return ok && l.Name == "host" })].(ast.Let)
	if file, line := where.Locate(host.Line); file.Name != "src/Where.native.rex" || line != 2 {
		t.Errorf("host is at %s:%d", file.Name, line)
	}
	d := where.Report(diag.Errorf("Type error", host.Line, "wrong"))
	if d.File != "src/Where.native.rex" || d.Line != 2 || d.Source != `host = "native"` {
		t.Errorf("located at %+v", d)
	}
	if got := where.LineFrom(host.Line, 2); got != "line 2 of src/Where.rex" {
		t.Errorf("LineFrom: %s", got)
	}

	if p, err = load("browser", "src/Both.rex"); err != nil {
		t.Fatal(err)
	}
	if dom := p.Modules[1]; dom.Companion == nil || dom.Companion.Name != "src/Dom.mjs" {
		t.Errorf("companion of Dom: %+v", dom.Companion)
	}
}

func TestEntryFiles(t *testing.T) {
	files := map[string]string{
		"app/rex.toml":                    appToml(`lib = { path = "../lib" }`),
		"app/src/Api.rex":                 "import Util (u)\n",
		"app/src/Util.rex":                "export u = 1\n",
		"app/tools/Script.rex":            "import lib:Html (h)\nimport app:Util (u)\n",
		"lib/src/Html.rex":                "export h = 2\n", // without rex.toml
		"other/a.rex":                     "x = 1\n",
		"stdlib/rexfiles/Prelude.rex":     "trait Eq a where\n    eq : a -> a -> Bool\n",
		"stdlib/rexfiles/Maybe.rex":       "x = 1\n",
		"stdlib/rexfiles/Http/Server.rex": "import Std:Maybe (x)\nexternal serve : Int\n",
		"stdlib/rexfiles/http.server.go":  "package main\n",
	}
	tests := []struct {
		cwd, entry string
		module     string // package/path
		modules    []string
	}{
		{"app", "src/Api.rex", "app/Api", []string{"Util", "Api"}},
		{".", "app/src/Api.rex", "app/Api", []string{"Util", "Api"}}, // from elsewhere
		{"app", "tools/Script.rex", "/Script", []string{"lib:Html", "Util", "Script"}},
		{"app", "../other/a.rex", "/a", []string{"a"}},
		{"other", "a.rex", "/a", []string{"a"}},
		{".", "stdlib/rexfiles/Http/Server.rex", "Std/Http.Server", nil},
		{".", "stdlib/rexfiles/Prelude.rex", "Std/Prelude", nil},
	}
	for _, tt := range tests {
		t.Run(tt.cwd+":"+tt.entry, func(t *testing.T) {
			project(t, tt.cwd, files)
			p, err := load("native", tt.entry)
			if err != nil {
				t.Fatal(err)
			}
			m := p.Entries[0]
			if got := m.ID.Package + "/" + m.ID.Path; got != tt.module {
				t.Errorf("module %s, want %s", got, tt.module)
			}
			if got := names(p); !slices.Equal(got, tt.modules) {
				t.Errorf("modules %v, want %v", got, tt.modules)
			}
			if m.Files[0].Name != tt.entry {
				t.Errorf("the file is called %s", m.Files[0].Name)
			}
			if m.ID.Path == "Http.Server" && m.Companion == nil {
				t.Error("no companion")
			}
			for _, m := range p.Modules {
				if m.ID.Package == "Std" && strings.HasPrefix(tt.entry, "stdlib") && m.Files[0].Path == "" {
					t.Errorf("%s is the one of the compiler", m.ID)
				}
			}
		})
	}
}

func TestUnsavedFiles(t *testing.T) {
	project(t, ".", map[string]string{"src/Main.rex": "", "src/Util.rex": ""})
	dir, _ := os.Getwd()
	p, err := Load(Config{Target: "native", Entries: []string{"src/Main.rex"}, Contents: map[string]string{
		filepath.Join(dir, "src/Main.rex"): "import Util (u)\n",
		filepath.Join(dir, "src/Util.rex"): "export u = 1\n",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(p), []string{"Util", "Main"}; !slices.Equal(got, want) {
		t.Errorf("modules %v, want %v", got, want)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name   string
		target string
		files  map[string]string
		file   string // where the error is
		line   int
		want   []string
	}{
		{"no such file", "native", nil, "src/Main.rex", 0, []string{"cannot read the file", "no such file"}},
		{"missing module", "native", map[string]string{
			"src/Main.rex":       "\nimport Pages.Hom (x)\n",
			"src/Pages/Home.rex": "",
		}, "src/Main.rex", 2, []string{"module not found: Pages.Hom", "src/Pages/Hom.rex", "Did you mean 'Pages.Home'?"}},
		{"other case", "native", map[string]string{
			"src/Main.rex": "import HTML (x)\n",
			"src/Html.rex": "",
		}, "src/Main.rex", 1, []string{"module not found: HTML", "Did you mean 'Html'?"}},
		{"missing stdlib module", "native", map[string]string{"src/Main.rex": "import Std:Lst (x)\n"},
			"src/Main.rex", 1, []string{"unknown module", "Std:Lst", "Did you mean 'List'?"}},
		{"module of another target", "native", map[string]string{"src/Main.rex": "import Std:Js (x)\n"},
			"src/Main.rex", 1, []string{"Std:Js is only for the browser target"}},
		{"not in src", "native", map[string]string{"src/Main.rex": "import lib:A (a)\n"},
			"src/Main.rex", 1, []string{"unknown package 'lib'", "rex.toml"}},
		{"unknown package", "native", map[string]string{
			"rex.toml":     appToml(`tearex = { path = "tea" }`),
			"src/Main.rex": "import teerex:A (a)\n",
		}, "src/Main.rex", 1, []string{"unknown package 'teerex'", "[dependencies] of rex.toml", "Did you mean 'tearex'?"}},
		{"not installed", "native", map[string]string{
			"rex.toml":     appToml(`lib = { git = "https://example.com/lib", ref = "v1" }`),
			"src/Main.rex": "import lib:A (a)\n",
		}, "src/Main.rex", 1, []string{"'lib' is not installed", "rex install"}},
		{"nothing at the path", "native", map[string]string{
			"rex.toml":     appToml(`lib = { path = "lib" }`),
			"src/Main.rex": "import lib:A (a)\n",
		}, "src/Main.rex", 1, []string{"'lib' should be in lib", "no src directory"}},
		{"broken rex.toml", "native", map[string]string{
			"rex.toml":     "[package\n",
			"src/Main.rex": "",
		}, "src/Main.rex", 0, []string{"rex.toml"}},
		{"a cycle", "native", map[string]string{
			"src/Main.rex": "import A (a)\n",
			"src/A.rex":    "import B (b)\n",
			"src/B.rex":    "\n\nimport C (c)\n",
			"src/C.rex":    "import A (a)\n",
		}, "src/C.rex", 1, []string{"circular import: A -> B -> C -> A"}},
		{"a cycle through the entry", "native", map[string]string{
			"src/Main.rex": "import A (a)\n",
			"src/A.rex":    "import Main (main)\n",
		}, "src/A.rex", 1, []string{"circular import: Main -> A -> Main"}},
		{"a parse error in an overlay", "native", map[string]string{
			"src/Main.rex":     "import A (a)\n",
			"src/A.rex":        "a = 1\nb = 2\nc = 3\n",
			"src/A.native.rex": "d = 4\ne = )\n",
		}, "src/A.native.rex", 2, []string{"unexpected ')'"}},
		{"an expression at top level", "native", map[string]string{"src/Main.rex": "x = 1\n\n1 + 2\n"},
			"src/Main.rex", 3, []string{"only declarations"}},
		{"packages that disagree", "native", map[string]string{
			"rex.toml":             appToml(`lib = { path = "lib" }`, `util = { path = "util1" }`),
			"src/Main.rex":         "import util:A (a)\nimport lib:B (b)\n",
			"lib/rex.toml":         "[package]\nname = \"lib\"\n[dependencies]\nutil = { path = \"../util2\" }\n",
			"lib/src/B.rex":        "import util:A (a)\n",
			"util1/src/A.rex":      "",
			"util2/src/A.rex":      "",
			"util2/src/Unused.rex": "",
		}, "lib/src/B.rex", 1, []string{"two packages called util", "util1", "util2", "app uses", "lib uses"}},
		{"versions that disagree", "native", map[string]string{
			"rex.toml":                   appToml(`lib = { path = "lib" }`, `util = { git = "example.com/util", ref = "v1" }`),
			"src/Main.rex":               "import util:A (a)\nimport lib:B (b)\n",
			"lib/rex.toml":               "[package]\nname = \"lib\"\n[dependencies]\nutil = { git = \"example.com/util\", ref = \"v2\" }\n",
			"lib/src/B.rex":              "import util:A (a)\n",
			"rex_modules/util/src/A.rex": "",
		}, "lib/src/B.rex", 1, []string{"util", "v1", "v2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project(t, ".", tt.files)
			_, err := load(tt.target, "src/Main.rex")
			if err == nil {
				t.Fatal("no error")
			}
			d := diag.Of(err)
			if d.File != filepath.FromSlash(tt.file) || d.Line != tt.line {
				t.Errorf("at %s:%d, want %s:%d (%v)", d.File, d.Line, tt.file, tt.line, err)
			}
			for _, want := range tt.want {
				if !strings.Contains(d.Msg, want) {
					t.Errorf("%q does not mention %q", d.Msg, want)
				}
			}
		})
	}
}

// What rex.local.toml of the project says counts for every package.
func TestLocalOverrides(t *testing.T) {
	project(t, ".", map[string]string{
		"rex.toml":         appToml(`lib = { path = "lib" }`, `util = { git = "example.com/util", ref = "v1" }`),
		"rex.local.toml":   "[overrides]\nutil = { path = \"mine\" }\n",
		"src/Main.rex":     "import util:A (a)\nimport lib:B (b)\n",
		"lib/rex.toml":     "[package]\nname = \"lib\"\n[dependencies]\nutil = { git = \"example.com/util\", ref = \"v2\" }\n",
		"lib/src/B.rex":    "import util:A (a)\n",
		"mine/src/A.rex":   "",
		"other/src/A.rex":  "",
		"lib/unused.local": "",
	})
	p, err := load("native", "src/Main.rex")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(p), []string{"util:A", "lib:B", "Main"}; !slices.Equal(got, want) {
		t.Errorf("modules %v, want %v", got, want)
	}
}

// A package has the name that its rex.toml gives it, whatever a dependency calls
// it. Companion files use that name.
func TestNameOfPackage(t *testing.T) {
	project(t, ".", map[string]string{
		"rex.toml":       appToml(`database = { path = "db" }`),
		"src/Main.rex":   "import database:Db (open)\n",
		"db/rex.toml":    "[package]\nname = \"db\"\n\n[go.requires]\n\"example.com/x\" = \"v1\"\n",
		"db/src/Db.rex":  "import db:Sql (s)\nexport external open : Int\n",
		"db/src/Db.go":   "package db\n",
		"db/src/Sql.rex": "export s = 1\n",
	})
	p, err := load("native", "src/Main.rex")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(p), []string{"db:Sql", "db:Db", "Main"}; !slices.Equal(got, want) {
		t.Errorf("modules %v, want %v", got, want)
	}
	db := p.Entries[0].Imports["database:Db"]
	if db.Companion == nil || db.Companion.Text != "package db\n" || db.Package.Requires["example.com/x"] != "v1" {
		t.Errorf("companion %+v, requires %v", db.Companion, db.Package.Requires)
	}
}

func TestModulesOf(t *testing.T) {
	project(t, ".", map[string]string{
		"rex.toml":                "[package]\nname = \"app\"\n",
		"src/A.rex":               "",
		"src/A.browser.rex":       "",
		"src/Pages/B.native.rex":  "",
		"src/Pages/C.browser.rex": "",
	})
	dir, _ := os.Getwd()
	got, err := ModulesOf(dir, "native")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "src/A.rex"), filepath.Join(dir, "src/Pages/B.native.rex")}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// A module of a directory that lacks a rex.toml can only be imported if that is where the command runs. From elsewhere
// the error says what is missing, but only if that would help.
func TestSrcWithoutRexToml(t *testing.T) {
	message := func(files map[string]string, entry string) string {
		project(t, ".", files)
		_, err := load("native", entry)
		if err == nil {
			t.Fatal("no error")
		}
		return diag.Of(err).Msg
	}
	for _, module := range []string{"Lib/A.rex", "Lib/A.native.rex"} {
		got := message(map[string]string{
			"shop/src/Pages/Home.rex": "import Lib.A (a)\n",
			"shop/src/" + module:      "",
		}, "shop/src/Pages/Home.rex")
		if want := "cannot import Lib.A: it is in shop/src, but shop has no rex.toml, which makes it a project. 'rex init' there creates one"; filepath.ToSlash(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	// Somebody can keep everything in a directory called src
	got := message(map[string]string{"home/src/tries/x.rex": "import B (b)\n"}, "home/src/tries/x.rex")
	if !strings.Contains(got, "this file is not in one") {
		t.Errorf("got %s", got)
	}
}
