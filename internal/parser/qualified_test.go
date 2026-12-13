package parser

import (
	"reflect"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// Names of another module can stand wherever a name of this one can.
func TestQualifiedNames(t *testing.T) {
	field := func(record ast.Expr, name string) ast.Expr {
		return ast.FieldAccess{Record: record, Field: name, Line: 1, RecordTypeName: new(string)}
	}
	exprs := []struct {
		source string
		want   ast.Expr
	}{
		{"A.f", ast.DotAccess{ModuleName: "A", FieldName: "f", Line: 1}},
		{"A.Click", ast.DotAccess{ModuleName: "A", FieldName: "Click", Line: 1}},
		{"A.model.page.title", field(field(ast.DotAccess{ModuleName: "A", FieldName: "model", Line: 1}, "page"), "title")},
		{"A.Model { count = 1 }", ast.RecordCreate{TypeName: "A.Model", Line: 1, Fields: []ast.RecordFieldExpr{{Name: "count", Value: ast.IntLit{Value: 1, Line: 1}}}}},
		{"A.Model:show", ast.TypeMember{TypeName: "A.Model", Member: "show", Line: 1}},
		{"Model:show", ast.TypeMember{TypeName: "Model", Member: "show", Line: 1}},
	}
	for _, tt := range exprs {
		decls, err := Parse("x = " + tt.source)
		if err != nil {
			t.Errorf("%s: %v", tt.source, err)
		} else if got := decls[0].(ast.Let).Body; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %#v, want %#v", tt.source, got, tt.want)
		}
	}

	patterns := []struct {
		source string
		want   ast.Pattern
	}{
		{"A.Click n", ast.PCtor{Name: "A.Click", Args: []ast.Pattern{ast.PVar{Name: "n"}}}},
		{"Just A.Other", ast.PCtor{Name: "Just", Args: []ast.Pattern{ast.PCtor{Name: "A.Other"}}}},
		{"[A.Other|rest]", ast.PCons{Head: ast.PCtor{Name: "A.Other"}, Tail: ast.PVar{Name: "rest"}}},
		{"(A.Click n, _)", ast.PTuple{Pats: []ast.Pattern{ast.PCtor{Name: "A.Click", Args: []ast.Pattern{ast.PVar{Name: "n"}}}, ast.PWild{}}}},
		{"A.Model { count = n }", ast.PRecord{TypeName: "A.Model", Fields: []ast.PRecordField{{Name: "count", Pat: ast.PVar{Name: "n"}}}}},
	}
	for _, tt := range patterns {
		decls, err := Parse("x = match y when " + tt.source + " -> 1")
		if err != nil {
			t.Errorf("%s: %v", tt.source, err)
		} else if got := decls[0].(ast.Let).Body.(ast.Match).Arms[0].Pat; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %#v, want %#v", tt.source, got, tt.want)
		}
	}

	decls, err := Parse("f : (S.Shape a, Show a) => a -> S.Size Int -> A.Msg\nimpl S.Shape A.Msg where\n    area _ = 1\n")
	if err != nil {
		t.Fatal(err)
	}
	wantType := ast.TyConstrained{
		Constraints: []ast.TyConstraint{{Trait: "S.Shape", Var: "a"}, {Trait: "Show", Var: "a"}},
		Inner: ast.TyFun{
			Arg: ast.TyName{Name: "a"},
			Ret: ast.TyFun{Arg: ast.TyApp{Name: "S.Size", Args: []ast.TySyntax{ast.TyName{Name: "Int"}}}, Ret: ast.TyName{Name: "A.Msg"}},
		},
	}
	if got := decls[0].(ast.TypeAnnotation).Type; !reflect.DeepEqual(got, wantType) {
		t.Errorf("signature: got %#v", got)
	}
	if impl := decls[1].(ast.ImplDecl); impl.TraitName != "S.Shape" || !reflect.DeepEqual(impl.TargetType, ast.TyName{Name: "A.Msg"}) {
		t.Errorf("impl: got %#v", impl)
	}
}

func TestNameForModuleIsUppercase(t *testing.T) {
	_, err := Parse("import Std:List as list\n")
	if err == nil || !strings.Contains(err.Error(), "uppercase") {
		t.Errorf("got %v", err)
	}
}

// The lines of the second file of a module go on after those of the first.
func TestParseFrom(t *testing.T) {
	decls, err := ParseFrom("x =\n    y\n\nlet (a, b) = x\n", 10)
	if err != nil {
		t.Fatal(err)
	}
	if line := ast.LineOf(decls[0].(ast.Let).Body); line != 11 {
		t.Errorf("y is on line %d, want 11", line)
	}
	if name := decls[1].(ast.Let).Name; name != "0pattern10_1" {
		t.Errorf("the value of the pattern is called %s", name)
	}
}
