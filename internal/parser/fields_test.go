package parser

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// show writes an expression with all its parentheses.
func show(e ast.Expr) string {
	switch e := e.(type) {
	case ast.Var:
		return e.Name
	case ast.DotAccess:
		return e.ModuleName + "." + e.FieldName
	case ast.IntLit:
		return fmt.Sprint(e.Value)
	case ast.FieldAccess:
		return show(e.Record) + "." + e.Field
	case ast.App:
		return "(" + show(e.Func) + " " + show(e.Arg) + ")"
	case ast.Binop:
		return "(" + show(e.Left) + " " + e.Op + " " + show(e.Right) + ")"
	case ast.UnaryMinus:
		return "(-" + show(e.Expr) + ")"
	case ast.TupleLit:
		parts := make([]string, len(e.Items))
		for i, item := range e.Items {
			parts[i] = show(item)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case ast.RecordUpdate:
		return "{" + show(e.Record) + " | ...}"
	case ast.StringInterp:
		s := ""
		for _, p := range e.Parts {
			if _, ok := p.(ast.StringLit); !ok {
				s += "${" + show(p) + "}"
			}
		}
		return s
	}
	return strings.TrimPrefix(fmt.Sprintf("%T", e), "ast.")
}

func TestFieldsAfterParentheses(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"(f x).name", "(f x).name"},
		{"(f x).a.b", "(f x).a.b"},
		{"((f x).a y).b", "((f x).a y).b"},
		{"((x)).a", "x.a"},
		{"show (f x).name", "(show (f x).name)"},
		{"g (f x).name (h y).b.c 1", "(((g (f x).name) (h y).b.c) 1)"},
		{"(f x).run 1", "((f x).run 1)"},
		{"-(f x).a - (g y).b * 2", "((-(f x).a) Sub ((g y).b Mul 2))"},
		{"x == (f x).a", "(x Eq (f x).a)"},
		{"(f x).a |> g", "(g (f x).a)"},
		{"(x |> f).a", "(f x).a"},
		{"(x + y).a", "(x Add y).a"},
		{"(\\x -> x).a", "Fun.a"},
		{"(a, b).c", "(a, b).c"},
		{"().a", "UnitLit.a"},
		{"(match x\n        when y -> y).a", "Match.a"},
		{"(f\n    x\n    ).a", "(f x).a"},
		{"(f x).a\n    1", "((f x).a 1)"},
		{"(M.f x).a", "(M.f x).a"},
		{"{ (f x).a | b = 1 }", "{(f x).a | ...}"},
		{`"${(f x).a}"`, "${(f x).a}"},
		{`"${(f x).a ++ g "${(y).b}"}"`, "${((f x).a Concat (g ${y.b}))}"},
	} {
		decls, err := Parse("z =\n    " + tt.code)
		if err != nil {
			t.Errorf("%s: %v", tt.code, err)
			continue
		}
		if got := show(decls[0].(ast.Let).Body); got != tt.want {
			t.Errorf("%s is %s, want %s", tt.code, got, tt.want)
		}
	}
}

func TestFieldsAfterParenthesesInALet(t *testing.T) {
	for _, tt := range []struct{ code, want string }{
		{"f =\n    let\n        (g x).run ()\n        a = 1\n    in a", "do (g x).run (); a = 1; in a"},
		{"f = let (g x).run () in 1", "do (g x).run (); in 1"},
		{"f = let (a, b) = (g x).pair in a", "[a b] = (g x).pair; in a"},
		{"f = let a <- (g x).pair in a", "[a] <- (g x).pair; in a"},
	} {
		if got := strings.Join(linesOf(t, tt.code), "; "); got != tt.want {
			t.Errorf("%s\nis   %s\nwant %s", tt.code, got, tt.want)
		}
	}
}

func TestMistakesInFieldsAfterParentheses(t *testing.T) {
	space := "a field comes directly after the ')', without a space: (...).name"
	what := "only a name or something in parentheses can have a field: (...).name"
	for _, tt := range []struct{ code, want string }{
		{"z = (f x) .name", "1:11 " + space},
		{"z = (f x)\n    .name", "2:5 " + space},
		{"z = f (x) .a.b", space},
		{"z = (f x).", ""},
		{"z = (f x).1", ""},
		{"z = (f x)..a", ""},
		{"z = (f x).in", ""},
		{"z = T { a = 1 }.a", "1:16 " + what},
		{"z = [1].a", what},
		{"z = \"a\".length", what},
		{"z = f { r | a = 1 }.a", what},
	} {
		_, err := Parse(tt.code)
		if e := (*ParseError)(nil); !errors.As(err, &e) {
			t.Errorf("%s: %v", tt.code, err)
		} else if got := fmt.Sprintf("%d:%d %s", e.Line, e.Col+1, e.Msg); !strings.Contains(got, tt.want) {
			t.Errorf("%s\ngives %s\nwant  %s", tt.code, got, tt.want)
		}
	}
}
