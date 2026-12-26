package lsp

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// shop is a project in which every kind of name is used in several files, on both targets and in tests.
var shop = map[string]string{
	"rex.toml": "[package]\nname = \"shop\"\n",
	"src/Card.rex": `import Std:Json (encodeString)

export type Card = { title : String, price : Int }

export type Color
    = Red Int
    | Blue

export opaque type Id = Id Int

export
newId : Int -> Id
newId n = Id n

export trait Priced a where
    cost : a -> Int

impl Priced Card where
    cost card = card.price

let (low, high) = (1, 100)

export
limit = high - low

text card = encodeString card

export text
`,
	"src/Shop.rex": `import Card (Card, Color, Red, Blue, Id, newId, cost, limit)
import Card as C
import Host (width)
import Std:List (map)

-- | é🎈 before a name
label : Card -> String
label card = "🎈${card.title}: ${C.text card} ${Card:cost card}"

cheaper : Card -> Card
cheaper card = { card | price = min card.price limit }

min a b = if a < b then a else b

number : C.Color -> Int
number color =
    match color
        when C.Red n
            | Red n ->
            n
        when Blue ->
            width

ids : [Id]
ids = map newId [1, 2]

test "cheaper" =
    import Host (area)
    let Card { price = price } = cheaper (Card { title = "a", price = 500 })
    assert (price == limit)
    assert (area 2 == 2 * width)
`,
	"src/Host.rex":         "export platform width : Int\n\nexport\narea n = n * width\n",
	"src/Host.native.rex":  "width = 3\n",
	"src/Host.browser.rex": "width = twice 2\n\ntwice n = n * 2\n",
	"src/Page.browser.rex": "import Card (limit)\nimport Host (width)\n\nsize = limit + width\n",
}

func openAll(t *testing.T, files map[string]string, open ...string) *session {
	s := newSession(t, files)
	s.server.cache = t.TempDir()
	for _, file := range open {
		s.send("didOpen", file, files[file])
	}
	return s
}

// uses returns the places that a request for all uses finds, each with the file and what stands there.
func (s *session) uses(file, piece string, withDeclaration bool) []string {
	s.t.Helper()
	params := s.at(file, piece)
	params["context"] = map[string]any{"includeDeclaration": withDeclaration}
	var found []struct {
		URI   string
		Range diagRange
	}
	json.Unmarshal([]byte(s.ask("textDocument/references", params)), &found)
	var all []string
	for _, f := range found {
		name := strings.TrimPrefix(f.URI, s.uri("src")+"/")
		all = append(all, fmt.Sprintf("%s:%d %s", name, f.Range.Start.Line+1, s.part(f.URI, f.Range)))
	}
	return all
}

func TestReferences(t *testing.T) {
	s := openAll(t, shop, "src/Shop.rex", "src/Card.rex", "src/Host.browser.rex")
	for _, tt := range []struct {
		file, at string
		want     []string
	}{
		{"src/Shop.rex", "price ‸limit", []string{"Card.rex:24 limit", "Page.browser.rex:1 limit", "Page.browser.rex:4 limit", "Shop.rex:1 limit", "Shop.rex:11 limit", "Shop.rex:30 limit"}},
		{"src/Host.browser.rex", "‸width =", []string{"Host.browser.rex:1 width", "Host.native.rex:1 width", "Host.rex:1 width", "Host.rex:4 width",
			"Page.browser.rex:2 width", "Page.browser.rex:4 width", "Shop.rex:3 width", "Shop.rex:22 width", "Shop.rex:31 width"}},
		{"src/Shop.rex", "card.‸title", []string{"Card.rex:3 title", "Shop.rex:8 title", "Shop.rex:29 title"}},
		{"src/Card.rex", "= ‸Red Int", []string{"Card.rex:6 Red", "Shop.rex:1 Red", "Shop.rex:18 Red", "Shop.rex:19 Red"}},
		{"src/Shop.rex", "Card:‸cost", []string{"Card.rex:16 cost", "Card.rex:19 cost", "Shop.rex:1 cost", "Shop.rex:8 cost"}},
		{"src/Card.rex", "export ‸text", []string{"Card.rex:26 text", "Card.rex:28 text", "Shop.rex:8 text"}},
		{"src/Card.rex", "‸high)", []string{"Card.rex:21 high", "Card.rex:24 high"}},
		{"src/Shop.rex", "‸map newId", []string{"Shop.rex:4 map", "Shop.rex:25 map"}},
		{"src/Shop.rex", "import ‸Card (", []string{"Page.browser.rex:1 Card", "Shop.rex:1 Card", "Shop.rex:2 Card", "Shop.rex:2 C"}},
		{"src/Shop.rex", "min a ‸b", []string{"Shop.rex:13 b", "Shop.rex:13 b", "Shop.rex:13 b"}},
	} {
		if got := s.uses(tt.file, tt.at, true); !slices.Equal(got, tt.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", tt.at, got, tt.want)
		}
	}
	if got := s.uses("src/Shop.rex", "min a ‸b", false); len(got) != 2 {
		t.Errorf("without the declaration: %q", got)
	}
	if got := s.uses("src/Shop.rex", "‸match", true); got != nil {
		t.Errorf("no name: %q", got)
	}
	// What is not saved counts. A mistake in one file does not hide the others
	s.send("didChange", "src/Card.rex", strings.Replace(shop["src/Card.rex"], "limit = high - low", "limit = low", 1))
	if got := s.uses("src/Card.rex", "‸high)", true); len(got) != 1 {
		t.Errorf("an open file: %q", got)
	}
	s.save("src/Wrong.rex", "import Card (limit)\n\nx = (\n")
	if got := s.uses("src/Shop.rex", "price ‸limit", true); len(got) != 6 {
		t.Errorf("a file with a mistake: %q", got)
	}
}

// rename returns the files that a new name changes, with their new text, or the error.
func (s *session) rename(file, piece, name string) (map[string]string, string) {
	s.t.Helper()
	params := s.at(file, piece)
	params["newName"] = name
	answer := s.ask("textDocument/rename", params)
	if message, isError := strings.CutPrefix(answer, "error "); isError {
		var e struct{ Message string }
		json.Unmarshal([]byte(message), &e)
		return nil, strings.ReplaceAll(e.Message, s.dir+"/", "")
	}
	var edit struct {
		Changes map[string][]struct {
			Range   diagRange
			NewText string
		}
	}
	json.Unmarshal([]byte(answer), &edit)
	changed := map[string]string{}
	for uri, edits := range edit.Changes {
		path := strings.TrimPrefix(uri, "file://")
		text, open := s.server.docs[uri]
		if !open {
			data, err := os.ReadFile(path)
			if err != nil {
				s.t.Fatal(err)
			}
			text = string(data)
		}
		lines := strings.Split(text, "\n")
		slices.SortFunc(edits, func(a, b struct {
			Range   diagRange
			NewText string
		}) int {
			return b.Range.Start.Character - a.Range.Start.Character
		})
		for _, e := range edits {
			line := utf16.Encode([]rune(lines[e.Range.Start.Line]))
			lines[e.Range.Start.Line] = string(utf16.Decode(line[:e.Range.Start.Character])) + e.NewText + string(utf16.Decode(line[e.Range.End.Character:]))
		}
		rel, _ := filepath.Rel(s.dir, path)
		changed[filepath.ToSlash(rel)] = strings.Join(lines, "\n")
	}
	return changed, ""
}

func TestRename(t *testing.T) {
	for _, tt := range []struct {
		file, at, name string
		// what changes in each file: pairs of an old and a new piece
		want map[string][]string
	}{
		{"src/Shop.rex", "price ‸limit", "most", map[string][]string{
			"src/Card.rex": {"limit =", "most ="}, "src/Shop.rex": {"cost, limit)", "cost, most)", "price limit", "price most", "== limit", "== most"},
			"src/Page.browser.rex": {"(limit)", "(most)", "limit +", "most +"}}},
		{"src/Host.browser.rex", "‸width =", "breite", map[string][]string{
			"src/Host.rex": {"width", "breite"}, "src/Host.native.rex": {"width", "breite"}, "src/Host.browser.rex": {"width", "breite"},
			"src/Page.browser.rex": {"width", "breite"}, "src/Shop.rex": {"width", "breite"}}},
		{"src/Card.rex", "‸title :", "name", map[string][]string{
			"src/Card.rex": {"title", "name"}, "src/Shop.rex": {"title", "name"}}},
		{"src/Card.rex", "type ‸Card", "Karte", map[string][]string{ // the constructor of a record goes with its type, and the module Card stays
			"src/Card.rex": {"type Card =", "type Karte =", "Priced Card", "Priced Karte"},
			"src/Shop.rex": {"(Card, Color", "(Karte, Color", ": Card -> S", ": Karte -> S", "{Card:cost", "{Karte:cost", ": Card -> Card", ": Karte -> Karte", "let Card {", "let Karte {", "(Card { title", "(Karte { title"}}},
		{"src/Card.rex", "type ‸Id", "Key", map[string][]string{
			"src/Card.rex": {"type Id = Id Int", "type Key = Key Int", "-> Id", "-> Key", "= Id n", "= Key n"},
			"src/Shop.rex": {"Blue, Id,", "Blue, Key,", "[Id]", "[Key]"}}},
		{"src/Shop.rex", "C.‸Red n", "Rot", map[string][]string{
			"src/Card.rex": {"= Red", "= Rot"}, "src/Shop.rex": {"Red", "Rot"}}},
		{"src/Shop.rex", "‸cost, limit", "worth", map[string][]string{
			"src/Card.rex": {"cost", "worth"}, "src/Shop.rex": {"cost", "worth"}}},
		{"src/Card.rex", "‸Priced a", "HasPrice", map[string][]string{"src/Card.rex": {"Priced", "HasPrice"}}},
		{"src/Card.rex", "‸text card", "json", map[string][]string{"src/Card.rex": {"text", "json"}, "src/Shop.rex": {"C.text", "C.json"}}},
		{"src/Card.rex", "(‸low", "lowest", map[string][]string{"src/Card.rex": {"low", "lowest"}}},
		{"src/Shop.rex", "‸color\n", "c", map[string][]string{"src/Shop.rex": {"number color", "number c", "match color", "match c"}}},
		{"src/Shop.rex", "C.Red ‸n", "amount", map[string][]string{"src/Shop.rex": {"C.Red n", "C.Red amount", "| Red n", "| Red amount", "            n\n", "            amount\n"}}},
		{"src/Shop.rex", "price = ‸price", "p", map[string][]string{"src/Shop.rex": {"price = price }", "price = p }", "(price ==", "(p =="}}},
	} {
		s := openAll(t, shop, "src/Shop.rex", "src/Card.rex", "src/Host.browser.rex")
		got, problem := s.rename(tt.file, tt.at, tt.name)
		if problem != "" {
			t.Errorf("%s: %s", tt.at, problem)
			continue
		}
		want := map[string]string{}
		for file, pairs := range tt.want {
			want[file] = strings.NewReplacer(pairs...).Replace(shop[file])
		}
		if !maps.Equal(got, want) {
			for file := range want {
				if got[file] != want[file] {
					t.Errorf("%s, %s:\n%s\nwant\n%s", tt.at, file, got[file], want[file])
				}
			}
			t.Errorf("%s changes %v", tt.at, slices.Sorted(maps.Keys(got)))
		}
	}
}

func TestRenameThatIsRefused(t *testing.T) {
	files := maps.Clone(shop)
	files["src/Other.rex"] = "f x =\n    let y = 1\n    in x + y\n\ng x =\n    x + h 1\n\nh n = n\n\nk n = h (f n)\n\nexternal now : () -> Int\n\nmain _ = 0\n"
	for _, tt := range []struct{ file, at, name, want string }{
		{"src/Shop.rex", "‸map newId", "each", "'map' belongs to Std:List"},
		{"src/Shop.rex", "-> ‸Int\nnumber", "Number", "'Int' is a part of the language"},
		{"src/Shop.rex", "import ‸Host", "Page", "a module is called like its file"},
		{"src/Shop.rex", "‸match", "m", "there is no name here"},
		{"src/Shop.rex", "‸min a b", "Min", "'Min' starts with an uppercase letter, and 'min' does not"},
		{"src/Card.rex", "type ‸Card", "card", "'card' starts with a lowercase letter, and 'Card' does not"},
		{"src/Shop.rex", "‸min a b", "when", "'when' is not a name"},
		{"src/Shop.rex", "‸min a b", "a b", "'a b' is not a name"},
		{"src/Shop.rex", "‸min a b", "", "'' is not a name"},
		{"src/Shop.rex", "‸min a b", "_", "'_' is not a name"},
		{"src/Card.rex", "‸limit =", "newId", "src/Card.rex, line 24: duplicate top-level definition 'newId'"},
		{"src/Card.rex", "‸limit =", "size", "src/Page.browser.rex, line 4: 'size' is imported from Card"},
		{"src/Card.rex", "‸title :", "price", "price"},
		{"src/Other.rex", "f ‸x", "y", "src/Other.rex, line 3: 'y' would mean something else there"},
		{"src/Other.rex", "‸h n", "f", "duplicate"},
		{"src/Other.rex", "‸h n", "n", "src/Other.rex, line 10: "},
		{"src/Other.rex", "external ‸now", "today", "'now' is an external"},
		{"src/Other.rex", "‸main", "start", "a program starts with 'main'"},
	} {
		s := openAll(t, files, "src/Shop.rex", "src/Card.rex", "src/Other.rex")
		if changed, problem := s.rename(tt.file, tt.at, tt.name); !strings.Contains(problem, tt.want) || problem == "" {
			t.Errorf("%s to %q: %q (%v)\nwant %q", tt.at, tt.name, problem, slices.Sorted(maps.Keys(changed)), tt.want)
		}
	}
	// All uses are only known if nothing is wrong
	s := openAll(t, files, "src/Shop.rex")
	s.save("src/Wrong.rex", "import Card (limit)\n\nx = 1 + \"a\"\n")
	if _, problem := s.rename("src/Shop.rex", "price ‸limit", "most"); !strings.Contains(problem, "src/Wrong.rex, line 3: ") {
		t.Errorf("a type error in another file: %q", problem)
	}
}

// A project can have modules that only work on one target, also without saying so.
func TestRenameForOneTarget(t *testing.T) {
	files := map[string]string{
		"rex.toml":          "[package]\nname = \"app\"\n",
		"src/Db.native.rex": "export\nrows = 3\n",
		"src/Main.rex":      "import Db (rows)\n\ntwice = rows * 2\n",
	}
	s := openAll(t, files, "src/Main.rex")
	if got, problem := s.rename("src/Main.rex", "= ‸rows", "lines"); len(got) != 2 {
		t.Errorf("%v %s", got, problem)
	}
}

// A file outside of src is a program of its own.
func TestRenameOutsideOfSrc(t *testing.T) {
	s := openAll(t, map[string]string{"a.rex": "x = 1\n\ny = x\n"}, "a.rex")
	if got, problem := s.rename("a.rex", "y = ‸x", "one"); got["a.rex"] != "one = 1\n\ny = one\n" {
		t.Errorf("%q %s", got, problem)
	}
}

// Files in Go and JavaScript can use the names of types and fields, and nobody but their author can change them.
func TestRenameWithCompanion(t *testing.T) {
	files := map[string]string{
		"rex.toml":     "[package]\nname = \"app\"\n",
		"src/Page.rex": "export type Size = { width : Int, high : Int }\n\nexternal size : () -> Size\n\ntwice s = s.width * 2\n",
		"src/Page.mjs": "export function size() { return { width: 1, high: 2 }; }\n",
	}
	s := openAll(t, files, "src/Page.rex")
	params := s.at("src/Page.rex", "s.‸width")
	params["newName"] = "wide"
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 7, "method": "textDocument/rename", "params": params})
	var out strings.Builder
	s.server.serve(strings.NewReader(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)), &out)
	if !strings.Contains(out.String(), "window/showMessage") || !strings.Contains(out.String(), "src/Page.mjs") || !strings.Contains(out.String(), "changes") {
		t.Errorf("%s", out.String())
	}
}

func TestPrepareRename(t *testing.T) {
	s := openAll(t, shop, "src/Shop.rex")
	var got struct {
		Range       diagRange
		Placeholder string
	}
	json.Unmarshal([]byte(s.ask("textDocument/prepareRename", s.at("src/Shop.rex", "C.‸text"))), &got)
	if got.Placeholder != "text" || s.part(s.uri("src/Shop.rex"), got.Range) != "text" {
		t.Errorf("%+v", got)
	}
	if answer := s.ask("textDocument/prepareRename", s.at("src/Shop.rex", "‸map newId")); !strings.Contains(answer, "belongs to Std:List") {
		t.Errorf("%s", answer)
	}
}

// TestRenameEverything gives everything in the examples another name, one after the other. That a name is refused means
// that rex does not know all places where it stands. REX_RENAME has the directories of other projects.
func TestRenameEverything(t *testing.T) {
	var files []string
	for _, dir := range append([]string{"../../examples", "../../examples/user_modules"}, strings.Fields(os.Getenv("REX_RENAME"))...) {
		dir, _ = filepath.Abs(dir)
		if _, err := os.Stat(filepath.Join(dir, "rex.toml")); err != nil {
			found, _ := filepath.Glob(filepath.Join(dir, "*.rex"))
			files = append(files, found...)
			continue
		}
		filepath.WalkDir(filepath.Join(dir, "src"), func(path string, d os.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(path, ".rex") {
				files = append(files, path)
			}
			return nil
		})
	}
	if len(files) < 40 {
		t.Fatalf("only %d files", len(files))
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			s := newServer()
			f := check(uriOf(path), map[string]string{path: string(data)})
			s.files[f.uri] = f
			m := f.module()
			if m == nil {
				t.Skip("it has mistakes on purpose, or is for a program that is not here")
			}
			seen := map[any]bool{}
			for _, n := range f.names(m) {
				if source, _ := m.Source.Locate(int(n.at.Line)); source.Path != path || seen[n.thing()] {
					continue
				}
				seen[n.thing()] = true
				_, where := placeIn(m.Source, n.at)
				if _, no := f.renamable(where.Start); no != "" {
					continue
				}
				at := f.place(f.at(m, where.Start))
				name := "renamed" + strings.ToUpper(at.name[:1]) + at.name[1:]
				if at.name[:1] == strings.ToUpper(at.name[:1]) && at.name[:1] != "_" {
					name = "Renamed" + at.name
				}
				if no, ok := s.rename(f, where.Start, name, io.Discard).(refusal); ok {
					t.Errorf("line %d: %s: %s", at.line, at.name, no)
				}
			}
		})
	}
}
