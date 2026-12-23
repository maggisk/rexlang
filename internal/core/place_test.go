package core_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
)

// TestPlaces checks that the tree says where names are, for the standard library
// too: an editor has to find the type of what is under the cursor.
func TestPlaces(t *testing.T) {
	p := treeOf(t, "import Std:Json.Decode as D\nimport Std:Map as M\nimport Std:DateTime as T\n"+everything)
	names := 0
	for _, m := range p.Modules {
		textAt := func(at diag.Span) string {
			file, line := m.Source.Locate(int(at.Line))
			if at.Line != at.EndLine {
				return ""
			}
			text := []rune(strings.Split(file.Text, "\n")[line-1])
			return string(text[at.Col-1 : at.EndCol-1])
		}
		check := func(s *symbol.Symbol, at diag.Span) {
			if at == (diag.Span{}) {
				return
			}
			if s.Kind == symbol.Local && s.At == (diag.Span{}) {
				if text := textAt(at); text != "" && text[0] != '(' {
					t.Errorf("%s: a parameter that is a pattern is at %q", m.ID, text)
				}
				return
			}
			if s.Name == "_" || strings.HasPrefix(s.Name, ast.PatternPrefix) {
				return
			}
			names++
			// What passes an Err or Nothing on is at the arrow of x <- e
			if text := textAt(at); text == "<-" && (s.Name == "problem" || s.Name == "Err" || s.Name == "Nothing") {
				return
			}
			// A.name, Type:name, or a template that starts with its tag
			if text := textAt(at); text != s.Name && !strings.HasSuffix(text, "."+s.Name) && !strings.HasSuffix(text, ":"+s.Name) && !strings.HasPrefix(text, s.Name+"`") {
				t.Errorf("%s: %s is at %q, %v", m.ID, s.Name, text, at)
			}
		}
		var pattern func(core.Pattern)
		pattern = func(pat core.Pattern) {
			switch p := pat.(type) {
			case *core.PVar:
				check(p.Sym, p.At)
				check(p.Sym, p.Sym.At)
			case *core.PCons:
				pattern(p.Head)
				pattern(p.Tail)
			case *core.PTuple:
				for _, item := range p.Items {
					pattern(item)
				}
			case *core.PCtor:
				for _, arg := range p.Args {
					pattern(arg)
				}
			case *core.PRecord:
				for _, f := range p.Fields {
					pattern(f.Pat)
				}
			}
		}
		derived := map[core.Expr]bool{}
		for _, step := range m.Steps {
			if step.Group != nil {
				for _, b := range step.Group.Bindings {
					check(b.Sym, b.Sym.At)
				}
			} else if step.Impl.Derived {
				derived[step.Impl.Methods[0].Body] = true
			}
		}
		m.Each(func(body core.Expr) {
			core.Walk(body, func(e core.Expr) bool {
				if derived[body] { // there is nothing in the source
					if e.Place() != body.Place() {
						t.Errorf("%s: something in a derived impl is at %v", m.ID, e.Place())
					}
					return true
				}
				switch e := e.(type) {
				case *core.Var:
					check(e.Sym, e.At)
				case *core.Lambda:
					check(e.Param, e.Param.At)
				case *core.Let:
					for _, b := range e.Group.Bindings {
						check(b.Sym, b.Sym.At)
					}
				case *core.Match:
					for _, arm := range e.Arms {
						pattern(arm.Pat)
					}
				}
				return true
			})
		})
	}
	if names < 3000 {
		t.Errorf("only looked at %d names", names)
	}
}

// TestPlacesOfParts checks what the comment in expr.go says about places.
func TestPlacesOfParts(t *testing.T) {
	for code, want := range map[string]string{
		"f x = (x + 1)":       "Lambda x = (x + 1), Binary x + 1, Var x, Int 1",
		"f x = ((x), x)":      "Lambda x = ((x), x), Tuple ((x), x), Var x, Var x",
		"f x = (x + 1) * (2)": "Lambda x = (x + 1) * (2), Binary (x + 1) * (2), Binary x + 1, Var x, Int 1, Int 2",
		"f x y = x":           "Lambda x y = x, Lambda y = x, Var x",
		"f (a, _) = a":        "Lambda (a, _) = a, Match (a, _) = a, Var (a, _), Var a",
		"f a (b, _) c () = b": "Lambda a (b, _) c () = b, Lambda (b, _) c () = b, Lambda (b, _) c () = b, Lambda (b, _) c () = b, " +
			"Match (b, _) c () = b, Var (b, _), Match () = b, Var (), Var b",
		"f = \\((a), b) y -> a":     "Lambda \\((a), b) y -> a, Lambda ((a), b) y -> a, Match ((a), b) y -> a, Var ((a), b), Var a",
		"f x = let a = x in a":      "Lambda x = let a = x in a, Let let a = x in a, Var x, Var a",
		"f x = let (a, _) = x in a": "Lambda x = let (a, _) = x in a, Match let (a, _) = x in a, Var x, Var a",
		"f x =\n    let\n        a = x\n        _ = 1\n    in a": "Lambda x =/    let/        a = x/        _ = 1/    in a, " +
			"Let a = x/        _ = 1/    in a, Var x, Let _ = 1/    in a, Int 1, Var a",
		"f x =\n    let\n        h x\n        a <- Just x\n    in Just a": "Lambda x =/    let/        h x/        a <- Just x/    in Just a, " +
			"Let h x/        a <- Just x/    in Just a, App h x, Var h, Var x, Match a <- Just x/    in Just a, App Just x, Var Just, Var x, App Just a, Var Just, Var a, Var <-",
		"f x = \"a ${x}\"":   "Lambda x = \"a ${x}\", Interp \"a ${x}\", String \"a ${x}\", Var x",
		"f x = g`a ${x}`":    "Lambda x = g`a ${x}`, App g`a ${x}`, App g`a ${x}`, Var g`a ${x}`, List g`a ${x}`, String g`a ${x}`, String g`a ${x}`, List g`a ${x}`, Var x",
		"f x = x && true":    "Lambda x = x && true, If x && true, Var x, Bool true, Bool x && true",
		"f x = g x x":        "Lambda x = g x x, App g x x, App g x, Var g, Var x, Var x",
		"f x = x |> g 1":     "Lambda x = x |> g 1, App x |> g 1, Var x, App g 1, Var g, Int 1",
		"f x = let h x in x": "Lambda x = let h x in x, Let let h x in x, App h x, Var h, Var x, Var x",
		"test \"t\" =\n    let a = 1\n    assert (a == 1)": "Let let a = 1/    assert (a == 1), Int 1, Assert assert (a == 1), Binary a == 1, Var a, Int 1",
		"test \"t\" =\n    import Std:List (map)":          "Unit t",
	} {
		p := treeOf(t, "import Std:Maybe (Just)\n"+code+"\n\ng a b = a\n\nh a = ()\n\nmain _ = 0\n")
		lines := strings.Split("\n"+code, "\n") // after the import
		var got []string
		look := func(body core.Expr) {
			core.Walk(body, func(e core.Expr) bool {
				at, text := e.Place(), []string(nil)
				for n := at.Line; n <= at.EndLine; n++ {
					line := []rune(lines[n-1])
					from, to := int32(1), int32(len(line)+1)
					if n == at.Line {
						from = at.Col
					}
					if n == at.EndLine {
						to = at.EndCol
					}
					text = append(text, string(line[from-1:to-1]))
				}
				got = append(got, strings.TrimPrefix(fmt.Sprintf("%T ", e), "*core.")+strings.Join(text, "/"))
				return true
			})
		}
		for _, step := range p.Entries[0].Steps {
			if step.Group.Bindings[0].Sym.Name == "f" {
				look(step.Group.Bindings[0].Body)
			}
		}
		for _, test := range p.Entries[0].Tests {
			look(test.Body)
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s\ngot  %s\nwant %s", code, strings.Join(got, ", "), want)
		}
	}
}
