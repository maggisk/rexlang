package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/parser"
)

func TestReorderToplevel(t *testing.T) {
	code := `
test "t" =
    assert true

_ = main 1

main _ = even zero

zero = helper (T 0)

even : Int -> Bool
even n = if n == 0 then true else odd (n - 1)

unrelated = 1

odd : Int -> Bool
odd n = if n == 0 then false else even (n - 1)

impl Show T where
    show t = even t

type T = T Int

import Std:List (map)

helper t =
    let unrelated = t
    in 0

external e : Int
`
	exprs, err := parser.Parse(code)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time, nothing changes
		if exprs, err = ReorderToplevel(exprs); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, expr := range exprs {
			switch e := expr.(type) {
			case ast.Import:
				got = append(got, "import")
			case ast.TypeDecl:
				got = append(got, "type")
			case ast.ExternalDecl:
				got = append(got, "external")
			case ast.ImplDecl:
				got = append(got, "impl")
			case ast.TestDecl:
				got = append(got, "test")
			case ast.TypeAnnotation:
				got = append(got, e.Name+":")
			case ast.Let:
				got = append(got, e.Name)
			case ast.LetRec:
				var names []string
				for _, b := range e.Bindings {
					names = append(names, b.Name)
				}
				got = append(got, strings.Join(names, "+"))
			}
		}
		want := "import type external even: odd: even+odd impl helper zero main _ unrelated test"
		if s := strings.Join(got, " "); s != want {
			t.Errorf("got  %s\nwant %s", s, want)
		}
	}
}
