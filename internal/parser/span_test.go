package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
)

// textAt returns a piece of a source.
func textAt(source string, at diag.Span) string {
	lines := strings.Split(source, "\n")
	if at.Line < 1 || at.EndLine < at.Line || int(at.EndLine) > len(lines) {
		return fmt.Sprintf("<nothing at %v>", at)
	}
	var out []string
	for n := at.Line; n <= at.EndLine; n++ {
		line := []rune(lines[n-1])
		from, to := int32(1), int32(len(line)+1)
		if n == at.Line {
			from = at.Col
		}
		if n == at.EndLine {
			to = at.EndCol
		}
		if from < 1 || int(to) > len(line)+1 || from > to {
			return fmt.Sprintf("<nothing at %v>", at)
		}
		out = append(out, string(line[from-1:to-1]))
	}
	return strings.Join(out, "\n")
}

// partsOf returns the expressions and patterns in a node of the syntax tree, from
// left to right in the source.
func partsOf(node any) []any {
	var parts []any
	var visit func(v reflect.Value)
	visit = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			if v.IsNil() {
				return
			}
			switch v.Interface().(type) {
			case ast.Expr, ast.Pattern:
				parts = append(parts, v.Interface())
			}
		case reflect.Slice:
			for i := range v.Len() {
				visit(v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				visit(v.Field(i))
			}
		}
	}
	v := reflect.ValueOf(node)
	for i := range v.NumField() {
		visit(v.Field(i))
	}
	if app, ok := node.(ast.App); ok && before(spanOf(app.Arg), spanOf(app.Func)) { // x |> f
		parts = []any{app.Arg, app.Func}
	}
	return parts
}

// withoutSpans returns a copy of a part of the tree that does not say where
// anything is, for comparing it with what a test expects.
func withoutSpans[T any](node T) T {
	var copyOf func(v reflect.Value) reflect.Value
	copyOf = func(v reflect.Value) reflect.Value {
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		switch {
		case v.Type() == reflect.TypeFor[diag.Span]():
			out.SetZero()
		case v.Kind() == reflect.Interface && !v.IsNil():
			out.Set(copyOf(v.Elem()))
		case v.Kind() == reflect.Slice && !v.IsNil():
			out.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
			for i := range v.Len() {
				out.Index(i).Set(copyOf(v.Index(i)))
			}
		case v.Kind() == reflect.Struct:
			for i := range v.NumField() {
				out.Field(i).Set(copyOf(v.Field(i)))
			}
		}
		return out
	}
	return copyOf(reflect.ValueOf(&node).Elem()).Interface().(T)
}

func spanOf(node any) diag.Span {
	if at := reflect.ValueOf(node).FieldByName("At"); at.IsValid() {
		return at.Interface().(diag.Span)
	}
	return diag.Span{}
}

func before(a, b diag.Span) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
}

func inside(a, b diag.Span) bool {
	start := diag.Span{Line: a.EndLine, Col: a.EndCol}
	return !before(a, b) && !before(diag.Span{Line: b.EndLine, Col: b.EndCol}, start)
}

// TestSpans checks where the parser says that things are, for all Rex code in
// this repository: the text of a name there is the name, and every node contains
// its parts, one after the other.
func TestSpans(t *testing.T) {
	var files []string
	for _, dir := range []string{"../../examples", "../stdlib/rexfiles", "../../conformance/cases"} {
		filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(path, ".rex") {
				files = append(files, path)
			}
			return err
		})
	}
	nodes := 0
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		source := string(text)
		decls, err := Parse(source)
		if err != nil {
			continue // a case for an error
		}
		var check func(node any, in diag.Span)
		check = func(node any, in diag.Span) {
			at := spanOf(node)
			wrong := func(format string, args ...any) {
				t.Errorf("%s:%d: %s\n%T %q", file, at.Line, fmt.Sprintf(format, args...), node, textAt(source, at))
			}
			nodes++
			want, name := "", at
			switch n := node.(type) {
			case ast.Var:
				want = n.Name
			case ast.DotAccess:
				want = n.ModuleName + "." + n.FieldName
			case ast.PVar:
				want = n.Name
			case ast.Fun:
				want, name = n.Param, n.ParamAt
			case ast.Let:
				want, name = n.Name, n.NameAt
			case ast.LetRec:
				for _, b := range n.Bindings {
					if textAt(source, b.NameAt) != b.Name {
						wrong("%s is at %q", b.Name, textAt(source, b.NameAt))
					}
				}
			}
			if strings.HasPrefix(want, ast.PatternPrefix) || strings.HasPrefix(want, "_value") || at == in && in != (diag.Span{}) && isPatternPart(node) {
				want = "" // the parser made this up
			}
			if want != "" && name != (diag.Span{}) && textAt(source, name) != want {
				wrong("%s is at %q", want, textAt(source, name))
			}
			if in != (diag.Span{}) && !inside(at, in) {
				wrong("not inside of %q", textAt(source, in))
			}
			last := diag.Span{}
			for _, part := range partsOf(node) {
				if spanOf(part) == at {
					check(part, at) // made up by the parser, or text in a string
					continue
				}
				if before(spanOf(part), last) {
					wrong("%T %q comes after a part behind it", part, textAt(source, spanOf(part)))
				}
				last = spanOf(part)
				check(part, at)
			}
		}
		for _, d := range decls {
			if l, ok := d.(ast.Let); ok && l.NameAt == (diag.Span{}) {
				continue // a top-level pattern
			}
			check(d, diag.Span{})
		}
	}
	if nodes < 20000 {
		t.Errorf("only looked at %d nodes", nodes)
	}
}

func isPatternPart(node any) bool { _, ok := node.(ast.Pattern); return ok }

// TestSpansOfParts checks some spans by hand, where lines and columns are easy to
// get wrong.
func TestSpansOfParts(t *testing.T) {
	const source = `f x y =
    "ü${x + 1}${y
        |> g}" ++ """
  ${h x}
""" ++ (a.b.c) z ++ t` + "`é${x}`" + `

z = { r | a.b = 1 }
`
	decls, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range decls {
		ast.Walk(d, func(e ast.Expr) bool {
			got = append(got, fmt.Sprintf("%T %s", e, textAt(source, spanOf(e))))
			return true
		})
	}
	for _, want := range []string{
		"ast.Binop x + 1",
		"ast.App y\n        |> g",
		"ast.App h x",
		"ast.App (a.b.c) z",
		"ast.FieldAccess a.b.c",
		"ast.TaggedTemplate t`é${x}`",
		"ast.StringInterp \"\"\"\n  ${h x}\n\"\"\"",
		"ast.RecordUpdate { r | a.b = 1 }",
	} {
		found := false
		for _, g := range got {
			found = found || g == want
		}
		if !found {
			t.Errorf("there is no %q in\n%s", want, strings.Join(got, "\n"))
		}
	}
}
