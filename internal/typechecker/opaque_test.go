package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/parser"
)

func TestOpaqueTypeBlocksConstructor(t *testing.T) {
	library := map[string]string{
		"Email": `
export opaque type Email = Email String

export
make : String -> Email
make s = Email s

export
toString : Email -> String
toString e =
    match e
        when Email s ->
            s
`,
	}

	// Importing the module and using the smart constructor should work
	code := `
import Email (make, toString)
x = make "test@example.com"
y = toString x
`
	_, err := checkWith(library, code)
	if err != nil {
		t.Fatalf("expected OK, got: %v", err)
	}
}

func TestOpaqueTypeBlocksDirectConstruction(t *testing.T) {
	library := map[string]string{
		"Email": `
export opaque type Email = Email String

export
make : String -> Email
make s = Email s
`,
	}

	// Trying to use the constructor directly should fail
	code := `
import Email (make)
x = Email "test@example.com"
`
	_, err := checkWith(library, code)
	if err == nil {
		t.Fatal("expected type error when using opaque constructor, got nil")
	}
}

func TestOpaqueTypeBlocksPatternMatch(t *testing.T) {
	library := map[string]string{
		"Email": `
export opaque type Email = Email String

export
make : String -> Email
make s = Email s
`,
	}

	// Trying to pattern match on opaque constructor should fail
	code := `
import Email (make)
f e =
    match e
        when Email s ->
            s
`
	_, err := checkWith(library, code)
	if err == nil {
		t.Fatal("expected type error when pattern matching on opaque type, got nil")
	}
}

func TestOpaqueTypeInAnnotation(t *testing.T) {
	library := map[string]string{
		"Email": `
export opaque type Email = Email String

export
make : String -> Email
make s = Email s

export
toString : Email -> String
toString e =
    match e
        when Email s ->
            s
`,
	}

	// The opaque type name should be usable in annotations
	code := `
import Email (Email, make, toString)

process : Email -> String
process e = toString e
`
	_, err := checkWith(library, code)
	if err != nil {
		t.Fatalf("expected OK with opaque type annotation, got: %v", err)
	}
}

// The type can be imported by name. That does not bring in its constructor, also
// if that has the same name.
func TestOpaqueTypeCanBeImported(t *testing.T) {
	library := map[string]string{
		"Email": `
export opaque type Email = Email String

export
make : String -> Email
make s = Email s
`,
	}
	if _, err := checkWith(library, "import Email (Email, make)\n\nx : Email\nx = make \"a@b.c\"\n"); err != nil {
		t.Errorf("expected OK, got: %v", err)
	}
	for _, code := range []string{
		"import Email (Email)\n\nx = Email \"a@b.c\"\n",
		"import Email as E\n\nx = E.Email \"a@b.c\"\n",
		"import Email (Email)\n\nf e =\n    match e\n        when Email s ->\n            s\n",
	} {
		if _, err := checkWith(library, code); err == nil || !strings.Contains(err.Error(), "opaque") {
			t.Errorf("expected an error about an opaque type, got: %v\n%s", err, code)
		}
	}
}

// An export list names a type and its constructor at once when they are called
// the same. That does not open the type.
func TestOpaqueTypeInExportList(t *testing.T) {
	library := map[string]string{
		"Email":   "export Email, make\n\nexport opaque type Email = Email String\n\nmake s = Email s\n",
		"Token":   "export Token\n\nexport opaque type Token = { value : String }\n",
		"Forward": "import Email (Email)\n\nexport Email\n",
	}
	if _, err := checkWith(library, "import Forward (Email)\nimport Email (make)\n\nx : Email\nx = make \"a@b.c\"\n"); err != nil {
		t.Errorf("expected OK, got: %v", err)
	}
	for _, code := range []string{
		"import Email (Email)\n\nx = Email \"a@b.c\"\n",
		"import Email as E\n\nx = E.Email \"a@b.c\"\n",
		"import Forward (Email)\n\nf e =\n    match e\n        when Email s ->\n            s\n",
		"import Token (Token)\n\nx = Token { value = \"a\" }\n",
	} {
		if _, err := checkWith(library, code); err == nil || !strings.Contains(err.Error(), "opaque") {
			t.Errorf("expected an error about an opaque type, got: %v\n%s", err, code)
		}
	}
}

func TestOpaqueRecordBlocksFieldAccess(t *testing.T) {
	library := map[string]string{
		"Token": `
export opaque type Token = { value : String, kind : Int }

export
make : String -> Int -> Token
make v k = Token { value = v, kind = k }

export
getValue : Token -> String
getValue t = t.value
`,
	}

	// Using smart constructor and accessor should work
	code := `
import Token (make, getValue)
x = make "hello" 1
y = getValue x
`
	_, err := checkWith(library, code)
	if err != nil {
		t.Fatalf("expected OK, got: %v", err)
	}
}

func TestOpaqueRecordBlocksDirectFieldAccess(t *testing.T) {
	library := map[string]string{
		"Token": `
export opaque type Token = { value : String, kind : Int }

export
make : String -> Int -> Token
make v k = Token { value = v, kind = k }
`,
	}

	// Direct field access on opaque record should fail
	code := `
import Token (make)
x = make "hello" 1
y = x.value
`
	_, err := checkWith(library, code)
	if err == nil {
		t.Fatal("expected error accessing opaque record field, got nil")
	}
}

func TestOpaqueADTMultipleConstructors(t *testing.T) {
	library := map[string]string{
		"Color": `
export opaque type Color = Red | Green | Blue

export
red = Red

export
green = Green

export
blue = Blue

export
name : Color -> String
name c =
    match c
        when Red ->
            "red"
        when Green ->
            "green"
        when Blue ->
            "blue"
`,
	}

	// Using exported functions should work
	code := `
import Color (red, green, blue, name)
x = name red
y = name green
`
	_, err := checkWith(library, code)
	if err != nil {
		t.Fatalf("expected OK, got: %v", err)
	}
}

func TestOpaqueParseBasic(t *testing.T) {
	code := `
export opaque type Email = Email String
`
	exprs, err := parser.Parse(code)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	found := false
	for _, e := range exprs {
		if td, ok := e.(ast.TypeDecl); ok {
			if td.Name == "Email" && td.Exported && td.Opaque {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("expected TypeDecl with Exported=true, Opaque=true")
	}
}
