package typechecker

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
)

// Everything that a message tells somebody to write has to work. paste takes the
// code out of a message and puts it where the message says.
//
// The programs of these tests have what is to be replaced in places that paste
// can find: a match without all arms is the last thing in its file, and what
// needs the name of a module has that name in the line of the error.
func paste(t *testing.T, files map[string]string, err error) map[string]string {
	t.Helper()
	d := diag.Of(err)
	files = maps.Clone(files)
	file := "Main"
	lines := strings.Split(files[file], "\n")
	find := func(pattern string) []string { return regexp.MustCompile(pattern).FindStringSubmatch(d.Msg) }
	replace := func(file, pattern, with string) {
		re := regexp.MustCompile(pattern)
		if !re.MatchString(files[file]) {
			t.Fatalf("%s has nothing like %s", file, pattern)
		}
		done := false
		files[file] = re.ReplaceAllStringFunc(files[file], func(old string) string {
			if done {
				return old
			}
			done = true
			return with
		})
	}
	add := func(code ...string) { // at the top, or at the start of the test
		for _, line := range code {
			if file != "Main" {
				files[file] = line + "\n" + files[file]
			} else if strings.Contains(d.Msg, "start of the test") {
				files["Main"] = strings.Replace(files["Main"], "\" =\n", "\" =\n    "+line+"\n", 1)
			} else {
				files["Main"] = line + "\n" + files["Main"]
			}
		}
	}
	pasted := false
	done := func() { pasted = true }

	if m := find(`Say it in a signature:\n\n    (\w+)( : .*)`); m != nil {
		replace("Main", `(?m)^`+m[1]+` .*= .*$`, m[1]+m[2]+"\n"+regexp.MustCompile(`(?m)^`+m[1]+` .*= .*$`).FindString(files["Main"]))
		done()
	}

	if m := find(`Change the signature to:\n\n    (\w+)( : .*)`); m != nil {
		replace("Main", `(?m)^`+m[1]+` : .*$`, m[1]+m[2])
		done()
	}
	if m := find(`Change its type there(?: in (\S+))? to:\n\n    (\w+)( : .*)`); m != nil {
		if m[1] != "" {
			file = m[1]
		}
		replace(file, `(?m)^    `+m[2]+` : .*$`, "    "+m[2]+m[3])
		done()
	}
	if m := find(`(?s)no arm for\n\n(.*?)\n\n`); m != nil {
		if !strings.Contains(d.Msg, "Add one") {
			m[1] = "_"
		}
		for _, pattern := range strings.Split(m[1], "\n") {
			if pattern = strings.TrimSpace(pattern); pattern != "..." {
				files["Main"] = strings.TrimRight(files["Main"], "\n") + "\n        when " + pattern + " ->\n            todo \"\"\n"
			}
		}
		done()
	}
	if m := find(`Write(?: the impl for the type it stands for)?: (impl .*)`); m != nil {
		replace("Main", `(?m)^impl .* where$`, m[1]+" where")
		done()
	}
	if m := find(`Wrap it in a type of your own:\n\n    (type .*)`); m != nil {
		own := strings.Fields(strings.TrimPrefix(m[1], "type "))
		name := strings.Join(own[:slices.Index(own, "=")], " ")
		if strings.Contains(name, " ") {
			name = "(" + name + ")"
		}
		replace("Main", `(?m)^(impl \S+) .* where$`, "impl Show "+name+" where")
		files["Main"] += "\n" + m[1] + "\n"
		done()
	}
	if m := find(`Write for example: (.*)`); m != nil {
		replace("Main", `(?m)^f : .*$`, "f : "+m[1]+" -> Int")
		done()
	}
	if m := find(`write Type:(\w+), such as ([\w.]+:\w+)`); m != nil {
		lines[d.Line-1] = regexp.MustCompile(`(\w+\.)?\b`+m[1]+`\b`).ReplaceAllLiteralString(lines[d.Line-1], m[2])
		files["Main"] = strings.Join(lines, "\n")
		done()
	}
	if m := find(`import what it needs[^\n]*\n((?:\n    import .*)+)`); m != nil {
		for _, line := range strings.Split(strings.TrimSpace(m[1]), "\n") {
			add(strings.TrimSpace(line))
		}
	}
	if m := find(`(?:write|write at the start of the test|as in|add it to the import): (import \S+ (?:as (\w+)|\(.*?\)))`); m != nil {
		if m[2] != "" { // instead of the import by name, or next to it
			if from := find(`is imported from (\S+) `); from != nil && !strings.Contains(d.Msg, "are not the same") {
				replace("Main", `(?m)^import `+regexp.QuoteMeta(from[1])+` \(.*\)$`, "")
			} else if strings.Contains(d.Msg, "are not the same") {
				replace("Main", `(?m)^import `+regexp.QuoteMeta(strings.Fields(m[1])[1])+` \(.*\)$`, "")
			}
		}
		add(m[1])
		done()
	}
	if m := find(`(?:[Tt]hen write|one of \S+, write) (\w+\.(\w+))`); m != nil {
		now := strings.Split(files["Main"], "\n")
		at := slices.Index(now, lines[d.Line-1])
		if strings.Contains(d.Msg, "is imported from") {
			at = len(now) - 2 // the last line uses it
		}
		now[at] = regexp.MustCompile(`\b`+m[2]+`\b`).ReplaceAllLiteralString(now[at], m[1])
		files["Main"] = strings.Join(now, "\n")
		done()
	}
	if !pasted {
		t.Fatalf("there is no code in: %s", d.Msg)
	}
	return files
}

func TestSuggestionsWork(t *testing.T) {
	library := map[string]string{
		"A":      "export type Model = Model Int\n\nexport type P a = P a\n\nexport type Msg = Click Int | Other\n\nexport\nmodel = Model 1\n\nexport\np = P 1\n\nexport\nmsg = Other\n",
		"B":      "export type Model = Model Int | None\n\nexport\nmodel = None\n\nexport\nsize = 1\n",
		"Tr":     "export trait Sh a where\n    sh : a -> String\n\nexport\nshow2 x = show x\n\nexport\nsh2 x = sh x\n",
		"Deep/A": "export type Deep = Deep | Deeper\n\nexport\ndeep = Deep\n\nexport\nsize = 2\n",
		"Part":   "export Part, One, Three\n\ntype Part = One | Two Int | Three\n",
		"Pr":     "export trait Pretty a where\n    pretty : a -> b -> String\n",
		"De":     "export type Own = Own\n\nimpl Show Own where\n    show _ = \"\"\n\nexport trait Default a where\n    def : a\n\nimpl Default Own where\n    def = Own\n",
		"Both":   "export type Model = Model Int | None\n\nexport\nmodel = None\n",
	}
	const ownShow = "trait Show a where\n    show : a -> Int\n\n"
	for _, tt := range []struct {
		name, code string
		next       string // the next error, or "" if the program is right then
	}{
		// Signatures
		{"a type that only has a name through its module", "import A as A\n\nf : A.Model -> a -> String\nf _ x = show x\n", ""},
		{"and its name is that of another type", "import A as A\nimport B (Model)\n\nf : A.Model -> Model -> a -> String\nf _ _ x = show x\n", ""},
		{"a trait that only has a name through its module", "import Tr as T\n\nf : a -> String\nf x = T.sh x\n", ""},
		{"a trait that is not imported", "import Tr (sh)\n\nf : a -> String\nf x = sh x\n", ""},
		{"a trait that is not imported, used by a function", "import Tr (sh2)\n\nf : a -> b -> String\nf x y = sh2 x ++ show y\n", ""},
		{"a trait whose name means something else", "import Tr (sh2)\n\ntrait Sh a where\n    other : a -> Int\n\nf : a -> String\nf x = sh2 x\n", ""},
		{"and the name of its module too", "import Tr (sh2)\nimport A as Tr\n\ntrait Sh a where\n    other : a -> Int\n\nf : a -> String\nf x = sh2 x\n", ""},
		{"a trait of the Prelude that is hidden", "import Tr (show2)\n\n" + ownShow + "f : Show a => a -> String\nf x = show2 x\n", ""},
		{"a hidden built-in type", "type Int = Foo\n\ntype Bool = Bar\n\nf : int -> Int -> bool -> a -> String\nf _ _ _ x = show x\n", ""},
		{"a hidden Num", "trait Num a where\n    num : a -> a\n\nf : a -> a\nf x = x + x\n", ""},
		{"own types in a list, a tuple and a function", "import A as A\n\nf : ([A.P A.Model], A.Model -> A.Msg) -> a -> String\nf _ x = show x\n", ""},
		{"in a test", "test \"t\" =\n    import Tr (sh)\n    let g x = sh x\n    assert true\n\nf : a -> String\nf x = show x\n", ""},
		// Types that only a test would decide
		{"what an actor gets", "import Std:Process (spawn, send)\n\nsink = spawn \\_ -> ()\n\ntest \"t\" =\n    let _ = send sink \"a\"\n    assert true\n", ""},
		{"what an actor gets, through a function", "import A as A\nimport Std:Process (spawn, send)\n\nsink = spawn \\_ -> ()\n\nput x y = let _ = show x in send sink y\n\ntest \"t\" =\n    let _ = put 1 (A.Click 1)\n    assert true\n", ""},
		// Types of methods
		{"a method of a trait", "trait Pretty a where\n    pretty : a -> b -> String\n\ntype T = T\n\nimpl Pretty T where\n    pretty _ x = show x\n", ""},
		{"a method that needs a hidden trait", "import Tr (show2)\n\n" + ownShow + "trait Pretty a where\n    pretty : a -> b -> String\n\ntype T = T\n\nimpl Pretty T where\n    pretty _ x = show2 x\n", ""},
		{"a method that needs a trait which is not imported", "import Tr (sh2)\n\ntrait Pretty a where\n    pretty : b -> a -> String\n\nimpl Pretty (Maybe2 b) where\n    pretty x _ = sh2 x\n\ntype Maybe2 a = No | Yes a\n", ""},
		{"a method that already needs something", "trait Pretty a where\n    pretty : Pretty b => a -> b -> String\n\ntype T = T\n\nimpl Pretty Int where\n    pretty _ _ = \"i\"\n\nimpl Pretty T where\n    pretty _ x = pretty x 1 ++ show x\n", ""},
		{"a method of a trait in another module", "import Pr (Pretty)\nimport Tr (sh2)\n\ntype T = T\n\nimpl Pretty T where\n    pretty _ x = sh2 x\n", ""},
		// Patterns
		{"a constructor of the standard library", "import Std:Maybe (Maybe, Just)\n\nf : Maybe Int -> Int\nf m =\n    match m\n        when Just n ->\n            n\n", ""},
		{"a constructor through the name of its module", "import A as A\n\nf m =\n    match m\n        when A.Click _ ->\n            1\n", ""},
		{"a constructor that is not imported", "import A (Click)\n\nf m =\n    match m\n        when Click _ ->\n            1\n", ""},
		{"a constructor whose name means something else", "import A (Click)\n\ntype Own = Other\n\nf m =\n    match m\n        when Click _ ->\n            1\n", ""},
		{"constructors inside of others", "import Std:Maybe as M\nimport A as X\nimport B (None)\n\nf x =\n    match x\n        when (M.Just (X.Click 1), None) ->\n            1\n", "(M.Just (X.Click 2), _)"},
		{"two modules with one last name", "import Deep.A (Deep)\nimport A (Click)\n\ntype T = Deeper | Other\n\nf x =\n    match x\n        when (Deep, Click _) ->\n            1\n", ""},
		{"the same name from two modules", "import Both (Model)\nimport B as B\n\nf : Model -> B.Model -> Int\nf a b =\n    match (a, b)\n        when (_, B.Model _) ->\n            1\n        when (Model _, _) ->\n            2\n", ""},
		{"records, lists and literals", "import Std:Maybe (Maybe, Just)\n\ntype R = { a : Maybe Int, b : [String] }\n\nf r =\n    match r\n        when R { a = Just 1, b = [\"x\"] } ->\n            1\n", "R { a = Just 2 }"},
		{"a constructor in a test", "test \"t\" =\n    import A (msg, Click)\n    match msg\n        when Click _ ->\n            1\n", ""},
		{"a constructor that cannot be imported", "import Part (Part, One)\n\nf p =\n    match p\n        when One ->\n            1\n", ""},
		{"one that can and one that cannot be imported", "import Part (Part, One, Three)\nimport A (Click)\n\nf p =\n    match p\n        when (One, Click _) ->\n            1\n", ""},
		{"two new names for modules, and one is taken", "import A (Click)\nimport Deep.A (Deep)\nimport Tr as A2\n\ntype T = Deeper | Other\n\nf x =\n    match x\n        when (Deep, Click _) ->\n            1\n", ""},
		{"three of them in a test", "import Tr as A\nimport Tr as A3\n\ntype T = Deeper | Other\n\ntest \"t\" =\n    import A (Click, msg)\n    import Deep.A (Deep, deep)\n    match (deep, msg)\n        when (Deep, Click _) ->\n            1\n", ""},
		// Impls
		{"an impl for certain arguments", "import A as A\n\ntrait Size a where\n    size : a -> Int\n\nimpl Size (A.P Int) where\n    size _ = 1\n", ""},
		{"an impl for lists of something", "trait Size a where\n    size : a -> Int\n\nimpl Size [Int] where\n    size _ = 1\n", ""},
		{"an impl for an alias", "import Std:Maybe (Maybe)\n\ntype alias Name a = Maybe a\n\ntrait Size a where\n    size : a -> Int\n\nimpl Size (Name a) where\n    size _ = 1\n", ""},
		{"an impl for an external type", "import Std:Process (Pid)\n\ntype MyPid = MyPid\n\nimpl Show (Pid a) where\n    show _ = \"pid\"\n", ""},
		{"an impl for an external type of a module with a name", "import Std:Process as P\n\nimpl Show (P.Pid a) where\n    show _ = \"pid\"\n", ""},
		// Other code
		{"too few arguments", "import Std:Map as M\n\nf : M.Map -> Int\nf _ = 1\n", ""},
		{"a method that only returns the type", "trait Default a where\n    def : a\n\nimpl Default Int where\n    def = 0\n\nx = show def\n", ""},
		{"and it is a hidden type", "type Int = Foo\n\ntrait Default a where\n    def : a\n\nimpl Default int where\n    def = 0\n\nx = show def\n", ""},
		{"and it has a name through its module", "import Std:Prelude as P\n\ntype Int = Foo\n\ntrait Default a where\n    def : a\n\nimpl Default int where\n    def = 0\n\nx = show def\n", ""},
		{"and the method takes other arguments", "trait Parse a where\n    parse : String -> a\n\nimpl Parse Int where\n    parse _ = 0\n\nx =\n    parse \"1\" |> show\n", ""},
		{"a method that only returns the type, in a test", "test \"t\" =\n    import De (def)\n    assert show def == \"\"\n", ""},
		{"in a test that imports the type", "type Int2 = Int2\n\ntest \"t\" =\n    import De as D\n    assert show D.def == \"\"\n", ""},
		// Names
		{"a name that is not imported", "import A (model)\n\nf : Model -> Int\nf _ = 1\n", ""},
		{"a name of a module with a name", "import A as X\n\nf : Model -> Int\nf _ = 1\n", ""},
		{"a name of a module that is not imported", "f : Maybe Int -> Int\nf _ = 1\n", ""},
		{"a type with the name of an own constructor", "import B (size)\n\ntype T = Model\n\nf : Model -> Int\nf _ = 1\n", ""},
		{"an import and a definition", "import B (size)\nimport A as B2\n\nsize = 3\n\nx = size\n", ""},
		{"an import and a definition, and the name is taken", "import B (size)\nimport A as B\n\nsize = 3\n\nx = size\n", ""},
		{"two imports", "import B (size)\nimport Deep.A (size)\nimport A as A\n\nx = size\n", ""},
		{"a name in a test", "test \"t\" =\n    let x = Just 1\n    assert true\n", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := maps.Clone(library)
			files["Main"] = tt.code
			_, err := checkWith(library, tt.code)
			if err == nil {
				t.Fatal("there is no error")
			}
			fixed := paste(t, files, err)
			_, next := checkWith(fixed, fixed["Main"])
			if tt.next == "" && next != nil || tt.next != "" && (next == nil || !strings.Contains(next.Error(), tt.next)) {
				t.Errorf("%v\n\nThis does not work:\n%s\n%v", err, fixed["Main"], next)
			}
		})
	}
}

// If no code would work, the message says so.
func TestNoSuggestionWorks(t *testing.T) {
	library := map[string]string{
		"Private": "trait Hidden a where\n    hid : a -> String\n\nexport\nhid2 x = hid x\n",
		"Pr":      "export trait Pretty a where\n    pretty : a -> b -> String\n",
	}
	for code, want := range map[string]string{
		"import Private (hid2)\n\nf : a -> String\nf x = hid2 x\n": "there is no way to import Hidden here. Leave the signature out",
		// Pr cannot import Main, which imports it
		"import Pr (Pretty)\n\nexport trait Own a where\n    own : a -> String\n\ntype T = T\n\nimpl Pretty T where\n    pretty _ x = own x\n": "there is no way to import Own there. The method has to work without that",
	} {
		if _, err := checkWith(library, code); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "\n\n") {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}
