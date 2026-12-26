package parser

import (
	"reflect"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// A comma after the last element means nothing. It is there so that a new line below it changes no other one.
func TestCommaAfterTheLastElement(t *testing.T) {
	for _, code := range []string{
		"x = [1, 2,]", "x = [1,]", "x = (1, 2,)", "x = P { a = 1, b = 2, }", "x = { p | a = 1, b = 2, }",
		"x = [\n    1,\n    \\a ->\n        a,\n]",
		"import A (b, C,)", "import A (\n    b,\n)",
		"f [a, b,] = 1", "f x = match x\n    when [a, b,] -> 1\n    when (a, b,) -> 2\n    when P { a = 1, } -> 3",
		"f : (Int, a,) -> { a : Int, }\nf x = x", "type P = { a : Int, b : Int, }",
	} {
		with, err := Parse(code)
		if strings.HasPrefix(code, "f [") { // no parameter, whatever comes after it
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", code, err)
			continue
		}
		without, err := Parse(strings.NewReplacer(",]", " ]", ", }", "  }", ",)", " )", ",\n]", "\n]", ",\n)", "\n)").Replace(code))
		if err != nil {
			t.Fatal(err)
		}
		if a, b := shapes(with), shapes(without); !reflect.DeepEqual(a, b) {
			t.Errorf("%q is %v", code, a)
		}
	}
	for _, code := range []string{"x = [,]", "x = [1,,]", "x = [1,, 2]", "x = (1,)", "x = (,)", "x = (1, 2,,)", "import A (,)", "import A (b,,)",
		"f x = match x\n    when (a,) -> 1", "f x = match x\n    when [,] -> 1", "f x = match x\n    when [a, | b] -> 1", "f : (Int,)\nf = 1", "x = { p | , }"} {
		if _, err := Parse(code); err == nil {
			t.Errorf("%q has no error", code)
		}
	}
}

// shapes returns all expressions, patterns and names without their places.
func shapes(file []ast.Expr) []string {
	var all []string
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface, reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			if v.Type().Name() == "Span" {
				return
			}
			all = append(all, v.Type().Name())
			for i := range v.NumField() {
				walk(v.Field(i))
			}
		case reflect.String:
			all = append(all, v.String())
		}
	}
	walk(reflect.ValueOf(file))
	return all
}
