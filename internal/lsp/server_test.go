package lsp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// session sends messages to a server and returns what it says about each file,
// with the last message for a file last: "Main.rex 2: unbound variable: x".
type session struct {
	t      *testing.T
	dir    string
	server *server
}

func newSession(t *testing.T, files map[string]string) *session {
	s := &session{t: t, dir: t.TempDir(), server: newServer()}
	for name, text := range files {
		s.save(name, text)
	}
	return s
}

// save writes a file that is not open, or not through the editor.
func (s *session) save(name, text string) {
	s.t.Helper()
	path := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		s.t.Fatal(err)
	}
}

// send sends a notification about a file and returns the diagnostics that are
// published, as "file: line message; line message".
func (s *session) send(method, file, text string) []string {
	s.t.Helper()
	uri := "file://" + filepath.ToSlash(filepath.Join(s.dir, file))
	params := map[string]any{"textDocument": map[string]any{"uri": uri, "text": text}}
	if method == "didChange" {
		params["contentChanges"] = []any{map[string]any{"text": text}}
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "textDocument/" + method, "params": params})
	var out strings.Builder
	s.server.serve(strings.NewReader(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)), &out)

	var published []string
	for _, part := range strings.Split(out.String(), "Content-Length: ")[1:] {
		_, body, _ := strings.Cut(part, "\r\n\r\n")
		var message struct {
			Params struct {
				URI         string
				Diagnostics []struct {
					Message string
					Range   struct{ Start struct{ Line int } }
				}
			}
		}
		if err := json.Unmarshal([]byte(body), &message); err != nil {
			s.t.Fatal(err)
		}
		var found []string
		for _, d := range message.Params.Diagnostics {
			text := strings.ReplaceAll(d.Message, s.dir+"/", "")
			found = append(found, fmt.Sprintf("%d %s", d.Range.Start.Line+1, text))
		}
		published = append(published, strings.TrimPrefix(message.Params.URI, "file://"+filepath.ToSlash(s.dir)+"/")+": "+strings.Join(found, "; "))
	}
	return published
}

func (s *session) expect(what string, got []string, want ...string) {
	s.t.Helper()
	ok := len(got) == len(want)
	for i := 0; ok && i < len(got); i++ {
		ok = got[i] == want[i] || strings.HasSuffix(want[i], "...") && strings.HasPrefix(got[i], strings.TrimSuffix(want[i], "..."))
	}
	if !ok {
		s.t.Errorf("%s:\ngot  %q\nwant %q", what, got, want)
	}
}

// A change in one file can make another one right or wrong.
func TestChangesReachOtherOpenFiles(t *testing.T) {
	s := newSession(t, map[string]string{
		"rex.toml":     "[package]\nname = \"app\"\n",
		"src/Lib.rex":  "export\nsize = 1\n",
		"src/Main.rex": "import Lib (size)\n\ntwice = size * 2\n",
	})
	s.expect("open Main", s.send("didOpen", "src/Main.rex", "import Lib (size)\n\ntwice = size * 2\n"), "src/Main.rex: ")
	s.expect("open Lib", s.send("didOpen", "src/Lib.rex", "export\nsize = 1\n"), "src/Lib.rex: ")
	s.expect("rename", s.send("didChange", "src/Lib.rex", "export\nsise = 1\n"),
		"src/Lib.rex: ", "src/Main.rex: 1 'size' is not exported by module 'Lib'. Did you mean 'sise'?")
	s.expect("other type", s.send("didChange", "src/Lib.rex", "export\nsize = \"1\"\n"),
		"src/Lib.rex: ", "src/Main.rex: 3 (*) works on Int and Float, but this is String")
	s.expect("again", s.send("didChange", "src/Lib.rex", "export\nsize = 2\n"), "src/Lib.rex: ", "src/Main.rex: ")
	s.expect("no difference for Main", s.send("didChange", "src/Lib.rex", "export\nsize = 3\n"), "src/Lib.rex: ")
	s.expect("unsaved error", s.send("didChange", "src/Lib.rex", "export\nsize = \n"), "src/Lib.rex: 2 something is missing after this", "src/Main.rex: 1 src/Lib.rex, line 2: something is missing after this")
	s.expect("closed, so what is on disk counts", s.send("didClose", "src/Lib.rex", ""), "src/Lib.rex: ", "src/Main.rex: ")
}

// An error in an imported module is shown at the import that leads there.
func TestErrorsOfImportedModules(t *testing.T) {
	for _, broken := range []struct{ what, text, message string }{
		{"syntax", "x = = 1\n", "line 1: "},
		{"name", "x = 1\ny = z\n", "line 2: unbound variable: z"},
		{"type", "export x\n\nx = 1 ++ \"a\"\n", "line 3: "},
		{"import", "import Missing (x)\n", "line 1: module not found: Missing"},
		{"circle", "import Middle (m)\n", "line 1: circular import: "},
	} {
		s := newSession(t, map[string]string{
			"rex.toml":            "[package]\nname = \"app\"\n",
			"src/Fine.rex":        "export\nfine = 1\n",
			"src/Middle.rex":      "import Fine (fine)\nimport Deep.Broken\n    (x)\n\nexport\nm = 1\n",
			"src/Deep/Broken.rex": broken.text,
		})
		main := "-- Main\nimport Std:List (map)\nimport Fine (fine)\n\nimport Middle (m)\n\ny = 1\n"
		s.expect(broken.what, s.send("didOpen", "src/Main.rex", main), "src/Main.rex: 5 src/Deep/Broken.rex, "+broken.message+"...")
		s.expect(broken.what+" in a test", s.send("didChange", "src/Main.rex", "y = 1\n\ntest \"t\" =\n    import Middle (m)\n    assert true\n"),
			"src/Main.rex: 4 src/Deep/Broken.rex, "+broken.message+"...")
		s.expect(broken.what+" directly", s.send("didOpen", "src/Middle.rex", "import Fine (fine)\nimport Deep.Broken (x)\n\nexport\nm = 1\n"),
			"src/Middle.rex: 2 src/Deep/Broken.rex, "+broken.message+"...")
	}
}

// In a file for one target, the lines are those of that file.
func TestErrorsWithOverlays(t *testing.T) {
	s := newSession(t, map[string]string{
		"rex.toml":             "[package]\nname = \"app\"\n",
		"src/Page.rex":         "import Broken (x)\n\na = 1\n",
		"src/Page.browser.rex": "b = a\n",
		"src/Web.rex":          "a = 1\n",
		"src/Broken.rex":       "x = y\n",
	})
	s.expect("import in the other file", s.send("didOpen", "src/Page.browser.rex", "b = a\n"), "src/Page.browser.rex: 1 src/Broken.rex, line 1: ...")
	s.expect("own import", s.send("didOpen", "src/Web.browser.rex", "\n\nimport Broken (x)\n"), "src/Web.browser.rex: 3 src/Broken.rex, line 1: ...")
}

// The editor checks a file for one target, and that is where the definitions have to be. A mistake for the other
// one is found when that file is open.
func TestPlatformDeclarations(t *testing.T) {
	const declaration = "platform size : Int\n"
	s := newSession(t, map[string]string{
		"rex.toml":     "[package]\nname = \"app\"\n",
		"src/Host.rex": declaration,
	})
	s.expect("no definition", s.send("didOpen", "src/Host.rex", declaration),
		"src/Host.rex: 1 there is no file src/Host.native.rex to define 'size', which src/Host.rex declares for every platform...")
	s.expect("the browser's", s.send("didOpen", "src/Host.browser.rex", "\nsize = \"1\"\n"), "src/Host.browser.rex: 2 src/Host.rex declares 'size' as Int, but this is String")
	s.expect("the native one", s.send("didOpen", "src/Host.native.rex", "size = 1\n"), "src/Host.native.rex: ", "src/Host.rex: ")
	s.expect("the native one without it", s.send("didChange", "src/Host.native.rex", "sise = 1\n"),
		"src/Host.native.rex: 1 src/Host.rex, line 1: src/Host.native.rex does not define 'size'...", "src/Host.rex: 1 src/Host.native.rex does not define 'size'...")
	s.expect("a new declaration", s.send("didChange", "src/Host.rex", "-- none\n"), "src/Host.rex: ", "src/Host.browser.rex: ", "src/Host.native.rex: ")
}

func TestSignaturesInALet(t *testing.T) {
	const start = "f : a -> a\nf x =\n    let\n"
	s := newSession(t, map[string]string{"rex.toml": "[package]\nname = \"app\"\n", "src/Main.rex": ""})
	s.expect("open", s.send("didOpen", "src/Main.rex", start+"        g : a -> a\n        g y = y\n    in g x\n"), "src/Main.rex: ")
	s.expect("the definition is not written yet", s.send("didChange", "src/Main.rex", start+"        g : a -> a\n    in x\n"), "src/Main.rex: 4 ...")
	s.expect("another type", s.send("didChange", "src/Main.rex", start+"        g : a -> a\n        g y = 1\n    in g x\n"), "src/Main.rex: 5 ...")
}

// The editor marks what is wrong, counted in UTF-16, and every mistake.
func TestRangesOfErrors(t *testing.T) {
	const text = "x = \"🎈é\" ++ 1\n\ny = not 2\n"
	s := newSession(t, map[string]string{"src/Main.rex": text})
	path := filepath.Join(s.dir, "src/Main.rex")
	var got []string
	for _, d := range check(s.uri("src/Main.rex"), map[string]string{path: text}).diagnostics {
		got = append(got, fmt.Sprintf("%d:%d-%d", d.Range.Start.Line, d.Range.Start.Character, d.Range.End.Character))
	}
	if want := "[0:13-14 2:8-9]"; fmt.Sprint(got) != want {
		t.Errorf("got %v, want %s", got, want)
	}
}
