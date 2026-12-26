package lsp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// ask sends a request and returns what is in the "result" of the answer.
func (s *session) ask(method string, params map[string]any) string {
	s.t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 7, "method": method, "params": params})
	var out strings.Builder
	s.server.serve(strings.NewReader(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)), &out)
	_, answer, _ := strings.Cut(out.String(), "\r\n\r\n")
	var message struct {
		ID     int
		Result json.RawMessage
		Error  json.RawMessage
	}
	if err := json.Unmarshal([]byte(answer), &message); err != nil || message.ID != 7 {
		s.t.Fatalf("%s: %q (%v)", method, answer, err)
	}
	if message.Error != nil {
		return "error " + string(message.Error)
	}
	return string(message.Result)
}

func (s *session) uri(file string) string {
	return "file://" + filepath.ToSlash(filepath.Join(s.dir, file))
}

// at returns the parameters of a request about a place in an open file. Where that is, a piece of the file says, in
// which ‸ is in front of a character.
func (s *session) at(file, piece string) map[string]any {
	s.t.Helper()
	text := s.server.docs[s.uri(file)]
	before, after, ok := strings.Cut(piece, "‸")
	i := strings.Index(text, before+after)
	if !ok || i < 0 {
		s.t.Fatalf("%s does not have %q", file, piece)
	}
	upTo := text[:i+len(before)]
	line := upTo[strings.LastIndex(upTo, "\n")+1:]
	return map[string]any{
		"textDocument": map[string]any{"uri": s.uri(file)},
		"position":     map[string]any{"line": strings.Count(upTo, "\n"), "character": len(utf16.Encode([]rune(line)))},
	}
}

// part returns the text of a range in a file.
func (s *session) part(uri string, r diagRange) string {
	text, open := s.server.docs[uri]
	if !open {
		data, err := os.ReadFile(strings.TrimPrefix(uri, "file://"))
		if err != nil {
			s.t.Fatal(err)
		}
		text = string(data)
	}
	lines := strings.Split(text, "\n")
	line := utf16.Encode([]rune(lines[r.Start.Line]))
	end := min(r.End.Character, len(line))
	if r.End.Line > r.Start.Line {
		end = len(line)
	}
	return string(utf16.Decode(line[r.Start.Character:end]))
}

const main = `import Std:List (map, foldl)
import Std:Maybe as M
import Lib (Card, size)

-- | A shape with its measures.
-- They are in meters.
type Shape
    = Circle Float
    | Rect Float Float

type Model = { count : Int, card : Card, shape : Shape }

trait Area a where
    -- | How large it is
    area : a -> Float

impl Area Shape where
    area shape =
        match shape
            when Circle radius ->
                3.14 * radius * radius
            when Rect w h ->
                w * h

-- | Adds what the numbers
-- have in them.
export
total : List Int -> Int
total xs =
    foldl (\acc x -> acc + x) 0 xs

first list =
    match list
        when [] ->
            M.Nothing
        when [one|_] ->
            M.Just one

external ticks : () -> Int

update : Model -> Model
update model =
    let
        next = model.count + size
        same y = y
    in { model | count = same next, card.title = "é🎈" ++ model.card.title }

rename card =
    match card
        when Card { title = t } ->
            let
                half : Float -> Float
                half n = n / 2.0
            in (Card { title = "new" ++ t }, half 1.0)
`

func open(t *testing.T, text string) *session {
	s := newSession(t, map[string]string{
		"rex.toml":    "[package]\nname = \"app\"\n",
		"src/Lib.rex": "-- | How many there are.\nexport\nsize = 3\n\nexport type Card = { title : String }\n",
	})
	s.server.cache = t.TempDir()
	s.save("src/Main.rex", text)
	s.send("didOpen", "src/Main.rex", text)
	return s
}

func TestHover(t *testing.T) {
	s := open(t, main)
	for _, tt := range []struct{ at, marks, want string }{
		{"count + ‸size", "size", "```rex\nsize : Int\n```\nHow many there are.\n\nFrom `Lib`"},
		{"count + siz‸e", "size", "```rex\nsize : Int\n```\nHow many there are.\n\nFrom `Lib`"},
		{"t‸otal xs", "total", "```rex\ntotal : [Int] -> Int\n```\nAdds what the numbers\nhave in them."},
		{"\\acc ‸x", "x", "```rex\nx : Int\n```"},
		{"fo‸ldl (", "foldl", "```rex\nfoldl : (b -> a -> b) -> b -> [a] -> b\n```\n..."},
		{"(map, ‸foldl", "foldl", "```rex\nfoldl : (b -> a -> b) -> b -> [a] -> b\n```\n..."},
		{"‸first list", "first", "```rex\nfirst : [a] -> M.Maybe a\n```"},
		{"when [‸one", "one", "```rex\none : a\n```"},
		{"M.Ju‸st", "M.Just", "```rex\nM.Just : a -> M.Maybe a\n```\n..."},
		{"when ‸Circle", "Circle", "```rex\nCircle : Float -> Shape\n```\nA shape with its measures.\nThey are in meters."},
		{"Rect w ‸h", "h", "```rex\nh : Float\n```"},
		{"shape : ‸Shape", "Shape", "```rex\ntype Shape\n    = Circle Float\n    | Rect Float Float\n```\nA shape with its measures.\nThey are in meters."},
		{"model.‸count", "count", "```rex\ncount : Int\n```"},
		{"‸model.count", "model", "```rex\nmodel : Model\n```"},
		{"model.‸card.title", "card", "```rex\ncard : Card\n```"},
		{"model.card.‸title", "title", "```rex\ntitle : String\n```"},
		{"{ ‸count : Int", "count", "```rex\ncount : Int\n```"},
		{"‸total : List", "total", "```rex\ntotal : [Int] -> Int\n```\nAdds what the numbers\nhave in them."},
		{"‸half : Float", "half", "```rex\nhalf : Float -> Float\n```"},
		{"Card { ‸title = \"new", "title", "```rex\ntitle : String\n```"},
		{"Card { ‸title = t", "title", "```rex\ntitle : String\n```"},
		{"| ‸count = same", "count", "```rex\ncount : Int\n```"},
		{"‸card.title = ", "card", "```rex\ncard : Card\n```"},
		{"card.‸title = ", "title", "```rex\ntitle : String\n```"},
		{"‸same y", "same", "```rex\nsame : a -> a\n```"},
		{"impl ‸Area", "Area", "```rex\ntrait Area a where\n    -- | How large it is\n    area : a -> Float\n```"},
		{"    ‸area shape", "area", "```rex\narea : Area a => a -> Float\n```\nHow large it is"},
		{"    ‸area : a", "area", "```rex\narea : Area a => a -> Float\n```\nHow large it is"},
		{"external ‸ticks", "ticks", "```rex\nticks : () -> Int\n```"},
		{"type ‸Model", "Model", "```rex\ntype Model = { count : Int, card : Card, shape : Shape }\n```"},
		{"import ‸Lib", "Lib", "```rex\nimport Lib\n```"},
		{"3.‸14", "", ""},
		{"‸let", "", ""},
	} {
		answer := s.ask("textDocument/hover", s.at("src/Main.rex", tt.at))
		if tt.want == "" {
			if answer != "null" {
				t.Errorf("%s: %s", tt.at, answer)
			}
			continue
		}
		var hover struct {
			Contents struct{ Kind, Value string }
			Range    diagRange
		}
		json.Unmarshal([]byte(answer), &hover)
		got := hover.Contents.Value
		if start, ok := strings.CutSuffix(tt.want, "..."); ok && strings.HasPrefix(got, start) && len(got) > len(start) {
			got = tt.want
		}
		if got != tt.want {
			t.Errorf("%s:\n%s\nwant\n%s", tt.at, got, tt.want)
		} else if marked := s.part(s.uri("src/Main.rex"), hover.Range); marked != tt.marks {
			t.Errorf("%s marks %q", tt.at, marked)
		}
	}
}

func TestDefinition(t *testing.T) {
	s := open(t, main)
	for at, want := range map[string]string{
		"count + ‸size":      "src/Lib.rex:3 size",
		"card : ‸Card":       "src/Lib.rex:5 Card",
		"(Card, ‸size":       "src/Lib.rex:3 size",
		"import ‸Lib":        "src/Lib.rex:1 ",
		"acc + ‸x":           "src/Main.rex:30 x",
		"when Rec‸t":         "src/Main.rex:9 Rect",
		"impl Area ‸Shape":   "src/Main.rex:7 Shape",
		"impl ‸Area":         "src/Main.rex:13 Area",
		"    ‸area shape":    "src/Main.rex:15 area",
		"in { ‸model":        "src/Main.rex:42 model",
		"same ‸next":         "src/Main.rex:44 next",
		"‸next = ":           "src/Main.rex:44 next",
		"update : ‸Model ->": "src/Main.rex:11 Model",
		"fold‸l (":           "List.rex:... foldl",
		"M.‸Nothing":         "Maybe.rex:... Nothing",
		"count : ‸Int":       "",
		"model.‸count":       "src/Main.rex:11 count",
		"model.card.‸title":  "src/Lib.rex:5 title",
		"{ ‸title = t":       "src/Lib.rex:5 title",
		"‸total : List":      "src/Main.rex:29 total",
		"‸let":               "",
	} {
		answer := s.ask("textDocument/definition", s.at("src/Main.rex", at))
		if want == "" {
			if answer != "null" {
				t.Errorf("%s: %s", at, answer)
			}
			continue
		}
		var to struct {
			URI   string
			Range diagRange
		}
		json.Unmarshal([]byte(answer), &to)
		if to.URI == "" {
			t.Errorf("%s: %s", at, answer)
			continue
		}
		file := strings.TrimPrefix(strings.TrimPrefix(to.URI, s.uri("")), "/")
		line := fmt.Sprint(to.Range.Start.Line + 1)
		if strings.Contains(want, "...") {
			file, line = filepath.Base(to.URI), "..."
		}
		text := s.part(to.URI, to.Range)
		if want == "src/Lib.rex:1 " {
			text = ""
		}
		if got := fmt.Sprintf("%s:%s %s", file, line, text); got != want {
			t.Errorf("%s: %s, want %s", at, got, want)
		}
	}
}

// What is right in a file with mistakes is still known.
func TestHoverWithMistakes(t *testing.T) {
	s := open(t, "import Lib (size)\n\nf : Int -> Int\nf n = n + size\n\ng xs = not 1\n\nh a = f a\n")
	for at, want := range map[string]string{"n + ‸size": "size : Int", "h ‸a": "a : Int", "= ‸f a": "f : Int -> Int", "g ‸xs": "xs : a"} {
		if answer := s.ask("textDocument/hover", s.at("src/Main.rex", at)); !strings.Contains(answer, "rex\\n"+strings.ReplaceAll(want, ">", "\\u003e")+"\\n") {
			t.Errorf("a type error: %s: %s", at, answer)
		}
	}
	s.send("didChange", "src/Main.rex", "type A = { x : Int, y : xtring }\n\nf a = a.x + 1\n")
	if answer := s.ask("textDocument/hover", s.at("src/Main.rex", "‸f a")); answer != "null" {
		t.Errorf("a type with a mistake: %s", answer)
	}
	text := "import Lib (size)\n\nf n = n + size\n\ng = nothing\n"
	s.send("didChange", "src/Main.rex", text)
	if answer := s.ask("textDocument/definition", s.at("src/Main.rex", "n + ‸size")); !strings.Contains(answer, "Lib.rex") {
		t.Errorf("a name error: %s", answer)
	}
	s.send("didChange", "src/Main.rex", "f n = \n")
	if answer := s.ask("textDocument/hover", s.at("src/Main.rex", "f ‸n")); answer != "null" {
		t.Errorf("a parse error: %s", answer)
	}
}

func TestHighlight(t *testing.T) {
	s := open(t, "import Lib as L\n\nf n = n + L.size\n\ng n = L.size + f n\n")
	for at, want := range map[string][]string{
		"f ‸n = n": {"3:3", "3:7"}, "L.‸size + f": {"3:11", "5:7"}, "+ ‸f n": {"3:1", "5:16"}, "f n ‸= n": nil,
	} {
		var found []struct{ Range diagRange }
		json.Unmarshal([]byte(s.ask("textDocument/documentHighlight", s.at("src/Main.rex", at))), &found)
		var got []string
		for _, f := range found {
			got = append(got, fmt.Sprintf("%d:%d", f.Range.Start.Line+1, f.Range.Start.Character+1))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", at, got, want)
		}
	}
}

// A variable of alternatives stands in each of them, and the first place defines it.
func TestAlternatives(t *testing.T) {
	s := open(t, "type A = B Int | C Int\n\nf a =\n    match a\n        when B n\n            | C n ->\n            n\n")
	for _, at := range []string{"when B ‸n", "| C ‸n", "->\n            ‸n"} {
		var found []struct{ Range diagRange }
		json.Unmarshal([]byte(s.ask("textDocument/documentHighlight", s.at("src/Main.rex", at))), &found)
		var got []string
		for _, f := range found {
			got = append(got, fmt.Sprintf("%d:%d", f.Range.Start.Line+1, f.Range.Start.Character+1))
		}
		if want := []string{"5:16", "6:17", "7:13"}; !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", at, got, want)
		}
		if answer := s.ask("textDocument/definition", s.at("src/Main.rex", at)); !strings.Contains(answer, `"start":{"character":15,"line":4}`) && !strings.Contains(answer, `"start":{"line":4,"character":15}`) {
			t.Errorf("%s is defined at %s", at, answer)
		}
		if answer := s.ask("textDocument/hover", s.at("src/Main.rex", at)); !strings.Contains(answer, "n : Int") {
			t.Errorf("%s: %s", at, answer)
		}
	}
}

func TestHighlightFields(t *testing.T) {
	s := open(t, "type A = { x : Int }\ntype B = { x : Int, y : Int }\n\nf : A -> B -> Int\nf a b = a.x + b.x\n\ng b = { b | x = 1, y = b.x }\n")
	var found []struct{ Range diagRange }
	json.Unmarshal([]byte(s.ask("textDocument/documentHighlight", s.at("src/Main.rex", "+ b.‸x"))), &found)
	var got []string
	for _, f := range found {
		got = append(got, fmt.Sprintf("%d:%d-%d", f.Range.Start.Line+1, f.Range.Start.Character+1, f.Range.End.Character+1))
	}
	if want := "[2:12-13 5:17-18 7:13-14 7:26-27]"; fmt.Sprint(got) != want {
		t.Errorf("%v, want %s", got, want)
	}
}

// A module can consist of two files. Lines count through both of them inside of the compiler.
func TestTwoFiles(t *testing.T) {
	s := newSession(t, map[string]string{
		"rex.toml":            "[package]\nname = \"app\"\n",
		"src/Page.rex":        "-- | How wide\nexport\nwidth = 3\n\nexport platform area : Int -> Int\n",
		"src/Page.native.rex": "area n = n * width\n\nother = area 2\n",
	})
	s.send("didOpen", "src/Page.native.rex", "area n = n * width\n\nother = area 2\n")
	if answer := s.ask("textDocument/hover", s.at("src/Page.native.rex", "n * ‸width")); !strings.Contains(answer, "width : Int") || !strings.Contains(answer, "How wide") || !strings.Contains(answer, `"line":0,"character":13`) {
		t.Errorf("hover: %s", answer)
	}
	if answer := s.ask("textDocument/definition", s.at("src/Page.native.rex", "n * ‸width")); !strings.Contains(answer, "Page.rex") || !strings.Contains(answer, `"line":2,"character":0`) {
		t.Errorf("definition: %s", answer)
	}
	if answer := s.ask("textDocument/definition", s.at("src/Page.native.rex", "= ‸area")); !strings.Contains(answer, "Page.native.rex") || !strings.Contains(answer, `"line":0,"character":0`) {
		t.Errorf("definition in the same file: %s", answer)
	}
	if answer := s.ask("textDocument/documentSymbol", s.at("src/Page.native.rex", "= ‸area")); strings.Contains(answer, "width") || !strings.Contains(answer, "other") {
		t.Errorf("outline: %s", answer)
	}
}

func TestOutline(t *testing.T) {
	s := open(t, main+"\ntest \"adds\" =\n    assert total [1] == 1\n")
	outline := func() string {
		type item struct {
			Name           string
			Kind           int
			Range          diagRange
			SelectionRange diagRange
			Children       []item
		}
		var items []item
		json.Unmarshal([]byte(s.ask("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": s.uri("src/Main.rex")}})), &items)
		var all []string
		var add func(items []item)
		add = func(items []item) {
			for _, i := range items {
				all = append(all, fmt.Sprintf("%s %d:%d-%d", i.Name, i.Kind, i.Range.Start.Line+1, i.Range.End.Line+1))
				if marked := s.part(s.uri("src/Main.rex"), i.SelectionRange); marked != i.Name && !strings.Contains(i.Name, " ") {
					t.Errorf("%s marks %q", i.Name, marked)
				}
				add(i.Children)
			}
		}
		add(items)
		return strings.Join(all, ", ")
	}
	want := "Shape 10:7-9, Circle 22:8-8, Rect 22:9-9, Model 23:11-11, Area 11:13-15, area 6:15-15, impl Area Shape 5:17-23, total 12:29-30, first 12:32-37, " +
		"ticks 12:39-39, update 12:42-46, rename 12:48-54, test \"adds\" 12:56-57"
	if got := outline(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	s.send("didChange", "src/Main.rex", main+"\nx = (")
	if got := outline(); got != want {
		t.Errorf("with a parse error: %s", got)
	}
}

func TestCompletion(t *testing.T) {
	const text = "import Lib as L\nimport Lib (Card)\nimport Std:List (map)\n\ntype Model = { card : Card, count : Int }\n\nupdate : Int -> Model -> Model\nupdate amount model =\n    let twice = amount * 2\n    in { model | count = amount }\n\nother hidden = hidden\n"
	s := open(t, text)
	complete := func(piece, typed string) []string {
		t.Helper()
		before, after, _ := strings.Cut(piece, "‸")
		s.send("didChange", "src/Main.rex", strings.Replace(text, before+after, before+typed+after, 1))
		var list []struct{ Label, Detail string }
		json.Unmarshal([]byte(s.ask("textDocument/completion", s.at("src/Main.rex", before+typed+"‸"+after))), &list)
		var labels []string
		for _, i := range list {
			labels = append(labels, i.Label+" : "+i.Detail)
		}
		return labels
	}
	for _, tt := range []struct {
		piece, typed string
		all          bool // want is everything
		want, not    []string
	}{
		{"count = ‸amount", "L.", true, []string{"Card : { title : String }", "size : Int"}, nil},
		{"count = ‸amount", "L.si", true, []string{"Card : { title : String }", "size : Int"}, nil},
		{"count = ‸amount", "model.", true, []string{"card : Card", "count : Int"}, nil},
		{"count = ‸amount", "model.card.", true, []string{"title : String"}, nil},
		{"count = ‸amount", "am", false,
			[]string{"amount : Int", "model : Model", "twice : Int", "update : Int -> Model -> Model", "map : (a -> b) -> [a] -> [b]", "not : Bool -> Bool", "Model : { card : Card, count : Int }", "L : Lib"},
			[]string{"hidden"}},
		{"= ‸hidden", "hid", false, []string{"hidden : a"}, []string{"amount", "twice"}},
		{"count = ‸amount", "nothing.", true, nil, nil},
	} {
		got := complete(tt.piece, tt.typed)
		if tt.all && !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q", tt.typed, got)
		}
		for _, want := range tt.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s: no %q in %q", tt.typed, want, got)
			}
		}
		for _, not := range tt.not {
			if slices.ContainsFunc(got, func(i string) bool { return strings.HasPrefix(i, not+" ") }) {
				t.Errorf("%s: offers %s", tt.typed, not)
			}
		}
	}
}

func TestFormatting(t *testing.T) {
	s := open(t, "x = 1   \n\n\n\n\ny = \"🎈\"")
	var edits []struct {
		Range   diagRange
		NewText string
	}
	params := map[string]any{"textDocument": map[string]any{"uri": s.uri("src/Main.rex")}}
	json.Unmarshal([]byte(s.ask("textDocument/formatting", params)), &edits)
	if len(edits) != 1 || edits[0].NewText != "x = 1\n\n\ny = \"🎈\"\n" || edits[0].Range != (diagRange{End: diagPos{5, 8}}) {
		t.Errorf("%+v", edits)
	}
	s.send("didChange", "src/Main.rex", "x = 1\n")
	if answer := s.ask("textDocument/formatting", params); answer != "[]" {
		t.Errorf("nothing to change: %s", answer)
	}
}

func TestProtocol(t *testing.T) {
	s := open(t, "x = 1\n")
	if answer := s.ask("shutdown", nil); answer != "null" {
		t.Errorf("shutdown: %s", answer)
	}
	if answer := s.ask("textDocument/somethingNew", nil); !strings.HasPrefix(answer, "error ") || !strings.Contains(answer, "-32601") {
		t.Errorf("a request that is not known: %s", answer)
	}
	// A mistake in this program is no reason to leave the editor alone
	s.server.files["file:///wrong.rex"] = &file{good: &file{}}
	if answer := s.ask("textDocument/completion", map[string]any{"textDocument": map[string]any{"uri": "file:///wrong.rex"}}); !strings.Contains(answer, "-32603") {
		t.Errorf("a request that fails: %s", answer)
	}
	if answer := s.ask("textDocument/hover", map[string]any{"textDocument": map[string]any{"uri": "file:///not/open.rex"}, "position": map[string]any{"line": 5, "character": 5}}); answer != "null" {
		t.Errorf("a file that is not open: %s", answer)
	}
	var started struct{ Capabilities map[string]any }
	json.Unmarshal([]byte(s.ask("initialize", nil)), &started)
	for _, name := range []string{"hoverProvider", "definitionProvider", "documentSymbolProvider", "documentHighlightProvider", "documentFormattingProvider", "completionProvider"} {
		if started.Capabilities[name] == nil {
			t.Errorf("no %s", name)
		}
	}
}
