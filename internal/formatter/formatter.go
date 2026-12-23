// Package formatter formats Rex source files. It works on lines and leaves the layout to the author, so comments stay
// where they are. It knows two things of the code: what is in a string stays as it is, and the program that comes out is
// the one that went in.
package formatter

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/lexer"
	"github.com/maggisk/rexlang/internal/parser"
)

// ErrOtherProgram says that a file cannot be formatted.
var ErrOtherProgram = errors.New("with spaces instead of tabs, this file would mean something else, so it stays as it is. " +
	"Lines that belong together have to be indented in the same way, all with spaces or all with tabs")

// Format formats a source file:
//   - No whitespace at the end of a line
//   - 4 spaces instead of a tab
//   - At most 2 blank lines after each other
//   - Imports without a line between them are sorted, unless one takes several lines
//   - One line break at the end of the file
//
// A byte order mark at the start stays there. The error is one of the parser, or ErrOtherProgram.
func Format(src string) (string, error) {
	if text, marked := strings.CutPrefix(src, "\ufeff"); marked {
		formatted, err := Format(text)
		return "\ufeff" + formatted, err
	}
	before, err := parser.Parse(src)
	if err != nil {
		return "", err
	}
	code, literals, err := setAside(src)
	if err != nil {
		return "", err
	}
	lines := strings.Split(code, "\n")
	for i, line := range lines {
		lines[i] = expandTabs(strings.TrimRight(line, " \t\r"))
	}
	lines = sortImports(normalizeBlankLines(lines))
	formatted := literals.Replace(strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n")
	if formatted == src {
		return src, nil
	}
	if after, err := parser.Parse(formatted); err != nil || !same(before, after) {
		return "", ErrOtherProgram
	}
	return formatted, nil
}

// setAside replaces every string and template by a mark without spaces and line breaks. The Replacer puts them back.
func setAside(src string) (string, *strings.Replacer, error) {
	tokens, err := lexer.Tokenize(src)
	if err != nil {
		return "", nil, err
	}
	quote := "\x00"
	for strings.Contains(src, quote) {
		quote += "\x00"
	}
	var lines [][]rune
	for _, line := range strings.SplitAfter(src, "\n") {
		lines = append(lines, []rune(line))
	}
	var code strings.Builder
	var back []string
	line, col := 0, 0 // how far code is
	upTo := func(toLine, toCol int32) string {
		var text strings.Builder
		for ; line < int(toLine)-1; line, col = line+1, 0 {
			text.WriteString(string(lines[line][col:]))
		}
		text.WriteString(string(lines[line][col : toCol-1]))
		col = int(toCol) - 1
		return text.String()
	}
	for _, t := range tokens {
		if t.Kind != lexer.TokString && t.Kind != lexer.TokInterp && t.Kind != lexer.TokTaggedInterp {
			continue
		}
		code.WriteString(upTo(t.At.Line, t.At.Col))
		mark := fmt.Sprintf("%s%d%s", quote, len(back), quote)
		// A line break in a string is always the same character for the program
		back = append(back, mark, strings.ReplaceAll(upTo(t.At.EndLine, t.At.EndCol), "\r\n", "\n"))
		code.WriteString(mark)
	}
	last := len(lines)
	code.WriteString(upTo(int32(last), int32(len(lines[last-1])+1)))
	return code.String(), strings.NewReplacer(back...), nil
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

func normalizeBlankLines(lines []string) []string {
	var result []string
	blanks := 0
	for _, line := range lines {
		if line == "" {
			blanks++
			if blanks <= 2 {
				result = append(result, line)
			}
		} else {
			blanks = 0
			result = append(result, line)
		}
	}
	return result
}

func sortImports(lines []string) []string {
	var result []string
	i := 0
	for i < len(lines) {
		if isImportLine(lines[i]) {
			// Collect contiguous import block
			var block []string
			for i < len(lines) && isImportLine(lines[i]) {
				block = append(block, lines[i])
				i++
			}
			if !slices.ContainsFunc(block, goesOn) {
				slices.Sort(block)
			}
			result = append(result, block...)
		} else {
			result = append(result, lines[i])
			i++
		}
	}
	return result
}

func isImportLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "import ")
}

// wholeImport matches an import that ends in its line.
var wholeImport = regexp.MustCompile(`^\s*import\s+[^\s()]+\s*(\([^()-]*\)|as\s+\w+)\s*(--.*)?$`)

// goesOn reports whether an import needs the line after it, so that it cannot be moved alone.
func goesOn(line string) bool { return !wholeImport.MatchString(line) }
