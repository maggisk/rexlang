package codegen_test

import (
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Type:member static access — Go backend
// ---------------------------------------------------------------------------

func TestGoTypeMemberPreludeImpl(t *testing.T) {
	code := `
import Std:IO (println)

main _ =
    let _ = println (Int:show 42)
    in 0
`
	exitCode, out := runGo(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "42" {
		t.Errorf("expected output 42, got %q", out)
	}
}

func TestGoTypeMemberHandWrittenImpl(t *testing.T) {
	code := `
import Std:IO (println)

type Card = { id : Int }

impl Show Card where
    show c = "Card#${showInt c.id}"

main _ =
    let _ = println (Card:show (Card { id = 7 }))
    in 0
`
	exitCode, out := runGo(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "Card#7" {
		t.Errorf("expected output Card#7, got %q", out)
	}
}

func TestGoTypeMemberHigherOrder(t *testing.T) {
	// T:m passed as a first-class value to map
	code := `
import Std:IO (println)
import Std:List (map)
import Std:String (join)

type Card = { id : Int }

impl Show Card where
    show c = "C${showInt c.id}"

main _ =
    let
        a = join "," (map Int:show [1, 2, 3])
        b = join "," (map Card:show [Card { id = 1 }, Card { id = 2 }])
        _ = println a
        _ = println b
    in 0
`
	exitCode, out := runGo(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "1,2,3\nC1,C2" {
		t.Errorf("unexpected output: %q", out)
	}
}

func TestGoTypeMemberMultiArgMethod(t *testing.T) {
	// Multi-arg trait method: direct full application and partial application
	code := `
import Std:List (map, foldl)

trait Combine a where
    combine : a -> a -> a

impl Combine Int where
    combine a b = a + b

main _ =
    let
        full = Int:combine 1 2
        partial = map (Int:combine 10) [1, 2]
        folded = foldl Int:combine 0 partial
    in full + folded
`
	exitCode, _ := runGo(t, code)
	// full = 3, partial = [11, 12], folded = 23 → 26
	if exitCode != 26 {
		t.Errorf("expected exit 26, got %d", exitCode)
	}
}

func TestGoTypeMemberValueBodiedMethod(t *testing.T) {
	// Member whose impl body is a plain value (no params)
	code := `
trait Default a where
    def : a

impl Default Int where
    def = 41

main _ = Int:def + 1
`
	exitCode, _ := runGo(t, code)
	if exitCode != 42 {
		t.Errorf("expected exit 42, got %d", exitCode)
	}
}

func TestGoTypeMemberStoredInRecordField(t *testing.T) {
	code := `
import Std:IO (println)

type Holder = { fn : Int -> String }

main _ =
    let
        h = Holder { fn = Int:show }
        _ = println (h.fn 5)
    in 0
`
	exitCode, out := runGo(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "5" {
		t.Errorf("expected output 5, got %q", out)
	}
}

func TestGoTypeMemberOverrideWins(t *testing.T) {
	// A hand-written impl is what Type:member resolves to — not generic dispatch
	code := `
import Std:IO (println)

type Money = | Money Int

impl Show Money where
    show m =
        match m
            when Money cents ->
                "$${showInt cents}"

main _ =
    let _ = println (Money:show (Money 99))
    in 0
`
	exitCode, out := runGo(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "$99" {
		t.Errorf("expected output $99, got %q", out)
	}
}

// ---------------------------------------------------------------------------
// Type:member static access — JS backend
// ---------------------------------------------------------------------------

func TestJSTypeMemberPreludeImpl(t *testing.T) {
	code := `
import Std:IO (println)

main _ =
    let _ = println (Int:show 42)
    in 0
`
	exitCode, out := runJS(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "42" {
		t.Errorf("expected output 42, got %q", out)
	}
}

func TestJSTypeMemberHandWrittenImpl(t *testing.T) {
	code := `
import Std:IO (println)

type Card = { id : Int }

impl Show Card where
    show c = "Card#${showInt c.id}"

main _ =
    let _ = println (Card:show (Card { id = 7 }))
    in 0
`
	exitCode, out := runJS(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "Card#7" {
		t.Errorf("expected output Card#7, got %q", out)
	}
}

func TestJSTypeMemberHigherOrder(t *testing.T) {
	code := `
import Std:IO (println)
import Std:List (map)
import Std:String (join)

type Card = { id : Int }

impl Show Card where
    show c = "C${showInt c.id}"

main _ =
    let
        a = join "," (map Int:show [1, 2, 3])
        b = join "," (map Card:show [Card { id = 1 }, Card { id = 2 }])
        _ = println a
        _ = println b
    in 0
`
	exitCode, out := runJS(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "1,2,3\nC1,C2" {
		t.Errorf("unexpected output: %q", out)
	}
}

func TestJSTypeMemberMultiArgMethod(t *testing.T) {
	code := `
import Std:List (map, foldl)

trait Combine a where
    combine : a -> a -> a

impl Combine Int where
    combine a b = a + b

main _ =
    let
        full = Int:combine 1 2
        partial = map (Int:combine 10) [1, 2]
        folded = foldl Int:combine 0 partial
    in full + folded
`
	exitCode, _ := runJS(t, code)
	if exitCode != 26 {
		t.Errorf("expected exit 26, got %d", exitCode)
	}
}

func TestJSTypeMemberValueBodiedMethod(t *testing.T) {
	code := `
trait Default a where
    def : a

impl Default Int where
    def = 41

main _ = Int:def + 1
`
	exitCode, _ := runJS(t, code)
	if exitCode != 42 {
		t.Errorf("expected exit 42, got %d", exitCode)
	}
}

func TestJSTypeMemberStoredInRecordField(t *testing.T) {
	code := `
import Std:IO (println)

type Holder = { fn : Int -> String }

main _ =
    let
        h = Holder { fn = Int:show }
        _ = println (h.fn 5)
    in 0
`
	exitCode, out := runJS(t, code)
	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d (output: %s)", exitCode, out)
	}
	if strings.TrimSpace(out) != "5" {
		t.Errorf("expected output 5, got %q", out)
	}
}
