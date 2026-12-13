package typechecker

import (
	"slices"
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
)

// order returns the definitions of the main module in the order of its steps. Functions
// that use each other are joined by +.
func (p *checkedProgram) order() string {
	var got []string
	for _, step := range p.Program.Entries[0].Steps {
		if step.Impl != nil {
			got = append(got, "impl:"+step.Impl.Target.String())
			continue
		}
		var names []string
		for _, b := range step.Group.Bindings {
			names = append(names, b.Sym.Name)
		}
		got = append(got, strings.Join(names, "+"))
	}
	return strings.Join(got, " ")
}

const orderTypes = `
type T = T

type U = U

trait Both a where
    name : a -> String
    parts : a -> [String]

describe : Both a => a -> String
describe x = "<" ++ name x ++ ">"

`

func TestOrder(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"names", `
text = show T ++ even 1

even n = if n == 0 then "" else odd (n - 1)

odd n = even (n - 1)

impl Show T where
    show _ = prefix

prefix = "T" ++ last

last = "!"

shadow last = last
`, "last prefix impl:T describe even+odd text shadow"},
		{"a constant of an impl that another constant uses", `
a = show T

impl Show U where
    show _ = a

impl Show T where
    show _ = prefix ++ "foo"

prefix = "p" ++ "-"
`, "prefix impl:T a impl:U describe"},
		{"through evidence that is passed on", `
a = pretty [(T, 1)]

pretty : Show a => a -> String
pretty x = "~" ++ show x

impl Show T where
    show _ = prefix

prefix = "p" ++ "-"
`, "prefix impl:T describe pretty a"},
		{"a function that its impl needs, which needs the impl", `
a = deep 1

deep n = if n == 0 then "" else show T

impl Show T where
    show _ = prefix ++ deep 0

prefix = "p" ++ "-"
`, "prefix deep impl:T describe a"},
		{"another method of the impl needs the constant", `
impl Both T where
    name _ = "t"
    parts _ = [a]

a = name T ++ b

b = "b" ++ "b"
`, "b a impl:T describe"},
		{"the same, if a function chooses the method", `
impl Both T where
    name _ = c
    parts _ = [a]

a = describe T ++ b

b = "b" ++ "b"

c = "c" ++ b
`, "b c describe a impl:T"},
		{"an impl that is needed for another one", `
a = show [Box T]

type Box a = Box a

impl Show (Box a) where
    show b = match b when Box x -> "Box " ++ show x

impl Show T where
    show _ = b

b = "T" ++ ""
`, "impl:Box b impl:T describe a"},
	} {
		p, err := checkWith(nil, orderTypes+tt.code)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
		} else if got := p.order(); got != tt.want {
			t.Errorf("%s:\ngot  %s\nwant %s", tt.name, got, tt.want)
		}
	}
}

func TestConstantsThatNeedThemselves(t *testing.T) {
	library := map[string]string{"Lib": `
export trait Both a where
    name : a -> String
    parts : a -> [String]

export
describe : Both a => a -> String
describe x = "<" ++ name x ++ ">"
`}
	for _, tt := range []struct {
		name, code string
		want       string // in the error, or "" if it is right
		line       int
	}{
		{"a method of a known impl", `
a = show T

type T = T

impl Show T where
    show _ = a
`, "the constant a is defined through itself: a -> show of impl Show T -> a. A constant cannot mention itself, not even inside a function or an impl. Give it a parameter: a _ = ..., and write a () where you use it", 2},
		{"evidence that a function gets", `
import Lib (Both, name, parts, describe)

type T = T

a = describe T ++ b

b = "b"

impl Both T where
    name _ = helper 1
    parts _ = []

helper n = if n == 0 then "" else a
`, "a -> describe -> name of impl Both T -> helper -> a", 6},
		{"evidence inside of other evidence", `
x = show [(1, T)]

type T = T

impl Show T where
    show _ = y

y = x ++ ""
`, "x -> show of impl Show [a] -> show of impl Show T -> y -> x", 2},
		{"a pattern", `
let (a, b) = (1, show T)

type T = T

impl Show T where
    show _ = b
`, "the constant (a, b) is defined through itself: (a, b) -> show of impl Show T -> b -> (a, b). A constant", 2},
		{"a method that nothing calls", `
import Lib (Both, name, parts, describe)

type T = T

a = describe T

impl Both T where
    name _ = "t"
    parts _ = [a]
`, "", 0},
		{"a method that something else calls", `
import Lib (Both, name, parts, describe)

type T = T

a = describe T

all = partsOf T

partsOf : Both a => a -> [String]
partsOf = parts

impl Both T where
    name _ = "t"
    parts _ = [a]
`, "", 0},
		{"a constant that is worked out for each use", `
a : Show a => a -> String
a = \x -> show x

b : Show a => [a -> String]
b = [show, \x -> a T]

type T = T

impl Show T where
    show _ =
        match b
            when [f|_] ->
                f "x"
            when [] ->
                ""
`, "", 0},
	} {
		_, err := checkWith(library, tt.code)
		if tt.want == "" {
			if err != nil {
				t.Errorf("%s: %v", tt.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tt.want) || diag.Of(err).Line != tt.line {
			t.Errorf("%s: want %q on line %d, got %v", tt.name, tt.want, tt.line, err)
		}
	}
}

// The exact answer takes long, so it is only worked out for constants that may need
// themselves. Many constants that need each other in a row are no problem.
func TestOrderOfManyConstants(t *testing.T) {
	var code strings.Builder
	const n = 3000
	for i := range n {
		code.WriteString("c" + letters(i) + " = c" + letters(i+1) + " + 1\n\n")
	}
	code.WriteString("c" + letters(n) + " = 1\n")
	p, err := checkWith(nil, code.String())
	if err != nil {
		t.Fatal(err)
	}
	order := strings.Split(p.order(), " ")
	if i := slices.Index(order, "c"+letters(n)); i != 0 || len(order) != n+1 {
		t.Errorf("the last one is number %d of %d", i, len(order))
	}
}

func letters(n int) string {
	text := ""
	for ; n > 0; n /= 26 {
		text += string(rune('a' + n%26))
	}
	return text + "x"
}
