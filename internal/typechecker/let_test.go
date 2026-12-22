package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/types"
)

// The first lines of all programs here.
const letImports = `import Std:IO (println, readFile)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (send)
import Std:Result (Result, Ok, Err, mapErr)

`

// TestErrorsOfLines checks the whole text of errors about lines that only do something, and about <-.
// Lines are counted from the start of code.
func TestErrorsOfLines(t *testing.T) {
	for _, tt := range []struct {
		name, code string
		line       int
		want       string
	}{
		// --- Lines that only do something ---
		{"an Int", "f x =\n    let\n        println \"a\"\n        x + 1\n    in 1", 4,
			"this line gives Int, and nothing looks at it. A line without a name has to give (). Give it a name with x = ..., or ignore it with _ = ..."},
		{"a comparison", "f x =\n    let\n        x < -1\n    in 1", 3,
			"this line gives Bool, and nothing looks at it. A line without a name has to give (). Give it a name with x = ..., or ignore it with _ = ..."},
		{"a Result", "f p =\n    let readFile p in 1", 2,
			"this line gives Result String String, and nothing looks at it. Handle the Err with 'match', pass the Err on with _ <- ..., or ignore it with _ = ..."},
		{"a Maybe", "f p =\n    let\n        Just p\n    in 1", 3,
			"this line gives Maybe a, and nothing looks at it. Handle the Nothing with 'match', pass the Nothing on with _ <- ..., or ignore it with _ = ..."},
		{"no argument", "f pid =\n    let\n        send pid\n    in 1", 3,
			"this line does nothing, because it only gives a function: a -> (). Is an argument missing? If not, ignore it with _ = ..."},
		{"any type", "f : a -> Int\nf x =\n    let\n        x\n    in 1", 4,
			"this line gives a, and nothing looks at it. A line without a name has to give (). Give it a name with x = ..., or ignore it with _ = ..."},
		{"several lines", "f x =\n    let\n        [x]\n            |> Just\n            |> Just\n    in 1", 3,
			"this line gives Maybe (Maybe [a]), and nothing looks at it. Handle the Nothing with 'match', pass the Nothing on with _ <- ..., or ignore it with _ = ..."},
		{"a match", "f x =\n    let\n        match x\n            when 1 ->\n                \"a\"\n            when _ ->\n                \"b\"\n    in 1", 3,
			"this line gives String, and nothing looks at it. A line without a name has to give (). Give it a name with x = ..., or ignore it with _ = ..."},
		{"a Bool in a test", "test \"t\" =\n    let x = 1\n    x == 3\n    assert true", 3,
			"this line gives a Bool, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with let _ = ..."},
		{"a Bool in a let in a test", "test \"t\" =\n    let\n        1 == 3\n    in assert true", 3,
			"this line gives a Bool, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with _ = ..."},
		{"a Result in a test", "test \"t\" =\n    readFile \"a\"", 2,
			"this line gives Result String String, and nothing looks at it. Handle the Err with 'match', or ignore it with let _ = ..."},
		{"something else in a test", "test \"t\" =\n    assert true\n    \"a\"", 3,
			"this line gives String, and nothing looks at it. A line without a name has to give (). Give it a name with let x = ..., or ignore it with let _ = ..."},
		{"no argument in a test", "test \"t\" =\n    println", 2,
			"this line does nothing, because it only gives a function: a -> (). Is an argument missing? If not, ignore it with let _ = ..."},

		{"a let in a test", "test \"t\" =\n    assert true\n    let\n        x = 1\n        y = 2\n    in x == y", 3,
			"this line gives a Bool, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with let _ = ..."},
		{"an if in a test", "test \"t\" =\n    assert true\n    if true then\n        1 == 2\n    else\n        false", 3,
			"this line gives a Bool, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with let _ = ..."},
		{"a match in a test", "test \"t\" =\n    assert true\n    match 1\n        when 1 ->\n            readFile \"a\"\n        when _ ->\n            Err \"\"", 3,
			"this line gives Result String String, and nothing looks at it. Handle the Err with 'match', or ignore it with let _ = ..."},
		{"parentheses around a let in a test", "test \"t\" =\n    (\n        let\n            x = 1\n        in x == 2)", 2,
			"this line gives a Bool, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with let _ = ..."},

		// --- Lines with a type that something else decides, before or after them ---
		{"recursion, before the base case", "go xs =\n    match xs\n        when [x|rest] ->\n            let\n                println x\n                go rest\n            in Ok 1\n        when [] ->\n            Err \"empty\"", 6, ignored("Result Int String", "Err")},
		{"recursion, after the base case", "go xs =\n    match xs\n        when [] ->\n            Err \"empty\"\n        when [x|rest] ->\n            let\n                println x\n                go rest\n            in Ok 1", 8, ignored("Result a String", "Err")},
		{"recursion in an if", "serve n =\n    if n > 0 then\n        let serve (n - 1)\n        in Ok n\n    else\n        Err \"\"", 3, ignored("Result Int String", "Err")},
		{"nothing but recursion", "loop n =\n    let loop (n - 1)\n    in Ok n", 2, ignored("Result Int a", "Err")},
		{"two functions", "save n =\n    if n > 9 then\n        Err \"full\"\n    else\n        Err (flush n)\n\nflush n =\n    let save n\n    in \"\"", 8, ignored("Result a String", "Err")},
		{"two functions, the other way round", "flush n =\n    let save n\n    in \"\"\n\nsave n =\n    if n > 9 then\n        Err (flush n)\n    else\n        Err \"full\"", 2, ignored("Result a String", "Err")},
		{"two local functions", "f x =\n    let rec\n        flush n =\n            let save n\n            in \"\"\n        and save n = if n > 9 then Err (flush n) else Err \"full\"\n    in flush x", 4, ignored("Result a String", "Err")},
		{"a local function decided by the outer one", "f g =\n    let\n        h x =\n            let g x\n            in x\n        _ = h 1\n    in readFile (g 2)", 4, unused("String")},
		{"a lambda, by its argument", "import Std:List (map)\n\nf =\n    map (\\x -> let x in 1) [1.5]", 4, unused("Float")},
		{"a lambda, by the next argument", "both f x = f x\n\nf =\n    both (\\x -> let x in 1) \"a\"", 4, unused("String")},
		{"a general local function does not wait for its uses", "f =\n    let\n        g = \\x -> let x in x\n    in g 1 + 1.5", 4, "argument 1 of 'g' must be (), but this is Int"},
		{"an actor, by its message", "import Std:Process (spawn, receive)\n\ncell = spawn \\me ->\n    let receive me\n    in ()\n\nmain _ =\n    let send cell 1\n    in 0", 4, unused("Int")},
		{"a general function in a test", "test \"t\" =\n    let f = \\g -> let g 1 in g 2\n    assert (f (\\n -> n == 1))", 3, "the function that is argument 1 of 'f' must return (), but this is Bool"},
		{"a number, afterwards", "f g =\n    let\n        g 1\n        x = g 2 + 1\n    in 0", 3, unused("Int")},
		{"a number, before", "f g =\n    let\n        x = g 2 + 1\n        g 1\n    in 0", 4, unused("Int")},
		{"a number, by a Float", "f g =\n    let\n        g 1\n        x = g 2 + 1.5\n    in 0", 3, unused("Float")},
		{"any number", "f x =\n    let x + x\n    in 0", 2, unused("Int")},
		{"a trait, afterwards", "trait Loud a where\n    shout : a -> String\n\nf g =\n    let g 1\n    in shout (g 2)", 5, unused("something with Loud, which () does not have")},
		{"a trait, before", "trait Loud a where\n    shout : a -> String\n\nf g =\n    let\n        x = shout (g 2)\n        g 1\n    in x", 7, unused("something with Loud, which () does not have")},
		{"a field, afterwards", "type A = { run : Int }\n\ntype B = { run : String, more : Int }\n\nf r =\n    let\n        r.run\n        x = r.more\n    in 0", 7, unused("String")},
		{"a line before an arrow", "f : (Int -> a) -> Result Int String\nf g = Ok 1\n\nh g =\n    let\n        g 1\n        x <- g 2\n    in readFile x", 7,
			"nothing says here whether the right side of 'x <- ...' is a Result or a Maybe. Say it in a signature for 'h', or use 'match' instead"},
		{"a line before an arrow that is known", "h g =\n    let\n        g 1\n        _ <- readFile \"a\"\n        x <- g 2\n    in readFile x", 3, ignored("Result String String", "Err")},

		// --- What comes after <- ---
		{"no Result", "f p =\n    let x <- readFile p\n    in x", 3,
			"'x <- ...' passes an Err on, so what comes after it has to give a Result too, but this is String. Should it be Ok ...?"},
		{"no Maybe", "f p =\n    let\n        (a, b) <- p\n        _ <- Just a\n    in b\n\ng : Maybe (Int, Int) -> Maybe Int\ng p = f p", 3,
			"nothing says here whether the right side of '(a, b) <- ...' is a Result or a Maybe. Say it in a signature for 'f', or use 'match' instead"},
		{"no Maybe, below a pattern", "f p =\n    let\n        (a, b) <- Just (p, p)\n    in b + 1", 4,
			"'(a, b) <- ...' passes a Nothing on, so what comes after it has to give a Maybe too, but this is Int. Should it be Just ...?"},
		{"only one branch", "f p =\n    let _ <- readFile p\n    in\n    if p == \"\" then\n        Ok 1\n    else\n        2", 7,
			"'_ <- ...' passes an Err on, so what comes after it has to give a Result too, but this is Int. Should it be Ok ...?"},
		{"a function after it", "f p =\n    let x <- readFile p\n    in println", 3,
			"'x <- ...' passes an Err on, so what comes after it has to give a Result too, but this is a -> (). Is an argument missing?"},
		{"a Maybe after a Result", "f p =\n    let\n        x <- readFile p\n        y <- Just x\n    in Ok y", 4,
			"'y <- ...' passes a Nothing on, but 'x <- ...' passes an Err on. Both have to be the same type. toResult from Std:Convert makes a Result of a Maybe"},
		{"a Result after a Maybe", "f p =\n    let\n        x <- Just p\n        y <- readFile x\n    in Just y", 4,
			"'y <- ...' passes an Err on, but 'x <- ...' passes a Nothing on. Both have to be the same type. toMaybe from Std:Convert makes a Maybe of a Result"},
		{"a Maybe at the end", "f p =\n    let x <- readFile p\n    in Just x", 3,
			"'x <- ...' passes an Err on, so what comes after it has to give a Result too, but this is Maybe String. toResult from Std:Convert makes a Result of a Maybe"},
		{"a Result at the end", "f p =\n    let x <- Just p\n    in readFile x", 3,
			"'x <- ...' passes a Nothing on, so what comes after it has to give a Maybe too, but this is Result String String. toMaybe from Std:Convert makes a Maybe of a Result"},
		{"two types of errors", "f p =\n    let\n        x <- readFile p\n        y <- Err 3\n    in Ok 1", 4,
			"the errors of 'x <- ...' and 'y <- ...' have different types: String and Int. A let passes one type of error on. mapErr from Std:Result converts an error"},
		{"another type of error at the end", "g : Int -> Result Int Int\ng x = Ok x\n\nf p =\n    let x <- readFile p\n    in g 1", 6,
			"'x <- ...' passes an Err on with an error of type String, so what comes after it needs the same type of error, but here it is Int. mapErr from Std:Result converts an error"},
		{"the values differ", "g : Int -> Result Int String\ng x = Ok x\n\nf : String -> Result String String\nf p =\n    let x <- readFile p\n    in g 1", 7,
			"type annotation mismatch for 'f': declared String -> Result String String, so this must be Result String String, but it is Result Int String"},

		// --- What the let has to give ---
		{"the signature has no Result", "f : String -> Int\nf p =\n    let\n        println p\n        x <- readFile p\n    in 3", 5,
			"'x <- ...' passes an Err on, so this let has to give a Result, but here it must be Int. Handle the Err with 'match', or change that to a Result and end with Ok ..."},
		{"the signature has another error", "f : String -> Result String Int\nf p =\n    let x <- readFile p\n    in Ok x", 3,
			"'x <- ...' passes an Err on with an error of type String, but this let must be Result String Int. mapErr from Std:Result converts an error"},
		{"the signature has a Maybe", "f : String -> Maybe String\nf p =\n    let x <- readFile p\n    in Just x", 3,
			"'x <- ...' passes an Err on, so this let has to give a Result, but here it must be Maybe String. toMaybe from Std:Convert makes a Maybe of a Result"},
		{"the signature has any error", "f : String -> Result String e\nf p =\n    let x <- readFile p\n    in Ok x", 3,
			"'x <- ...' passes an Err on with an error of type String, but this let must be Result String e.\nThe signature lets e be any type, but the code only works if it is String"},
		{"a line that does something", "f p =\n    let\n        let x <- readFile p\n        in println x\n    in 1", 4,
			"'x <- ...' passes an Err on, so what comes after it has to give a Result too, but this is (). Should it be Ok ...?"},

		// --- The right side ---
		{"an Int", "f p =\n    let x <- 1\n    in Ok x", 2,
			"the right side of '<-' has to be a Result or a Maybe, but this is Int. To compare with a negative number, write x < -1. For a value as it is, write '=' in place of '<-'"},
		{"a String", "f p =\n    let x <- p ++ \"\"\n    in Ok x", 2,
			"the right side of '<-' has to be a Result or a Maybe, but this is String. For a value as it is, write '=' in place of '<-'"},
		{"a function", "f p =\n    let x <- readFile\n    in Ok x", 2,
			"the right side of '<-' has to be a Result or a Maybe, but this is String -> Result String String. Is an argument missing?"},
		{"nobody knows", "f g =\n    let x <- g 1\n    in Ok x", 2,
			"nothing says here whether the right side of 'x <- ...' is a Result or a Maybe. Say it in a signature for 'f', or use 'match' instead"},
		{"nobody knows, in a local function", "f : Int -> Result Int Int\nf n =\n    let\n        g h =\n            let x <- h n\n            in Ok x\n    in g (\\x -> Ok x)", 5,
			"nothing says here whether the right side of 'x <- ...' is a Result or a Maybe. Move the line into a definition of its own that has a signature, or use 'match' instead"},
		{"nobody knows, in a local function without a signature around it", "f n =\n    let\n        g h =\n            let x <- h n\n            in Ok x\n    in g (\\x -> Ok x)", 4,
			"nothing says here whether the right side of 'x <- ...' is a Result or a Maybe. Move the line into a definition of its own that has a signature, or use 'match' instead"},
		{"nobody knows, in a lambda", "import Std:List (foldl)\n\nmain _ =\n    let r = foldl (\\acc x -> let a <- acc in Ok (a + x)) (Ok 0) [1]\n    in 0", 4,
			"nothing says here whether the right side of 'a <- ...' is a Result or a Maybe. Move the line into a definition of its own that has a signature, or use 'match' instead"},
		{"nobody knows, in a lambda, but the parameter is from outside", "import Std:List (map)\n\nf g = map (\\n -> let a <- g n in Ok a) [1]", 3,
			"nothing says here whether the right side of 'a <- ...' is a Result or a Maybe. Say it in a signature for 'f', or use 'match' instead"},
		{"nobody knows, and another definition decides", "f n =\n    let text = show (let x <- g n in Ok (x + 1))\n    in text\n\ng n = if f n == \"\" then Ok 1 else Err 2", 2,
			"nothing says here whether the right side of 'x <- ...' is a Result or a Maybe. Say it in a signature for 'g', or use 'match' instead"},
		{"nobody knows, but no Result fits", "f : Int -> Int\nf n =\n    let x <- error \"no\"\n    in 2", 3,
			"'x <- ...' passes an Err or a Nothing on, so this let has to give a Result or a Maybe, but here it must be Int. Use 'match' instead"},
		{"the name of the line itself", "f p =\n    let x <- readFile x\n    in Ok x", 2, "unbound variable: x"},
		{"a pattern that does not match all", "f p =\n    let (Just x) <- Ok (Just p)\n    in Ok x", 2,
			"the pattern before '<-' does not match every value, for example not Nothing. Use 'match' to say what happens then"},
		{"a pattern in a pattern", "f p =\n    let (_, (b, _)) <- p\n    in 1", 2,
			"nothing says here whether the right side of '(...) <- ...' is a Result or a Maybe. Say it in a signature for 'f', or use 'match' instead"},
		{"a tuple", "f p =\n    let (_, b) <- Ok (p, 1)\n    in b", 3,
			"'(_, b) <- ...' passes an Err on, so what comes after it has to give a Result too, but this is Int. Should it be Ok ...?"},
		{"no in", "f x = (let println x)", 1, "this let has no 'in': write 'in', and then what the let gives"},
		{"no in after an arrow", "f x =\n    let\n        let y <- x\n        println 1\n    in 1", 3, "this let has no 'in': write 'in', and then what the let gives"},
		{"a pattern of another type", "f p =\n    let (x, y) <- Ok \"a\"\n    in Ok x", 2, "pattern type mismatch: the value is String, but the pattern matches (a, b)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkWith(nil, letImports+tt.code+"\n")
			checkError(t, err, strings.Count(letImports, "\n")+tt.line, tt.want)
		})
	}
}

// ignored is the error for a line that gives a Result or a Maybe, and unused that for another type.
func ignored(ty, bad string) string {
	return "this line gives " + ty + ", and nothing looks at it. Handle the " + bad + " with 'match', pass the " + bad + " on with _ <- ..., or ignore it with _ = ..."
}

func unused(ty string) string {
	return "this line gives " + ty + ", and nothing looks at it. A line without a name has to give (). Give it a name with x = ..., or ignore it with _ = ..."
}

func checkError(t *testing.T, err error, line int, want string) {
	t.Helper()
	if err == nil {
		t.Fatal("no error")
	}
	if d := diag.Of(err); d.Line != line || d.Msg != want {
		t.Errorf("got line %d: %s\nwant line %d: %s", d.Line, d.Msg, line, want)
	}
}

// <- is for the types of Std:Result and Std:Maybe, and a module can have a type of its own with such a name.
func TestArrowsAndOtherResults(t *testing.T) {
	const own = "import Std:Result as R\n\ntype Result a e = Ok a | Err e\n\n"
	for _, tt := range []struct {
		name, code string
		line       int
		want       string
	}{
		{"on the right side", "f p =\n    let x <- Ok 1\n    in R.Ok x", 6,
			"the right side of '<-' has to be a Result or a Maybe, but this is Result Int a, which is another type with that name. '<-' only knows the Result of Std:Result, so use 'match' here"},
		{"at the end", "f p =\n    let x <- R.Ok 1\n    in Ok x", 7,
			"'x <- ...' passes an Err on, so what comes after it has to give a Result, but this is Result Int a, which is another type with that name. '<-' only knows the Result of Std:Result"},
		{"in the signature", "f : Int -> Result Int Int\nf p =\n    let x <- R.Ok 1\n    in Ok x", 7,
			"'x <- ...' passes an Err on, so this let has to give a Result, but here it must be Result Int Int, which is another type with that name. '<-' only knows the Result of Std:Result, so use 'match' here"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkWith(nil, own+tt.code+"\n")
			checkError(t, err, tt.line, tt.want)
		})
	}
	// It works next to them, and nothing has to be imported for it
	p, err := checkWith(map[string]string{"Get": "import Std:Result (Result, Ok)\n\nexport\nget : Int -> Result Int String\nget n = Ok n\n"},
		"import Get (get)\n\ntype Result = Ok | Err\n\nf n =\n    let x <- get n\n    in get (x + 1)\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := types.SchemeToString(p.typeOf(t, "f")); got != "Int -> Result Int String" {
		t.Errorf("got %s", got)
	}
}

// The types of definitions with these lines.
func TestTypesOfLines(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"an undecided line is ()", "f g =\n    let\n        g 1\n    in 2", "(Int -> ()) -> Int"},
		{"error is a line", "f x =\n    let\n        error \"no\"\n    in x", "a -> a"},
		{"the parameter is decided later", "f g =\n    let\n        g 1\n        a = g 2\n    in a", "(Int -> ()) -> ()"},
		{"the end is still general", "f x =\n    let _ <- Just 1\n    in Just [x]", "a -> Maybe [a]"},
		{"the error stays general", "f x =\n    let y <- x\n    in Ok [y]\n\ng : Result Int e -> Result [Int] e\ng = f", ""},
		{"the let decides what the right side is", "f : (Int -> Result Int String) -> Result Int String\nf g =\n    let x <- g 1\n    in Ok x", "(Int -> Result Int String) -> Result Int String"},
		{"the line before decides", "f g =\n    let\n        _ <- readFile \"a\"\n        x <- g 1\n    in Ok [x]", "(Int -> Result a String) -> Result [a] String"},
		{"another error after mapErr", "type E = E String\n\nf : String -> Result Int E\nf p =\n    let\n        text <- mapErr E (readFile p)\n        n <- mapErr E (let t <- readFile text in Ok 1)\n    in Ok n", "String -> Result Int E"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := checkWith(nil, letImports+tt.code+"\n")
			if tt.want == "" {
				if err == nil || !strings.HasPrefix(diag.Of(err).Msg, "nothing says here") {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := types.SchemeToString(p.typeOf(t, "f")); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// The advice about <- on something unknown works.
func TestSignaturesForArrows(t *testing.T) {
	for _, code := range []string{
		"f : (Int -> Maybe a) -> Maybe a\nf g =\n    let x <- g 1\n    in Just x",
		"f n =\n    let text = show (let x <- g n in Ok (x + 1))\n    in text\n\ng : Int -> Result Int Int\ng n = if f n == \"\" then Ok 1 else Err 2",
		"import Std:List (map)\n\nf : (Int -> Maybe Int) -> [Maybe Int]\nf g = map (\\n -> let a <- g n in Just a) [1]",
		"import Std:List (foldl)\n\nf _ = foldl add (Ok 0) [1]\n\nadd : Result Int String -> Int -> Result Int String\nadd acc x = let a <- acc in Ok (a + x)",
	} {
		if _, err := checkWith(nil, letImports+code+"\n"); err != nil {
			t.Errorf("%v\nin\n%s", err, code)
		}
	}
}

// Which arm, branch or function comes first makes no difference for a line of which the type is known later.
func TestOrderOfUndecidedLines(t *testing.T) {
	for _, tt := range []struct {
		parts []string
		join  string
		start string
		end   string
	}{
		{[]string{"\n        when 0 ->\n            Err \"no\"", "\n        when 1 ->\n            let f 0 {here}\n            in Ok 1", "\n        when _ ->\n            f (n - 1)"}, "", "f n =\n    match n", ""},
		{[]string{"a n = if n == 0 then Err (b n) else Err \"\"", "b n = let a n {here}\n      in \"\"", "c n = if n == 0 then b n else c (n - 1)"}, "\n\n", "", ""},
		{[]string{"        g 1 {here}\n", "        x = g 2 + 1\n", "        println (g 3)\n"}, "", "f g =\n    let\n", "    in 0"},
	} {
		for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
			code := letImports + tt.start
			for i, j := range order {
				if i > 0 {
					code += tt.join
				}
				code += tt.parts[j]
			}
			code += tt.end + "\n"
			line := strings.Count(code[:strings.Index(code, "{here}")], "\n") + 1
			_, err := checkWith(nil, strings.Replace(code, "{here}", "", 1))
			if err == nil {
				t.Errorf("no error in\n%s", code)
			} else if d := diag.Of(err); d.Line != line || !strings.HasPrefix(d.Msg, "this line gives ") {
				t.Errorf("line %d: %s\nin\n%s", d.Line, d.Msg, code)
			}
		}
	}
}

// <- is a match, and a line that does something is a definition without a name.
func TestTreeOfLines(t *testing.T) {
	p, err := checkWith(nil, letImports+`
f p =
    let
        println p
        text <- readFile p
    in Ok text

g x =
    let (a, _) <- x
    in Just a

x : Maybe (Int, Int)
x = Nothing

h = g x

g : Maybe (a, b) -> Maybe a
`)
	if err != nil {
		t.Fatal(err)
	}
	got := treeText(p.Program.Entries[0])
	for _, want := range []string{`
let f : String -> Result String String =
    \p -> let _ : () =
        println[String]{Show String} p
    in match readFile p
        when (Ok text) -> Ok[String, String] text
        when (Err problem) -> Err[String, String] problem
`, `
let g [a, b] : Maybe (a, b) -> Maybe a =
    \x -> match x
        when (Just (a, _)) -> Just[a] a
        when Nothing -> Nothing[a]
`} {
		if !strings.Contains("\n"+got, want) {
			t.Errorf("there is no%sin\n%s", want, got)
		}
	}
}
