package formatter

import (
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/lexer"
	"github.com/maggisk/rexlang/internal/parser"
)

// check formats a file and looks at everything that has to be true of the result, whatever the file is.
func check(t *testing.T, name, code string) string {
	t.Helper()
	before, err := parser.Parse(code)
	if err != nil {
		t.Fatalf("%s: %v in\n%s", name, err, code)
	}
	formatted, kept, err := formatFile(code)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return code
	}
	for _, k := range kept {
		t.Errorf("%s: this stayed as it was: %s\n%s", name, k.why, k.code)
	}
	if after, err := parser.Parse(formatted); err != nil || !same(before, after) {
		t.Errorf("%s: another program (%v)\n%s", name, err, formatted)
	}
	if again, _, err := formatFile(formatted); again != formatted {
		t.Errorf("%s: changes again (%v)\n%s", name, err, lineOfChange(formatted, again))
	}
	return formatted
}

func lineOfChange(a, b string) string {
	from, to := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range from {
		if i >= len(to) || from[i] != to[i] {
			return strings.Join(from[max(i-4, 0):min(i+6, len(from))], "\n") + "\n--- and then\n" + strings.Join(to[max(min(i, len(to))-4, 0):min(i+6, len(to))], "\n")
		}
	}
	return ""
}

func TestExamplesOfTheSpec(t *testing.T) {
	spec, err := os.ReadFile("../../docs/formatter-spec.md")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, block := range regexp.MustCompile("(?s)```rex\n-- before\n(.*?)\n-- after\n(.*?)```").FindAllStringSubmatch(string(spec), -1) {
		n++
		if got := check(t, "the spec", block[1]); got != block[2] {
			t.Errorf("got:\n%s\nwant:\n%s", got, block[2])
		}
	}
	if n < 12 {
		t.Errorf("only %d examples", n)
	}
}

// What is as it should be does not change.
func TestLayoutThatStays(t *testing.T) {
	data, err := os.ReadFile("testdata/stays.rex")
	if err != nil {
		t.Fatal(err)
	}
	if got := check(t, "stays.rex", string(data)); got != string(data) {
		t.Errorf("%s", lineOfChange(string(data), got))
	}
}

func TestLayout(t *testing.T) {
	data, err := os.ReadFile("testdata/changes.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range strings.Split(string(data), "\n========\n") {
		code, want, ok := strings.Cut(example, "\n--------\n")
		if !ok {
			t.Fatalf("no result in\n%s", example)
		}
		if got := check(t, "changes.txt", code); strings.TrimSpace(got) != strings.TrimSpace(want) {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}

// rexFiles returns the files of the repository, and of the directories in REX_FORMAT.
func rexFiles(t *testing.T) map[string]string {
	files := map[string]string{}
	for _, dir := range append([]string{"../stdlib/rexfiles", "../../examples", "../../conformance/cases"}, strings.Fields(os.Getenv("REX_FORMAT"))...) {
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				t.Fatal(err)
			}
			if d.IsDir() && path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if filepath.Ext(path) == ".rex" {
				data, _ := os.ReadFile(path)
				code := strings.TrimPrefix(string(data), "\ufeff")
				if _, err := parser.Parse(code); err == nil {
					files[path] = code
				}
			}
			return nil
		})
	}
	if len(files) < 400 {
		t.Fatalf("only %d files", len(files))
	}
	return files
}

func TestAllFiles(t *testing.T) {
	for path, code := range rexFiles(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			formatted := check(t, path, code)
			for _, other := range []string{strings.ReplaceAll(code, "\n    ", "\n\t"), strings.ReplaceAll(code, "\n", "\r\n")} {
				before, _ := read(code)
				if after, err := read(other); err != nil || !slices.Equal(before.texts, after.texts) {
					continue // a tab in a string
				}
				if got := check(t, path+" in another form", other); got != formatted && !strings.Contains(code, "\t") {
					t.Errorf("%s: tabs or line breaks make a difference\n%s", path, lineOfChange(formatted, got))
				}
			}
			for i, line := range strings.Split(formatted, "\n") {
				if code, _, _ := strings.Cut(line, " -- "); utf8.RuneCountInString(code) > 100 && !strings.Contains(line, `"`) && !strings.HasPrefix(strings.TrimSpace(line), "--") {
					t.Logf("%s:%d is long: %s", path, i+1, line)
				}
			}
		})
	}
}

// Line breaks and comments at random places, where the program stays the same, do not lead to something else.
func TestRandomLineBreaks(t *testing.T) {
	for path, code := range rexFiles(t) {
		if len(code) > 40_000 {
			continue
		}
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(int64(len(code))))
			for range 3 {
				check(t, path, disturb(r, code))
			}
		})
	}
}

// disturb adds a line break, a comment or spaces between some tokens of a file. What would change the program stays.
func disturb(r *rand.Rand, code string) string {
	before, _ := parser.Parse(code)
	tokens, _ := lexer.Tokenize(code)
	lines := strings.Split(code, "\n")
	changes := 0
	// From the end on, so that the places of the others stay
	for i := len(tokens) - 2; i > 0; i-- {
		if r.Intn(60) > 0 && changes < 25 || changes >= 25 {
			continue
		}
		at := tokens[i].At
		line := []rune(lines[at.Line-1])
		head, tail := string(line[:at.Col-1]), string(line[at.Col-1:])
		if strings.TrimSpace(head) == "" {
			continue
		}
		indent := strings.Repeat(" ", len(head)-len(strings.TrimLeft(head, " "))+4+r.Intn(3))
		var text string
		switch r.Intn(5) {
		case 0:
			text = fmt.Sprintf("%s-- c%d\n%s%s", head, i, indent, tail)
		case 1:
			text = fmt.Sprintf("%s\n%s-- c%d\n%s%s", strings.TrimRight(head, " "), indent, i, indent, tail)
		default:
			text = strings.TrimRight(head, " ") + "\n" + indent + tail
		}
		old := lines[at.Line-1]
		lines[at.Line-1] = text
		if after, err := parser.Parse(strings.Join(lines, "\n")); err != nil || !same(before, after) {
			lines[at.Line-1] = old
		} else {
			changes++
		}
	}
	return strings.Join(lines, "\n")
}

// If the printer has a mistake, a declaration stays as it was, with its comments, and the others get their layout.
func TestDeclarationThatStays(t *testing.T) {
	defer func() { declare = (*printer).declaration }()
	mistakes := map[string]func(p *printer, exprs []ast.Expr, from, to int){
		"fails at once": func(p *printer, exprs []ast.Expr, from, to int) { panic(noLayout("no")) },
		"fails later": func(p *printer, exprs []ast.Expr, from, to int) {
			(*printer).declaration(p, exprs, from, to)
			panic(noLayout("no"))
		},
		"another program": func(p *printer, exprs []ast.Expr, from, to int) {
			(*printer).declaration(p, exprs, from, to)
			p.write(" + 1")
		},
	}
	for name, mistake := range mistakes {
		declare = func(p *printer, exprs []ast.Expr, from, to int) {
			if let, ok := exprs[0].(ast.Let); ok && let.Name == "b" {
				mistake(p, exprs, from, to)
				return
			}
			(*printer).declaration(p, exprs, from, to)
		}
		got, stayed, err := formatFile("a = [1,2]\n-- one\nb = [1,2 -- two  \n\t,\n\n\n\n  -- three\n  3] -- four\n\nc = [1,2]\n")
		want := "a = [1, 2]\n-- one\nb = [1,2 -- two\n    ,\n\n\n  -- three\n  3] -- four\n\nc = [1, 2]\n"
		if err != nil || got != want || len(stayed) != 1 {
			t.Errorf("%s: %v, %v\n%s", name, err, stayed, got)
		}
		for path, code := range rexFiles(t) {
			declare = mistake
			if _, _, err := formatFile(code); err != nil {
				t.Errorf("%s, %s: %v", name, path, err)
			}
		}
	}
}
