package parser

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

func parseDecls(t *testing.T, code string) []ast.Expr {
	t.Helper()
	exprs, err := Parse(code)
	if err != nil {
		t.Fatalf("parse error: %v\n%s", err, code)
	}
	return exprs
}

func name(s string) ast.TySyntax { return ast.TyName{Name: s} }

// A type ends where the next declaration starts, so a type name at the end of a
// line never takes the first word of the next line as its argument.
func TestTypeEndsAtItsLine(t *testing.T) {
	tests := []struct {
		name  string
		code  string
		index int
		want  func(ast.Expr) any
		types any
	}{
		{
			name: "trait methods",
			code: "trait Shape a where\n    area : a -> Int\n    name : a -> Maybe\n    size : a\n",
			want: func(e ast.Expr) any {
				var got []ast.TySyntax
				for _, m := range e.(ast.TraitDecl).Methods {
					got = append(got, m.Type)
				}
				return got
			},
			types: []ast.TySyntax{
				ast.TyFun{Arg: name("a"), Ret: name("Int")},
				ast.TyFun{Arg: name("a"), Ret: name("Maybe")},
				name("a"),
			},
		},
		{
			name: "trait method that continues on an indented line",
			code: "trait Shape a where\n    area : a\n        -> Maybe\n            Int\n    name : a\n",
			want: func(e ast.Expr) any {
				return e.(ast.TraitDecl).Methods[0].Type
			},
			types: ast.TyFun{Arg: name("a"), Ret: ast.TyApp{Name: "Maybe", Args: []ast.TySyntax{name("Int")}}},
		},
		{
			name: "trait method on the line of the trait",
			code: "trait Shape a where area : a -> Int\nx = 1\n",
			want: func(e ast.Expr) any {
				return e.(ast.TraitDecl).Methods[0].Type
			},
			types: ast.TyFun{Arg: name("a"), Ret: name("Int")},
		},
		{
			name: "record fields without commas",
			code: "type P = {\n    name : String\n    age : Int\n}\n",
			want: func(e ast.Expr) any {
				var got []ast.TySyntax
				for _, f := range e.(ast.TypeDecl).RecordFields {
					got = append(got, f.Type)
				}
				return got
			},
			types: []ast.TySyntax{name("String"), name("Int")},
		},
		{
			name:  "annotation",
			code:  "f : Maybe\ng = 1\n",
			want:  func(e ast.Expr) any { return e.(ast.TypeAnnotation).Type },
			types: name("Maybe"),
		},
		{
			name:  "external",
			code:  "external f : Int -> Maybe\ng = 1\n",
			want:  func(e ast.Expr) any { return e.(ast.ExternalDecl).Type },
			types: ast.TyFun{Arg: name("Int"), Ret: name("Maybe")},
		},
		{
			name:  "type alias",
			code:  "type alias T = Maybe\ng = 1\n",
			want:  func(e ast.Expr) any { return e.(ast.TypeDecl).AliasType },
			types: name("Maybe"),
		},
		{
			name: "constructors",
			code: "type T = A Int | B\ng = 1\n",
			want: func(e ast.Expr) any { return e.(ast.TypeDecl).Ctors },
			types: []ast.CtorDef{
				{Name: "A", ArgTypes: []ast.TySyntax{name("Int")}},
				{Name: "B"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exprs := parseDecls(t, tt.code)
			if got := tt.want(exprs[0]); !sameTypes(got, tt.types) {
				t.Errorf("got  %#v\nwant %#v", got, tt.types)
			}
		})
	}
}

// sameTypes compares syntax trees without the places of the names in types.
func sameTypes(a, b any) bool {
	text := func(tree any) string { return placeInTree.ReplaceAllString(fmt.Sprintf("%#v", tree), "") }
	return text(a) == text(b)
}

var placeInTree = regexp.MustCompile(`At:diag\.Span\{[^}]*\}`)

func TestQualifiedTypeTakesArguments(t *testing.T) {
	exprs := parseDecls(t, "f : H.Html Msg -> Maybe H.Html\n")
	want := ast.TyFun{
		Arg: ast.TyApp{Name: "H.Html", Args: []ast.TySyntax{name("Msg")}},
		Ret: ast.TyApp{Name: "Maybe", Args: []ast.TySyntax{name("H.Html")}},
	}
	if got := exprs[0].(ast.TypeAnnotation).Type; !sameTypes(got, want) {
		t.Errorf("got %#v", got)
	}
}

func TestExternalType(t *testing.T) {
	exprs := parseDecls(t, "external type Conn\nexport external type Pid a\nexport\nexternal type Ref a b\nexport\nexternal f : Int\nx = 1\n")
	want := []ast.Expr{
		ast.TypeDecl{Name: "Conn", External: true, Line: 1},
		ast.TypeDecl{Name: "Pid", Params: []string{"a"}, External: true, Exported: true, Line: 2},
		ast.TypeDecl{Name: "Ref", Params: []string{"a", "b"}, External: true, Exported: true, Line: 4},
		ast.ExternalDecl{Name: "f", Type: name("Int"), Exported: true, Line: 6},
	}
	if len(exprs) != 5 {
		t.Fatalf("got %d declarations", len(exprs))
	}
	for i, w := range want {
		if !sameTypes(exprs[i], w) {
			t.Errorf("got  %#v\nwant %#v", exprs[i], w)
		}
	}
}

func TestInterpolationTakesOneExpression(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{`x = "${a ) b}"`, "')'"},
		{`x = "${}"`, "empty"},
		{"x = tag`${a ) b}`", "')'"},
	} {
		_, err := Parse(tt.code)
		if err == nil {
			t.Errorf("%s: no error", tt.code)
		} else if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "${") {
			t.Errorf("%s: got %q", tt.code, err)
		}
	}
	parseDecls(t, `x = "${a} and ${f (g b)} ${"${c}"} ${(p).name}"`)
}

// Every place an error can point at knows its line, also inside "${...}".
func TestLines(t *testing.T) {
	code := "x =\n    [ 1\n    , 2.5\n    , \"s\"\n    , true\n    , ()\n    , M.a\n    ]\n"
	items := withoutSpans(parseDecls(t, code)[0].(ast.Let).Body.(ast.ListLit).Items)
	want := []ast.Expr{
		ast.IntLit{Value: 1, Line: 2},
		ast.FloatLit{Value: 2.5, Line: 3},
		ast.StringLit{Value: "s", Line: 4},
		ast.BoolLit{Value: true, Line: 5},
		ast.UnitLit{Line: 6},
		ast.DotAccess{ModuleName: "M", FieldName: "a", Line: 7},
	}
	if !reflect.DeepEqual(items, want) {
		t.Errorf("got %#v", items)
	}

	code = "x =\n    \"\"\"one\n    ${a} ${b\n      }\n    ${\"${c}\"}\"\"\"\ny = d\n"
	exprs := parseDecls(t, code)
	var lines []int
	var collect func(e ast.Expr)
	collect = func(e ast.Expr) {
		switch e := e.(type) {
		case ast.Var:
			lines = append(lines, e.Line)
		case ast.StringInterp:
			for _, p := range e.Parts {
				collect(p)
			}
		}
	}
	collect(exprs[0].(ast.Let).Body)
	collect(exprs[1].(ast.Let).Body)
	if !reflect.DeepEqual(lines, []int{3, 3, 5, 6}) {
		t.Errorf("got lines %v", lines)
	}
}

// let (a, b) = e at top level is the same as one binding for each name.
func TestTopLevelPattern(t *testing.T) {
	exprs := parseDecls(t, "export\nlet (a, (b, _)) = e\nlet () = f\nlet (a_b, c) = g\nlet (a, b_c) = g\n")
	var names []string
	for _, e := range exprs {
		l, ok := e.(ast.Let)
		if !ok {
			t.Fatalf("got %T", e)
		}
		if l.InExpr != nil {
			t.Errorf("%s is no top-level binding", l.Name)
		}
		if exported := len(names) == 1 || len(names) == 2; l.Exported != exported {
			t.Errorf("%s: exported is %v", l.Name, l.Exported)
		}
		names = append(names, l.Name)
	}
	if got := exprs[0].(ast.Let).Pattern; got != "(a, b)" {
		t.Errorf("the pattern is %s", got)
	}
	if want := []string{"0pattern1", "a", "b", "_", "0pattern3", "a_b", "c", "0pattern4", "a", "b_c"}; !reflect.DeepEqual(names, want) {
		t.Errorf("got %v", names)
	}
}
