// Package formatter formats Rex source files. docs/formatter-spec.md has the rules.
//
// It writes the tokens of the file again (printer.go), because the syntax tree lacks comments, parentheses, and how a number or a
// string was written. The tree says what belongs together and where a line can end (layout.go).
package formatter

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
	"github.com/maggisk/rexlang/internal/parser"
)

// ErrOtherProgram says that a file cannot be formatted, which is a mistake in this package.
var ErrOtherProgram = errors.New("rex fmt would make another program of this file, so it stays as it is. That is a mistake in rex: please report it")

const mostBlank = 2 // blank lines after each other

// Format formats a source file. A byte order mark at the start stays there. The error is one of the parser, or ErrOtherProgram.
func Format(src string) (string, error) {
	text, marked := strings.CutPrefix(src, "\ufeff")
	formatted, _, err := formatFile(text)
	if marked && err == nil {
		formatted = "\ufeff" + formatted
	}
	return formatted, err
}

// kept is a declaration that has kept its layout.
type kept struct{ why, code string }

// formatFile repeats it until nothing changes: a line break can be in the way at first that is gone the next time.
func formatFile(code string) (string, []kept, error) {
	formatted, stayed, err := formatOnce(code)
	for range 5 {
		if err != nil || formatted == code {
			break
		}
		code = formatted
		formatted, _, err = formatOnce(code)
	}
	return formatted, stayed, err
}

func formatOnce(code string) (string, []kept, error) {
	before, err := parser.Parse(code)
	if err != nil {
		return "", nil, err
	}
	s, err := read(code)
	if err != nil {
		return "", nil, err
	}
	starts, err := parser.Declarations(s.tokens)
	if err != nil {
		return "", nil, err
	}
	comments := s.commentsIn()
	p := &printer{source: s}
	var stayed []kept
	var imports []block
	end := len(s.tokens) - 1
	for i := 0; i < len(starts); i++ {
		from, to := starts[i], end
		if i+1 < len(starts) && s.tokens[from].Kind == lexer.TokExport && starts[i+1] == from+1 {
			i++ // an export in a line of its own
		}
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		p.newLine(0, from)
		first := len(p.lines)
		if why := p.tryDeclaration(from, to); why != "" {
			stayed = append(stayed, kept{why, strings.Join(s.texts[from:min(to, from+20)], " ")})
			p.raw(from, to)
		}
		if s.tokens[from].Kind == lexer.TokImport {
			imports = append(imports, block{first, strings.Join(s.texts[from:to], " ")})
		}
	}
	p.newLine(0, end)
	p.endLine()
	formatted := strings.TrimRight(strings.Join(sortImports(p.lines, imports), "\n"), "\n") + "\n"
	if formatted == code {
		return code, stayed, nil
	}
	after, err := parser.Parse(formatted)
	if err != nil || !same(before, after) {
		return "", stayed, ErrOtherProgram
	}
	if again, err := read(formatted); err != nil || again.commentsIn() != comments {
		return "", stayed, ErrOtherProgram
	}
	return formatted, stayed, nil
}

// declare lets a test find out what happens if there is a mistake in it.
var declare = (*printer).declaration

// tryDeclaration writes a declaration, or returns why it cannot and has written nothing.
func (p *printer) tryDeclaration(from, to int) (why string) {
	lines, done, waiting := len(p.lines), p.done, len(p.waiting)
	undo := func(reason string) string {
		p.lines, p.done, p.waiting = p.lines[:lines], done, p.waiting[:waiting]
		p.line.Reset()
		p.indent, p.col = 0, 0
		return reason
	}
	defer func() {
		if r := recover(); r != nil {
			why = undo(fmt.Sprint(r))
		}
	}()
	last := p.tokens[to-1]
	tokens := append(slices.Clone(p.tokens[from:to]), lexer.Token{Kind: lexer.TokEOF, Line: last.Line + 1, At: last.At})
	before, err := parser.ParseTokens(tokens)
	if err != nil || len(before) == 0 {
		return undo("it cannot be parsed alone")
	}
	p.findSigns(reflect.ValueOf(before))
	declare(p, before, from, to)
	text := strings.Join(append(slices.Clone(p.lines[lines:]), p.line.String()), "\n")
	if after, err := parser.Parse(text); err != nil {
		return undo(err.Error() + " in\n" + text)
	} else if !same(before, after) {
		return undo("it would be something else:\n" + text)
	}
	return ""
}

// block is an import among the lines of the result.
type block struct {
	line int
	text string // to sort it by
}

// sortImports sorts imports that directly follow each other.
func sortImports(lines []string, imports []block) []string {
	endOf := func(b block) int { // an import ends with its first line, or with a line that starts with a parenthesis
		if text, _, _ := strings.Cut(lines[b.line], " --"); strings.HasSuffix(text, "(") {
			for i := b.line + 1; i < len(lines); i++ {
				if strings.HasPrefix(lines[i], ")") {
					return i + 1
				}
			}
		}
		return b.line + 1
	}
	for i := range imports { // a comment in one comes to stand above it
		for strings.HasPrefix(lines[imports[i].line], "--") {
			imports[i].line++
		}
	}
	sorted := slices.Clone(lines)
	for len(imports) > 0 {
		n := 1
		for n < len(imports) && endOf(imports[n-1]) == imports[n].line {
			n++
		}
		start := imports[0].line
		run := slices.Clone(imports[:n])
		slices.SortStableFunc(run, func(a, b block) int { return strings.Compare(a.text, b.text) })
		for _, b := range run {
			start += copy(sorted[start:], lines[b.line:endOf(b)])
		}
		imports = imports[n:]
	}
	return sorted
}

// same reports whether two files have the same code, wherever it stands. The order of imports does not matter.
func same(a, b []ast.Expr) bool {
	split := func(file []ast.Expr) (imports []string, code []ast.Expr) {
		for _, e := range file {
			if i, ok := e.(ast.Import); ok {
				imports = append(imports, fmt.Sprintf("%s %q %q", i.Module, i.Names, i.Alias))
			} else {
				code = append(code, e)
			}
		}
		slices.Sort(imports)
		return imports, code
	}
	importsA, codeA := split(a)
	importsB, codeB := split(b)
	return slices.Equal(importsA, importsB) && sameValue(reflect.ValueOf(codeA), reflect.ValueOf(codeB))
}

var place = reflect.TypeFor[diag.Span]()

// sameValue compares parts of syntax trees without their places.
func sameValue(a, b reflect.Value) bool {
	if a.IsValid() != b.IsValid() || a.IsValid() && a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Interface, reflect.Pointer:
		return a.IsNil() == b.IsNil() && (a.IsNil() || sameValue(a.Elem(), b.Elem()))
	case reflect.Slice:
		if a.Len() != b.Len() || a.IsNil() != b.IsNil() {
			return false
		}
		for i := range a.Len() {
			if !sameValue(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		for i := range a.NumField() {
			f := a.Type().Field(i)
			if f.Type == place || strings.HasSuffix(f.Name, "Line") || strings.HasSuffix(f.Name, "Lines") || strings.HasSuffix(f.Name, "Col") {
				continue
			}
			if !sameValue(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	}
	return a.Equal(b)
}

func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	return strings.ReplaceAll(line, "\t", "    ")
}
