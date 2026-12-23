package conformance

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/parser"
)

// Every example in the README and the guide compiles, and does what the text says.
//
// A block marked rex is a module. A line that starts an expression can say what comes out, as in
//
//	double 4    -- 8
//
// and then the test compares both. A definition or an expression with "-- Error: ..." does not compile, and the message
// has that text. A line "-- Page.rex" starts another file of the same project. What a block needs and what would only
// distract from it stands above it, in a comment of the page:
//
//	<!-- with
//	import Std:List (map)
//	-->
func TestExamplesInDocs(t *testing.T) {
	for _, file := range []string{"README.md", "docs/guide.md"} {
		data, err := os.ReadFile("../" + file)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		count := 0
		for _, at := range docBlock.FindAllStringSubmatchIndex(text, -1) {
			with, language, code := "", text[at[4]:at[5]], text[at[6]:at[7]]
			if at[2] >= 0 {
				with = text[at[2]:at[3]]
			}
			line := strings.Count(text[:at[4]], "\n") + 1
			if language == "" {
				t.Errorf("%s:%d: this block does not say what it is. Write ```rex, ```text or another language", file, line)
			}
			if language != "rex" {
				continue
			}
			count++
			t.Run(fmt.Sprintf("%s:%d", file, line), func(t *testing.T) {
				t.Parallel()
				checkExample(t, with, code)
			})
		}
		if count == 0 {
			t.Errorf("%s has no examples", file)
		}
	}
}

var (
	docBlock    = regexp.MustCompile("(?ms)(?:^<!-- with\n(.*?)^-->\n)?^```([a-z]*)\n(.*?)^```$")
	fileName    = regexp.MustCompile(`^-- (\w+(?:[./]\w+)*\.rex)$`)
	goesOnWith  = regexp.MustCompile(`^(\s|in\b|and\b|else\b|\|>|[)\]}]|"""|$)`)
	declaration = regexp.MustCompile(`^((import|export|type|trait|impl|test|external|platform)\b|[a-z_]\w* :|[a-z_]\w*( [^=]*)? =\s|let [^=]* = )`)
	commentIn   = regexp.MustCompile(`\s{2,}-- (.*)$`)
)

// piece is a declaration or an expression of an example.
type piece struct {
	code   string
	says   string // the comment at its end
	isExpr bool
}

func piecesOf(code string) []piece {
	var pieces []piece
	inString := false
	for _, line := range strings.SplitAfter(code, "\n") {
		if n := len(pieces); n > 0 && (inString || goesOnWith.MatchString(line)) {
			pieces[n-1].code += line
		} else {
			pieces = append(pieces, piece{code: line})
		}
		inString = inString != (strings.Count(line, `"""`)%2 == 1)
	}
	for i := range pieces {
		p := &pieces[i]
		trimmed := strings.TrimRight(p.code, "\n")
		last := trimmed[strings.LastIndex(trimmed, "\n")+1:]
		if m := commentIn.FindStringSubmatch(last); m != nil {
			p.says = m[1]
			p.code = trimmed[:len(trimmed)-len(m[0])] + "\n"
		}
		p.isExpr = !strings.HasPrefix(p.code, "--") && strings.TrimSpace(p.code) != "" &&
			(!declaration.MatchString(p.code) || strings.HasPrefix(p.code, "let ") && strings.Contains(p.code, " in "))
	}
	return pieces
}

func checkExample(t *testing.T, with, code string) {
	files := map[string]string{"rex.toml": "[package]\nname = \"app\"\n"}
	name := "src/Main.rex"
	files[name] = with
	first := "" // the file that the block starts with, if it says so
	var wrong []piece
	tests := 0
	for _, p := range piecesOf(code) {
		if m := fileName.FindStringSubmatch(strings.TrimRight(p.code, "\n")); m != nil {
			name = "src/" + m[1]
			first = cmp.Or(first, name)
			continue
		}
		indented := "        " + strings.ReplaceAll(strings.TrimRight(p.code, "\n"), "\n", "\n        ")
		message, isWrong := strings.CutPrefix(p.says, "Error: ")
		switch {
		case isWrong && p.isExpr:
			wrong = append(wrong, piece{code: "\nwrong =\n" + indented + "\n", says: message})
		case isWrong:
			wrong = append(wrong, piece{code: p.code, says: message})
		case !p.isExpr:
			files[name] += p.code
		case p.says == "":
			tests++
			files[name] += fmt.Sprintf("test \"%d\" =\n    let _ =\n%s\n\n", tests, indented)
		default:
			if _, err := parser.Parse("value = " + p.says); err != nil {
				t.Errorf("the comment of an expression has to be its value, and this is none: %s", p.says)
				continue
			}
			tests++
			files[name] += fmt.Sprintf("test \"%d\" =\n    let\n        found =\n    %s\n        want = %s\n    in assert (\"${found}\" == \"${want}\")\n\n",
				tests, strings.ReplaceAll(indented, "\n", "\n    "), p.says)
		}
	}
	main := cmp.Or(first, "src/Main.rex")
	if main != "src/Main.rex" {
		delete(files, "src/Main.rex")
	}
	args := []string{"test", main}
	if files[strings.TrimSuffix(main, ".rex")+".browser.rex"] != "" { // then both have to work
		if _, r := command(t, files, args...); r.exit != 0 {
			t.Errorf("%s\n%s%s", files[main], r.stdout, r.stderr)
		}
		args = []string{"test", "--target=browser", main}
	}
	if _, r := command(t, files, args...); r.exit != 0 {
		t.Errorf("%s\n%s%s", files[main], r.stdout, r.stderr)
	}
	for _, p := range wrong {
		more := maps.Clone(files)
		more[main] += p.code
		if _, r := command(t, more, append(args[:len(args)-1:len(args)-1], main)...); r.exit == 0 || !strings.Contains(r.stderr, p.says) {
			t.Errorf("%s\nshould be an error with %q, but got\n%s%s", more[main], p.says, r.stdout, r.stderr)
		}
	}
}
