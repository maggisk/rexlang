package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/types"
)

// A constant without a signature is only worked out again for each use if that does
// nothing. Everything else has one type.
func TestConstantsWithAnEffect(t *testing.T) {
	const start = `
import Std:IO (println, readLine)
import Library (tag, plain, fromLibrary, Delayed, delayed)

type Pair a b = { left : a, right : b }

type Text a = Text (a -> String)

trait Form a where
    form : String -> a -> String

impl Form Int where
    form _ _ = ""

impl Form String where
    form _ _ = ""

trait Early a where
    early : String -> a -> String
    soon : a -> String
    late : String -> Int -> Int -> a -> String
    quiet : a -> String
    around : a -> String

impl Early Int where
    early _ _ = ""
    soon _ = ""
    late _ _ _ _ = ""
    quiet = showInt
    around = log "a"

impl Early String where
    early name =
        let _ = println name
        in \x -> name ++ x
    soon =
        let _ = println "soon"
        in \x -> x
    late a b c = early a
    quiet = log "a"
    around = quiet

type Own = Own

impl Delayed Own where
    delayed n =
        let _ = println "delayed"
        in \x -> show n

connect host =
    let _ = println host
    in host

log conn x = conn ++ show x

setUp name =
    let _ = println name
    in \x -> name ++ show x

setUpTwo name other =
    let _ = println name
    in \x -> name ++ other ++ show x

call f = f ()

run f x = f x

`
	library := map[string]string{"Library": `
import Std:IO (println)

-- Says what it is for each time
export
tag : Show a => a -> String
tag =
    let _ = println "tag"
    in show

export
plain : Show a => a -> String
plain = show

export trait Delayed a where
    delayed : Int -> a -> String

impl Delayed Int where
    delayed _ _ = ""

export
fromLibrary : Delayed a => a -> String
fromLibrary = delayed 1
`}
	for _, tt := range []struct {
		code    string
		nothing bool // working out x does nothing
	}{
		{`x = \v -> show v`, true},
		{`x = show`, true},
		{`x = Int:show`, true},
		{`x = log "a"`, true},
		{`x = log`, true},
		{`x = setUpTwo "a"`, true},
		{`x = [log "a", show]`, true},
		{`x = (log "a", 1)`, true},
		{`x = Pair { left = log "a", right = 1 }`, true},
		{`x = Pair (log "a")`, true},
		{`x = Text (log "a")`, true},
		{`x = form "a"`, true},
		{`x = run show`, true},
		{`x = run (log "a")`, true},
		{`x = plain`, true}, // it has a signature, but its body is a method
		{"own : Show a => a -> String\nown = log \"a\"\n\nx = own", true},
		{"-- The order does not matter\nx = own\n\nown : Show a => a -> String\nown = other\n\nother = log \"a\"", true},

		{"x =\n    let name = readLine \"name? \"\n    in \\v -> \"${name}${v}\"", false},
		{`x = log (connect "db")`, false},
		{`x = setUp "id"`, false},
		{`x = setUpTwo "a" "b"`, false},
		{`x = call (\_ -> show)`, false},
		{`x = run setUp "a"`, false},
		{`x = [log (connect "db")]`, false},
		{`x = (log "a", setUp "a")`, false},
		{`x = Pair { left = setUp "a", right = 1 }`, false},
		{`x = Pair 1 (setUp "a")`, false},
		{`x = if true then show else show`, false}, // nobody can tell, so the rule is simple
		{`x = match 1 when _ -> show`, false},
		{"x =\n    let p = Pair { left = show, right = 1 }\n    in p.left", false},
		{`x = tag`, false},
		{`x = [tag]`, false},
		{"own : Show a => a -> String\nown = setUp \"a\"\n\nx = own", false},
		{"x = own\n\nown : Show a => a -> String\nown = setUp \"a\"", false},
		{"own : Show a => a -> String\nown = tag\n\nx = log (own \"a\")", false},

		// A method does nothing yet if no impl that is known here would
		{`x = early "a"`, false}, // the impl for String prints after one argument
		{`x = early`, true},
		{`x = soon`, false}, // the impl for String prints before all
		{`x = late "a"`, true},
		{`x = late "a" 1`, true},
		{`x = late "a" 1 2`, false}, // here the one for String calls early
		{`x = quiet`, true},
		{`x = around`, true},
		{"own : Early a => a -> String\nown = early \"a\"\n\nx = own", false},
		{`x = fromLibrary`, false}, // it does not print with the impls of the library
	} {
		t.Run(tt.code, func(t *testing.T) {
			// If nothing decides its one type, that can be an error
			undecided := func(err error) bool {
				return !tt.nothing && err != nil && strings.Contains(err.Error(), "cannot tell which impl")
			}
			p, err := checkWith(library, start+tt.code+"\n\nuse _ = x\n")
			if undecided(err) {
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			scheme := p.typeOf(t, "x")
			if general := len(scheme.Constraints) > 0; general != tt.nothing && tt.code != "x = Int:show" {
				t.Errorf("x : %s", types.SchemeToString(scheme))
			}
			if tt.code == "x = Int:show" { // no constraint anyway
				return
			}
			// The same for local ones
			at := strings.LastIndex("\n"+tt.code, "\nx =")
			before, value := tt.code[:at], tt.code[at+len("x ="):]
			if i := strings.Index(value, "\n\n"); i >= 0 {
				before, value = before+value[i:], value[:i]
			}
			value = strings.ReplaceAll(value, "\n", "\n    ")
			p, err = checkWith(library, start+before+"\n\ny _ =\n    let x ="+value+"\n    in x\n")
			if err != nil {
				t.Fatal(err)
			}
			let, perUse := p.binding(t, "y").Body.(*core.Lambda).Body, false
			for l, ok := let.(*core.Let); ok; l, ok = let.(*core.Let) {
				for _, b := range l.Group.Bindings {
					if b.Sym.Name == "x" {
						perUse = b.PerUse
					}
				}
				let = l.Body
			}
			if want := tt.nothing && tt.code != `x = \v -> show v`; perUse != want { // a function is none of these
				t.Errorf("local: worked out for each use: %v", perUse)
			}
		})
	}
}

// Whether a constraint comes from an impl of the module or of another one, the same
// programs are right, and their names have the same types.
func TestConstantsThatNeedOwnImpls(t *testing.T) {
	const box = `
export type Box a = Box a

export
unbox b =
    match b
        when Box x ->
            x

impl Ord (Box a) where
    compare p q = compare (unbox p) (unbox q)

impl Show (Box a) where
    show b = show (unbox b)

-- This one needs nothing
impl Eq (Box a) where
    eq _ _ = true

-- All impls of this one are derived
export type Wrap a = Wrap a
`
	const start = `
map f xs =
    match xs
        when [] ->
            []
        when [x|rest] ->
            f x :: map f rest

sort xs = if compare xs xs == EQ then xs else []

sorted xs = xs |> map Box |> sort |> map unbox

id x = x

`
	for _, tt := range []struct {
		name, code string
		want       map[string]string // the types, or
		err        string
	}{
		{"the uses agree", "a = sorted []\n\nb n = n :: a\n\nc = b 3", map[string]string{"a": "[Int]", "b": "Int -> [Int]"}, ""},
		{"a local one", "b n =\n    let a = sorted []\n    in n :: a", map[string]string{"b": "Ord a => a -> [a]"}, ""},
		{"they do not agree", "a = sorted []\n\nb = (1 :: a, \"\" :: a)", nil, "must be a list of what is on the left, [String], but this is [Int]"},
		{"no use", "a = sorted []", map[string]string{"a": "[_]"}, ""},
		{"a constraint that does not exist", "a = id (if eq (Box []) (Box []) then [] else [])\n\nb = (1 :: a, \"\" :: a)", map[string]string{"a": "[a]"}, ""},
		{"a constraint that does not exist, next to one that does", "a = id (if eq (Box []) (Box []) then [] else [])\n\nb = (1 :: a, \"\" :: a)\n\nc = sorted []\n\nd = 1 :: c", map[string]string{"a": "[a]", "c": "[Int]"}, ""},
		{"a partial application", "text prefix x = prefix ++ show (Box x)\n\na = text \"a\"\n\nb = (a 1, a \"\")", map[string]string{"a": "Show a => a -> String"}, ""},
		{"one that does something", "text prefix x = prefix ++ show (Box x)\n\na = text (id \"a\")\n\nb = a 1", map[string]string{"a": "Int -> String"}, ""},
		{"a derived impl", "text prefix x = prefix ++ show (Wrap x)\n\na = text (id \"a\")\n\nb = a 1", map[string]string{"text": "Show a => String -> a -> String", "a": "Int -> String"}, ""},
		{"a derived impl that uses one in the source", "text prefix x = prefix ++ show (Wrap (Box x))\n\na = text (id \"a\")\n\nb = a 1", map[string]string{"a": "Int -> String"}, ""},
		{"one through another", "a = id sorted\n\nb = id a\n\nc = b [1]", map[string]string{"a": "[Int] -> [Int]", "b": "[Int] -> [Int]"}, ""},
		{"a signature", "a : Ord a => [a]\na = sorted []\n\nb = (1 :: a, \"\" :: a)", map[string]string{"a": "Ord a => [a]"}, ""},
		{"a signature that lacks it", "a : [a]\na = sorted []", nil, "a : Ord a => [a]"},
		{"a type without the impl", "type T = T (Int -> Int)\n\na = sorted []\n\nb = T id :: a", nil, "T has no Ord, because the argument of its constructor T is a function"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			own := box + start + tt.code + "\n"
			library := map[string]string{"Library": box}
			for from, check := range map[string]func() (*checkedProgram, error){
				"the same module": func() (*checkedProgram, error) { return checkWith(nil, own) },
				"another": func() (*checkedProgram, error) {
					return checkWith(library, "import Library (Box, unbox, Wrap)\n"+start+tt.code+"\n")
				},
				"another that uses the impls itself": func() (*checkedProgram, error) {
					library := map[string]string{"Library": box + "\nused = show (Wrap (Box 1))\n"}
					return checkWith(library, "import Library (Box, unbox, Wrap)\n"+start+tt.code+"\n")
				},
			} {
				p, err := check()
				if tt.err != "" {
					if err == nil || !strings.Contains(err.Error(), tt.err) {
						t.Errorf("%s: got %v", from, err)
					}
					continue
				}
				if err != nil {
					t.Errorf("%s: %v", from, err)
					continue
				}
				for name, want := range tt.want {
					if got := types.SchemeToString(p.typeOf(t, name)); got != want {
						t.Errorf("%s: %s : %s, want %s", from, name, got, want)
					}
				}
			}
		})
	}
}
