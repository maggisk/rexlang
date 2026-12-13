package core_test

import (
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
			if s.Name == "_" || strings.HasPrefix(s.Name, ast.PatternPrefix) || at == (diag.Span{}) {
				return
			}
			names++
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
		for _, step := range m.Steps {
			if step.Group != nil {
				for _, b := range step.Group.Bindings {
					check(b.Sym, b.Sym.At)
				}
			}
		}
		m.Each(func(body core.Expr) {
			core.Walk(body, func(e core.Expr) bool {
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
