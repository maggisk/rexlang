package resolve_test

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/programtest"
	"github.com/maggisk/rexlang/internal/resolve"
)

// Each program has the module Http, and what is not said is this.
func httpModule(files map[string]string) map[string]string {
	sources := map[string]string{
		"Http":         "platform fetch : String -> Int\n",
		"Http.native":  "fetch _ = 1\n",
		"Http.browser": "fetch _ = 2\n",
		"Lib":          "export type Box = Box Int\n\nexport trait Loud a where\n    loud : a -> String\n\nexport\nfetch = 1\n\nexport\nother = 1\n",
		"Main":         "import Http as H\n\nmain _ = 0\n",
	}
	for name, text := range files {
		sources[name] = text
		if text == "" {
			delete(sources, name)
		}
	}
	return sources
}

func TestPlatformDeclarations(t *testing.T) {
	const use = "import Http (fetch)\n\nmain _ = fetch \"\"\n"
	for _, tt := range []struct {
		name  string
		files map[string]string
		// Where the error is, as in Http.rex:1, and what it says. "" if there is none
		at, want string
	}{
		{"nothing uses it", nil, "", ""},
		{"Foo.rex uses it, and is used by it", map[string]string{"Http": "platform fetch : String -> Int\n\ntwice x = fetch x + fetch x\n\nsize = 1\n", "Http.native": "fetch _ = size\n"}, "", ""},
		{"external", map[string]string{"Http.native": "external fetch : String -> Int\n"}, "", ""},
		{"a part of a pattern", map[string]string{"Http.native": "let (fetch, other) = (\\_ -> 1, 2)\n"}, "", ""},
		{"exported", map[string]string{"Http": "export platform fetch : String -> Int\n", "Main": use}, "", ""},
		{"exported in the line above", map[string]string{"Http": "export\nplatform fetch : String -> Int\n", "Main": use}, "", ""},
		{"exported by both", map[string]string{"Http": "export platform fetch : String -> Int\n", "Http.native": "export\nfetch _ = 1\n", "Main": use}, "", ""},
		{"exported by both, external", map[string]string{"Http": "export platform fetch : String -> Int\n", "Http.native": "export external fetch : String -> Int\n", "Main": use}, "", ""},
		{"exported, and in a list", map[string]string{"Http": "export platform fetch : String -> Int\n\nexport fetch\n", "Http.native": "export fetch, other\nfetch _ = 1\nother = 1\n", "Main": use}, "", ""},
		{"not exported", map[string]string{"Main": use}, "Main.rex:1", "'fetch' is not exported by module 'Http'. It exists there, but has no 'export'"},

		{"no definition", map[string]string{"Http.native": "other = 1\n"}, "Http.rex:1",
			"Http.native.rex does not define 'fetch', which Http.rex declares for every platform. Write it there:\n\n    fetch _ =\n        todo \"fetch\""},
		{"no file", map[string]string{"Http.native": ""}, "Http.rex:1",
			"there is no file Http.native.rex to define 'fetch', which Http.rex declares for every platform. Make one with this in it:\n\n    fetch _ =\n        todo \"fetch\""},
		{"no file at all", map[string]string{"Http.native": "", "Http.browser": ""}, "Http.rex:1", "there is no file Http.native.rex"},
		{"no definition of a constant", map[string]string{"Http": "\nplatform size : Int\n", "Http.native": "x = 1\n"}, "Http.rex:2", "    size =\n        todo \"size\""},
		{"no definition, with constraints", map[string]string{"Http": "platform show2 : (Show a, Show b) => a -> (a -> b) -> String\n"}, "Http.rex:1", "    show2 _ _ =\n        todo \"show2\""},
		{"only imported there", map[string]string{"Http.native": "import Lib (fetch)\n"}, "Http.native.rex:1",
			"Http.rex declares 'fetch' (line 1 of Http.rex), so this file has to define it, and an import does not. Give the module a name and define it:\n\n    import Lib as Lib\n\n    fetch = Lib.fetch"},
		{"imported in Foo.rex", map[string]string{"Http": "import Lib (fetch)\n\nplatform fetch : String -> Int\n"}, "Http.rex:3",
			"'fetch' is imported from Lib (line 1), so this declaration needs another name"},
		{"a method there", map[string]string{"Http.native": "trait Fetch a where\n    fetch : a -> Int\n"}, "Http.native.rex:2",
			"'fetch' is a method of the trait Fetch, but line 1 of Http.rex declares it with 'platform'. One of them needs another name"},

		{"defined in Foo.rex", map[string]string{"Http": "platform fetch : String -> Int\n\nfetch _ = 1\n", "Http.native": ""}, "Http.rex:3",
			"'fetch' is declared with 'platform' (line 1), so Http.native.rex and Http.browser.rex define it, and this file cannot. Move this definition there, or leave out the declaration"},
		{"defined in Foo.rex too", map[string]string{"Http": "fetch _ = 1\n\nplatform fetch : String -> Int\n"}, "Http.rex:1", "'fetch' is declared with 'platform' (line 3)"},
		{"an external in Foo.rex", map[string]string{"Http": "platform fetch : String -> Int\n\nexternal fetch : String -> Int\n"}, "Http.rex:3", "'fetch' is declared with 'platform' (line 1)"},
		{"declared twice", map[string]string{"Http": "platform fetch : String -> Int\n\nplatform fetch : String -> Int\n"}, "Http.rex:3", "'fetch' is declared twice (first at line 1)"},
		{"defined twice there", map[string]string{"Http.native": "fetch _ = 1\nfetch _ = 2\n"}, "Http.native.rex:2", "duplicate top-level definition 'fetch'"},
		{"declared in a file for one target", map[string]string{"Http": "x = 1\n", "Http.native": "platform fetch : Int\nfetch = 1\n"}, "Http.native.rex:1",
			"'platform' says what the files for both targets define, so it belongs in Http.rex, and not in a file for one target. Move this declaration there"},
		{"declared in a file for one target, without another", map[string]string{"Http": "", "Http.native": "platform fetch : Int\nfetch = 1\n"}, "Http.native.rex:1", "it belongs in Http.rex"},

		{"exported by the definition alone", map[string]string{"Http.native": "\nexport\nfetch _ = 1\n"}, "Http.native.rex:3",
			"this exports 'fetch', but its declaration (line 1 of Http.rex) does not. That one decides, for both targets. Write 'export platform fetch : ...' there, or leave out the export here"},
		{"exported by the external alone", map[string]string{"Http.native": "export external fetch : String -> Int\n"}, "Http.native.rex:1", "this exports 'fetch', but its declaration (line 1 of Http.rex) does not"},
		{"exported by a list there", map[string]string{"Http.native": "fetch _ = 1\nother = 1\nexport other, fetch\n"}, "Http.native.rex:3", "this exports 'fetch', but its declaration (line 1 of Http.rex) does not"},
		{"exported by a list in Foo.rex", map[string]string{"Http": "export fetch\nplatform fetch : String -> Int\n"}, "Http.rex:1", "this exports 'fetch', but its declaration (line 2) does not"},

		{"types that Foo.rex has", map[string]string{"Http": "import Lib (Box, Loud)\nimport Lib as L\ntype Own = Own\ntype alias Pair = (Own, Box)\nplatform fetch : Loud a => a -> Pair -> L.Box -> Ordering -> Own\n"}, "", ""},
		{"a type that both import", map[string]string{"Http": "import Lib (Box)\nplatform fetch : Box -> Int\n", "Http.native": "import Lib (Box)\nfetch _ = 1\n"}, "", ""},
		{"a type with something of the other file in it", map[string]string{"Http": "type Page = Page Node\nplatform fetch : Page -> Int\n", "Http.native": "type Node = Node\nfetch _ = 1\n"}, "", ""},
		{"a type that the other file defines", map[string]string{"Http": "\nplatform fetch : [Node] -> Int\n", "Http.native": "type Node = Node\nfetch _ = 1\n"}, "Http.rex:2",
			"the type 'Node' is from line 1 of Http.native.rex, but what is declared with 'platform' has the same type on both targets. Define it in Http.rex"},
		{"a type that the other file imports", map[string]string{"Http": "platform fetch : (Int, Box) -> Int\n", "Http.native": "import Lib (Box)\nfetch _ = 1\n"}, "Http.rex:1",
			"the type 'Box' is from line 1 of Http.native.rex, but what is declared with 'platform' has the same type on both targets. Import it in Http.rex: import Lib (Box)"},
		{"a module that the other file imports", map[string]string{"Http": "platform fetch : L.Box -> Int\n", "Http.native": "import Lib as L\nfetch _ = 1\n"}, "Http.rex:1",
			"the type 'L.Box' is from line 1 of Http.native.rex, but what is declared with 'platform' has the same type on both targets. Import it in Http.rex: import Lib as L"},
		{"a trait that the other file imports", map[string]string{"Http": "platform fetch : Loud a => a -> Int\n", "Http.native": "import Lib (Loud)\nfetch _ = 1\n"}, "Http.rex:1", "the trait 'Loud' is from line 1 of Http.native.rex"},
		{"a type of the Prelude that the other file hides", map[string]string{"Http": "platform fetch : Ordering -> Int\n", "Http.native": "type Ordering = Up\nfetch _ = 1\n"}, "Http.rex:1", "the type 'Ordering' is from line 1 of Http.native.rex"},
		{"another name for a type of the other file", map[string]string{"Http": "type alias Outer = Maybe2 Inner\ntype Maybe2 a = No | Yes a\ntype alias Inner = [Node]\nplatform fetch : Outer -> Int\n", "Http.native": "type Node = Node\nfetch _ = 1\n"}, "Http.rex:4",
			"the type 'Outer' stands for something with 'Node', which is from line 1 of Http.native.rex"},
		{"a type that does not exist", map[string]string{"Http": "platform fetch : Nodes -> Int\n"}, "Http.rex:1", "unknown type 'Nodes'"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := resolve.Resolve(programtest.Load(t, "native", httpModule(tt.files)))
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil {
				t.Fatalf("accepted: %v", p)
			}
			d := diag.Of(err)
			if d.File = d.File[strings.LastIndex(d.File, "/")+1:]; !strings.HasPrefix(tt.at, d.File+":") || !strings.HasSuffix(tt.at, ":"+string(rune('0'+d.Line))) {
				t.Errorf("at %s:%d, not %s", d.File, d.Line, tt.at)
			}
			if got := strings.ReplaceAll(d.Msg, "src/", ""); !strings.Contains(got, tt.want) {
				t.Errorf("got\n%s\n\nwant\n%s", got, tt.want)
			}
		})
	}
}
