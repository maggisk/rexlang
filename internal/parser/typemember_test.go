package parser

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
)

// findTypeMember walks an expression tree looking for a TypeMember node.
func findTypeMember(expr ast.Expr) *ast.TypeMember {
	switch e := expr.(type) {
	case ast.TypeMember:
		return &e
	case ast.App:
		if tm := findTypeMember(e.Func); tm != nil {
			return tm
		}
		return findTypeMember(e.Arg)
	case ast.Let:
		if tm := findTypeMember(e.Body); tm != nil {
			return tm
		}
		if e.InExpr != nil {
			return findTypeMember(e.InExpr)
		}
	case ast.Fun:
		return findTypeMember(e.Body)
	case ast.Binop:
		if tm := findTypeMember(e.Left); tm != nil {
			return tm
		}
		return findTypeMember(e.Right)
	case ast.ListLit:
		for _, item := range e.Items {
			if tm := findTypeMember(item); tm != nil {
				return tm
			}
		}
	case ast.RecordCreate:
		for _, f := range e.Fields {
			if tm := findTypeMember(f.Value); tm != nil {
				return tm
			}
		}
	}
	return nil
}

// firstBindingBody extracts the body of the first top-level Let binding.
func firstBindingBody(t *testing.T, code string) ast.Expr {
	t.Helper()
	exprs, err := Parse(code)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	for _, e := range exprs {
		if l, ok := e.(ast.Let); ok {
			return l.Body
		}
	}
	t.Fatal("no top-level binding found")
	return nil
}

func TestTypeMemberBasic(t *testing.T) {
	body := firstBindingBody(t, "f x = Card:decode x\n")
	tm := findTypeMember(body)
	if tm == nil {
		t.Fatal("expected a TypeMember node, found none")
	}
	if tm.TypeName != "Card" || tm.Member != "decode" {
		t.Fatalf("expected Card:decode, got %s:%s", tm.TypeName, tm.Member)
	}
}

func TestTypeMemberStandalone(t *testing.T) {
	body := firstBindingBody(t, "d = Card:decoder\n")
	tm := findTypeMember(body)
	if tm == nil {
		t.Fatal("expected a TypeMember node, found none")
	}
	if tm.TypeName != "Card" || tm.Member != "decoder" {
		t.Fatalf("expected Card:decoder, got %s:%s", tm.TypeName, tm.Member)
	}
}

func TestTypeMemberAsHigherOrderArg(t *testing.T) {
	// Int:show passed as an argument to map
	body := firstBindingBody(t, "f xs = map Int:show xs\n")
	tm := findTypeMember(body)
	if tm == nil {
		t.Fatal("expected a TypeMember node, found none")
	}
	if tm.TypeName != "Int" || tm.Member != "show" {
		t.Fatalf("expected Int:show, got %s:%s", tm.TypeName, tm.Member)
	}
}

func TestTypeMemberInRecordField(t *testing.T) {
	body := firstBindingBody(t, "r = Config { dec = Card:decoder }\n")
	tm := findTypeMember(body)
	if tm == nil {
		t.Fatal("expected a TypeMember node in record field, found none")
	}
}

func TestTypeMemberSpacedColonIsNotTypeMember(t *testing.T) {
	// A spaced ':' after an uppercase ident must not parse as a TypeMember.
	// `f = Card : decode` is not valid Rex; it must fail to parse rather than
	// silently produce Card:decode.
	exprs, err := Parse("f = Card : decode\n")
	if err == nil {
		for _, e := range exprs {
			if l, ok := e.(ast.Let); ok {
				if findTypeMember(l.Body) != nil {
					t.Fatal("spaced 'Card : decode' must not produce a TypeMember")
				}
			}
		}
	}
}

func TestTypeMemberImportPathsUnaffected(t *testing.T) {
	// Std:List style imports (uppercase after ':') must keep working,
	// including dotted module paths and package namespaces.
	code := `
import Std:List (map)
import Std:Json.Decode as D
import tearex:Html as H

f x = map (\y -> y) x
`
	if _, err := Parse(code); err != nil {
		t.Fatalf("imports broke: %v", err)
	}
}

func TestTypeMemberAnnotationUnaffected(t *testing.T) {
	// Spaced type annotation with lowercase head must keep working.
	code := `
add : Int -> Int -> Int
add a b = a + b
`
	exprs, err := Parse(code)
	if err != nil {
		t.Fatalf("annotation broke: %v", err)
	}
	found := false
	for _, e := range exprs {
		if _, ok := e.(ast.TypeAnnotation); ok {
			found = true
		}
	}
	if !found {
		t.Fatal("expected a TypeAnnotation node")
	}
}

func TestTypeMemberConstraintPrefixUnaffected(t *testing.T) {
	// Constraint prefix annotations (Ord a => ...) must keep working.
	code := `
biggest : Ord a => a -> a -> a
biggest a b =
    if a > b then
        a
    else
        b
`
	if _, err := Parse(code); err != nil {
		t.Fatalf("constraint prefix broke: %v", err)
	}
}

func TestTypeMemberModuleDotAccessUnaffected(t *testing.T) {
	// Card.helper (uppercase '.') is module access, Card:decode is the type
	// member — both must coexist.
	body := firstBindingBody(t, "f x = Card.helper x\n")
	if findTypeMember(body) != nil {
		t.Fatal("Card.helper must not produce a TypeMember")
	}
	app, ok := body.(ast.Fun)
	if !ok {
		t.Fatalf("expected Fun, got %T", body)
	}
	inner, ok := app.Body.(ast.App)
	if !ok {
		t.Fatalf("expected App, got %T", app.Body)
	}
	if _, ok := inner.Func.(ast.DotAccess); !ok {
		t.Fatalf("expected DotAccess for Card.helper, got %T", inner.Func)
	}
}

func TestTypeMemberModuleAndTypeCoexist(t *testing.T) {
	code := "f x = Card.helper (Card:decode x)\n"
	body := firstBindingBody(t, code)
	tm := findTypeMember(body)
	if tm == nil {
		t.Fatal("expected Card:decode TypeMember")
	}
	if tm.TypeName != "Card" || tm.Member != "decode" {
		t.Fatalf("expected Card:decode, got %s:%s", tm.TypeName, tm.Member)
	}
}

func TestTypeMemberUppercaseAfterColonNotConsumed(t *testing.T) {
	// Pascal:Pascal in expression position is not a type member (it's the
	// import-path shape). The parser must not consume the ':' here.
	exprs, err := Parse("f = Std:List\n")
	if err == nil {
		for _, e := range exprs {
			if l, ok := e.(ast.Let); ok {
				if findTypeMember(l.Body) != nil {
					t.Fatal("Std:List must not produce a TypeMember")
				}
			}
		}
	}
}

func TestTypeMemberPipeline(t *testing.T) {
	body := firstBindingBody(t, "f x = x |> Card:encode\n")
	tm := findTypeMember(body)
	if tm == nil {
		t.Fatal("expected a TypeMember in pipe expression")
	}
	if tm.TypeName != "Card" || tm.Member != "encode" {
		t.Fatalf("expected Card:encode, got %s:%s", tm.TypeName, tm.Member)
	}
}

func TestTypeMemberLineNumber(t *testing.T) {
	code := "\n\nf x = Card:decode x\n"
	body := firstBindingBody(t, code)
	tm := findTypeMember(body)
	if tm == nil {
		t.Fatal("expected a TypeMember node")
	}
	if tm.Line != 3 {
		t.Fatalf("expected line 3, got %d", tm.Line)
	}
}

func TestTypeMemberNewlineBetweenIdentAndColonNotConsumed(t *testing.T) {
	// The ident and ':' on different lines must not produce a TypeMember.
	code := "f = Card\n    :decode\n"
	exprs, err := Parse(code)
	if err == nil {
		for _, e := range exprs {
			if l, ok := e.(ast.Let); ok {
				if findTypeMember(l.Body) != nil {
					t.Fatal("split 'Card\\n:decode' must not produce a TypeMember")
				}
			}
		}
	}
}

func TestTypeMemberWhitespaceAfterColonNotConsumed(t *testing.T) {
	// `Card: decode` (space after colon) must not produce a TypeMember.
	exprs, err := Parse("f = Card: decode\n")
	if err == nil {
		for _, e := range exprs {
			if l, ok := e.(ast.Let); ok {
				if findTypeMember(l.Body) != nil {
					t.Fatal("'Card: decode' must not produce a TypeMember")
				}
			}
		}
	}
}

func TestTypeMemberConsOperatorUnaffected(t *testing.T) {
	// The '::' cons operator must keep working.
	code := "f x xs = x :: xs\n"
	body := firstBindingBody(t, code)
	if findTypeMember(body) != nil {
		t.Fatal("cons operator must not produce a TypeMember")
	}
	if !strings.Contains(code, "::") {
		t.Fatal("sanity")
	}
}
