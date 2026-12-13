package typechecker

import (
	"strings"
	"testing"

	"github.com/maggisk/rexlang/internal/diag"
)

// TestRejected checks programs that are wrong: the error, and the line it is
// on.
func TestRejected(t *testing.T) {
	tests := []struct {
		name string
		code string
		line int
		want []string
	}{
		// --- Signatures -----------------------------------------------------
		{"two variables are one", `
f : a -> b
f x = x`, 2, []string{"annotation", "'f'", "a -> b", "a and b", "same type"}},
		{"a variable is a type", `
f : a -> Int
f x = x`, 2, []string{"'f'", "lets a be any type", "Int"}},
		{"a branch", `
f : Int -> String
f n =
    if n == 0 then
        "zero"
    else
        5`, 6, []string{"'f'", "must be String", "Int"}},
		{"an arm", `
f : Int -> String
f n =
    match n
        when 0 ->
            "zero"
        when _ ->
            n`, 7, []string{"must be String", "Int"}},
		{"an element", `
f : [Float]
f =
    [ 1.5
    , 2
    ]`, 4, []string{"must be Float", "Write 2.0"}},
		{"in a recursive group", `
even : Int -> String
even n = if n == 0 then true else odd (n - 1)

odd n = if even n == "yes" then false else odd (n - 1)`, 2, []string{"'even'", "String", "Bool"}},
		{"an argument in a local function", `
import Std:List (map)

f : [Int] -> [Int]
f xs =
    let g x = x ++ ""
    in xs |> map (\x -> g x)`, 6, []string{"String", "Int"}},
		{"a missing constraint", `
import Std:Map (insert, empty)

f : k -> v -> String
f k v = show v ++ show (insert k)`, 4, []string{"no Show instance for type a -> Map k a -> Map k a, because functions cannot be shown"}},
		{"all missing constraints", `
f : Show v => k -> v -> w -> String
f k v w = show v ++ show w ++ (if compare k k == EQ then "" else "")`, 1,
			[]string{"Ord k", "Show w", "f : (Ord k, Show v, Show w) => k -> v -> w -> String"}},
		{"a missing constraint from a local function", `
f : a -> a -> String
f x y =
    let g z = show x ++ show z
    in g y`, 1, []string{"f : Show a => a -> a -> String"}},
		{"a number that is not promised", `
f : a -> a
f x = x * x`, 1, []string{"f : Num a => a -> a"}},
		{"any number is no Int", `
f : Num a => a -> a
f x = x + 1`, 2, []string{"any type of number", "Int"}},
		{"unknown trait", `
f : Shw a => a -> String
f x = show x`, 1, []string{"unknown trait 'Shw'", "Show"}},
		{"constraint on nothing", `
f : Show b => a -> a
f x = x`, 1, []string{"Show b", "a -> a"}},
		{"no definition", `
double : Int -> Int
dobule x = x + x`, 1, []string{"'double'", "no definition", "'dobule'"}},
		{"two signatures", `
f : Int
f : Float
f = 1`, 2, []string{"'f' has two signatures", "line 1"}},

		// --- Types ----------------------------------------------------------
		{"unknown type", `
f : Int -> Strng
f x = ""`, 1, []string{"unknown type 'Strng'", "'String'"}},
		{"unknown type in a type", `
type A = A Int
type T =
    { x : Intt }`, 2, []string{"unknown type 'Intt'", "'Int'"}},
		{"unknown type in an external", `
external f : Foo -> Int`, 1, []string{"unknown type 'Foo'"}},
		{"unknown type in a trait", `
trait T a where
    f : a -> Int
    g : a -> Foo`, 3, []string{"unknown type 'Foo'"}},
		{"unknown type in an impl", `
impl Show Foo where
    show _ = ""`, 1, []string{"unknown type 'Foo'"}},
		{"unknown module of a type", `
f : M.Int
f = 1`, 1, []string{"unknown type 'M.Int'", "no module is imported as M"}},
		{"missing type arguments", `
import Std:Map (Map)
f : [Map] -> Int
f _ = 1`, 2, []string{"Map takes 2 type arguments", "none", "Map k v"}},
		{"too many type arguments", `
f : Int String -> Int
f _ = 1`, 1, []string{"Int takes no type arguments"}},
		{"undeclared variable in a constructor", `
type Box b = Box a`, 1, []string{"type variable 'a'", "Box b a"}},
		{"undeclared variable in an alias", `
type alias T a = (a, b)`, 1, []string{"type variable 'b'"}},
		{"alias of itself", `
type alias A = [B]
type alias B = A`, 2, []string{"type alias A", "itself"}},
		{"an own type in place of the built-in one", `
type List a = Nil | Cons a (List a)
f : List Int
f = [1]`, 3, []string{"Main.List Int", "[Int]"}},
		{"an own type in place of the one of the Prelude", `
type Ordering = LT | EQ | GT
f : Ordering
f = compare 1 2`, 3, []string{"Main.Ordering", "Std:Prelude.Ordering"}},
		{"two types with one name", `
type A = A
type A = B`, 2, []string{"duplicate type 'A'", "line 1"}},
		{"two constructors with one name", `
type A = X Int
type B = X String`, 2, []string{"A and B", "'X'"}},
		{"two fields with one name", `
type A = { x : Int, x : String }`, 1, []string{"'x'"}},

		// --- Numbers --------------------------------------------------------
		{"Int plus Float", `
x = 3 + 1.5`, 1, []string{"Int", "Float", "3.0"}},
		{"Int variable plus Float", `
f : Int -> Float
f n = n + 1.5`, 2, []string{"toFloat"}},
		{"Int compared with Float", `
f : Float -> Bool
f x = 1 < x`, 2, []string{"Int", "Float", "1.0"}},
		{"Int as a pattern for a Float", `
f : Float -> Bool
f x =
    match x
        when 1 -> true
        when _ -> false`, 4, []string{"Float", "Int", "1.0"}},
		{"plus on strings", `
x = "a" + "b"`, 1, []string{"String", "++"}},
		{"minus on a string", `
x = -"a"`, 1, []string{"(-)", "Int and Float", "String"}},
		{"minus on a list", `
f xs =
    match xs
        when [x] -> -xs
        when _ -> xs`, 3, []string{"(-)", "[a]"}},
		{"modulo of floats", `
x = 5.0 % 2.0`, 1, []string{"(%)", "Int", "Float"}},
		{"a function for numbers", `
double x = x + x
y = double "a"`, 2, []string{"String is not a number", "Int and Float"}},
		{"an impl of Num", `
type Money = Money Int
impl Num Money where
    add a b = a`, 2, []string{"Num is built in", "Int and Float"}},

		// --- Records --------------------------------------------------------
		{"a shared field without a clue", `
type A = { name : String }
type B = { name : String }
f x =
    "" ++ x.name`, 4, []string{"ambiguous field 'name'", "A and B", "signature"}},
		{"no such field", `
type A = { name : String }
f : A -> String
f x = x.nam`, 3, []string{"'A' has no field 'nam'", "'name'"}},
		{"fields of different records", `
type A = { x : Int, a : Int }
type B = { x : Int, b : Int }
f r = r.x + r.a + r.b`, 3, []string{"A", "no field 'b'"}},
		{"a field of anything", `
type A = { x : Int }
f : a -> Int
f r = r.x`, 3, []string{"a stands for any type", "'x'"}},
		{"wrong type in an update", `
type A = { x : Int }
type B = { a : A }
f r = { r | a.x = "" }`, 3, []string{"'a.x' of B", "Int", "String"}},
		{"a field twice", `
type A = { x : Int }
a = A { x = 1, x = 2 }`, 2, []string{"'x'", "twice"}},

		// --- Patterns -------------------------------------------------------
		{"missing record value", `
type P = { active : Bool, size : Int }
f p =
    match p
        when P { active = true } -> 1`, 3, []string{"non-exhaustive", "P { active = false }"}},
		{"missing record value inside", `
import Std:Maybe (Just, Nothing)
type P = { active : Bool, size : Int }
f p =
    match p
        when (Just (P { active = true }), _) -> 1
        when (Nothing, [_]) -> 1
        when (_, []) -> 1`, 4, []string{"(Just (P { active = false }), [h|t])", "(Nothing, [_, _|_])"}},
		{"missing values at several depths", `
import Std:Maybe (Just, Nothing)
f x =
    match x
        when [(Just true)] -> 1
        when [_, _|_] -> 2`, 3, []string{"    []\n    [Nothing]\n    [(Just false)]\n"}},
		{"missing values next to literals", `
f t =
    match t
        when (1, true) -> 1
        when (2, _) -> 2
        when (0, _) -> 3`, 2, []string{"    (3, _)\n    (1, false)\n"}},
		{"missing literals", `
f s x =
    match (s, x)
        when ("", 0.0) -> 1
        when (_, 1.5) -> 2`, 2, []string{"    (\"a\", 0.0)\n    (\"\", 1.0)\n"}},
		{"many missing values", `
type T = A | B | C | D | E | F | G
f t = match t when A -> 1`, 2, []string{"    B\n    C\n    D\n    E\n    ..."}},
		{"a pattern in let that can fail", `
type P = { active : Bool }
f p =
    let (P { active = true }) = p
    in 1`, 3, []string{"does not match every value", "P { active = false }", "'match'"}},
		{"a top-level pattern that can fail", `
let (a, 1) = (1, 2)`, 1, []string{"does not match every value", "(_, 0)"}},
		{"a name twice", `
f t = match t when (a, a) -> a`, 1, []string{"'a' twice"}},
		{"too few arguments", `
import Std:Maybe (Just, Nothing)
f t =
    match t
        when Nothing -> 1
        when Just -> 2`, 5, []string{"Just has 1 argument", "none"}},

		// --- Comparing ------------------------------------------------------
		{"functions", `
f = \x -> x + 1
g = f == f`, 2, []string{"no Eq instance for type Int -> Int, because functions cannot be compared"}},
		{"values with functions", `
type Handler = Handler String (Int -> Int)
f : Handler -> [Handler] -> Bool
f a b =
    [(1, a)] < [(1, a)]`, 4, []string{"Handler has no Ord, because argument 2 of its constructor Handler is a function"}},
		{"an argument with a function", `
import Std:Maybe (Just, Nothing)
f x = Just x == Just (\y -> y)`, 2, []string{"no Eq instance for type a -> a, because functions cannot be compared"}},
		{"a function that is only known later", `
f x y =
    let same = x == y
    in if same then x 1 else y 2`, 2, []string{"no Eq instance for type a -> b, because functions cannot be compared"}},

		// --- Expressions ----------------------------------------------------
		{"an unused value that is used", `
f _ = _`, 1, []string{"not used"}},
		{"too many arguments", `
f x = x + 1
g =
    f 1
        2`, 4, []string{"'f' takes 1 argument", "given 2", "Int -> Int"}},
		{"an argument", `
import Std:List (filter)
f = [1, 2] |> filter (\x -> x + 1)`, 2, []string{"argument 1 of 'filter'", "must return Bool", "Int"}},
		{"a missing argument", `
import Std:List (map)
f : [Int] -> [Int]
f xs = map (\x -> x)`, 3, []string{"Is an argument missing?"}},
		{"infinite", `
f x =
    x x`, 2, []string{"infinite"}},
		{"a let without in", `
f x =
    let y = x`, 2, []string{"no 'in'"}},
		{"a top-level let with in", `
let x = 1 in x`, 1, []string{"no 'in'", "'x'"}},
		{"a type inside a test", `
test "t" =
    type A = A
    assert true`, 2, []string{"top level"}},
		{"in an interpolated string", `
x = """a
    ${1 + "b"}"""`, 2, []string{"(+)", "String"}},

		// --- Traits ---------------------------------------------------------
		{"a trait method that cannot be chosen", `
trait T a where
    f : Int`, 2, []string{"'f'", "mention a"}},
		{"an impl with a wrong type", `
trait T a where
    f : a -> Int
impl T String where
    f x =
        let y = 1
        in x`, 6, []string{"impl T String", "'f'", "must be Int", "String"}},
		{"an impl that needs more than the trait promises", `
trait T a where
    f : a -> b -> String
impl T Int where
    f _ b = show b`, 4, []string{"Show b", "trait T"}},
		{"an impl for some lists", `
trait T a where
    f : a -> Int
impl T (List Int) where
    f _ = 1`, 3, []string{"impl T [a]"}},
		{"an impl for an alias", `
type alias Name = String
trait T a where
    f : a -> Int
impl T Name where
    f _ = 1`, 4, []string{"type alias", "String"}},
		{"two impls", `
trait T a where
    f : a -> Int
impl T Int where
    f _ = 1
impl T Int where
    f _ = 2`, 5, []string{"duplicate impl of T for Int", "line 3"}},
		{"what an impl needs of every argument", `
type Alt a b = End | Step a (Alt b a)

impl Show (Alt a b) where
    show x =
        match x
            when End -> ""
            when Step v rest -> show v ++ show rest

f = show (Step 1 (Step (\x -> x) End))`, 9, []string{"no Show instance for type a -> a"}},
		{"what impls that use each other need", `
type Tree a = Node a (Forest a)
type Forest a = Forest [Tree a]

impl Show (Tree a) where
    show t = match t when Node v f -> show v ++ show f

impl Show (Forest a) where
    show f = match f when Forest ts -> all ts

all ts = show ts

f = all [Node (\x -> x) (Forest [])]`, 12, []string{"no Show instance for type a -> a"}},

		{"what impls that use each other need, whatever was asked first", `
type Expr a = Lit a | One (Stmt a) | Do (Block a)
type Stmt a = Run (Expr a)
type Block a = Block (Stmt a)
type Secret = Secret

impl Show (Expr a) where
    show e =
        match e
            when One s -> show s
            when Do b -> show b
            when Lit x -> show x

impl Show (Stmt a) where
    show s = match s when Run e -> show e

impl Show (Block a) where
    show b = match b when Block s -> show s

example = show (Lit 1)

wrong = show (Block (Run (Lit secret)))

secret : Secret -> Int
secret _ = 1`, 21, []string{"no Show instance for type Secret -> Int"}},
		{"what a helper of an impl needs", `
type Tree a = Leaf | Node (Tree a) a (Tree a)

impl Show (Tree a) where
    show t = showTree t

showTree t =
    match t
        when Leaf -> "."
        when Node l x r -> show l ++ show x ++ show r

f : Tree b -> String
f t = showTree t`, 11, []string{"f : Show b => Tree b -> String"}},
		{"a trait without an impl, deep inside", `
type Box a = Box a

impl Show (Box a) where
    show b = text b

text b = match b when Box x -> inner x

inner x =
    show x ++
        show (Box (\y -> y))`, 10, []string{"no Show instance for type a -> a"}},
		{"a definition with the name of a trait method", `
trait Sh a where
    sh : a -> String
sh x = "def"`, 3, []string{"'sh'", "trait Sh", "line 2"}},
		{"an external with the name of a trait method", `
external sh : Int -> Int
trait Sh a where
    sh : a -> String`, 1, []string{"'sh'", "trait Sh", "line 3"}},

		// --- Constants and main ---------------------------------------------
		{"a constant from itself", `
x = x + 1`, 1, []string{"x -> x"}},
		{"constants from each other", `
y = x + 1
x = y + 1`, 1, []string{"y -> x -> y"}},
		{"a constant from a function that uses it", `
f : Int -> Int
f n = g (x + n)
g n = n
x = f 1`, 4, []string{"x is defined through itself", "x -> f -> x"}},
		{"a constant from itself inside a function", `
type Parser = Parser (Int -> Int)
run p n =
    match p
        when Parser f -> f n
down = Parser (\n -> if n == 0 then 0 else run down (n - 1))`, 5, []string{"the constant down is defined through itself: down -> down", "not even inside a function", "down _ = ...", "down ()"}},
		{"a list of itself", `
import Std:List (map)
xs = 1 :: map (\x -> x + 1) xs`, 2, []string{"xs -> xs"}},
		{"a pattern from itself", `
f _ = b
let (a, b) = (1, f ())`, 2, []string{"(a, b) is defined through itself", "(a, b) -> f -> b -> (a, b)"}},
		{"a local constant from itself", `
f y =
    let rec x = g 1
        and g n = x + n
    in x`, 2, []string{"x -> g -> x"}},
		{"main that is no function", `
x = 1
main = error "x"`, 2, []string{"main has to be a function"}},
		{"main with another type", `
main x = x ++ ""`, 1, []string{"main must have type List String -> Int", "String -> String"}},
		{"main with another type in its signature", `
main : Int -> Int
main x = x`, 2, []string{"main must have type List String -> Int", "Int -> Int"}},

		// --- Actors ---------------------------------------------------------
		{"an actor for two types", `
import Std:Process (spawn, send, receive)
sink = spawn \me ->
    let _ = receive me
    in ()
a = send sink 1
b = send sink "x"`, 6, []string{"must be Int", "String"}},
		{"an actor for two types behind functions", `
import Std:Process (Pid, spawn, send, receive, call)

type Msg a = Set a | Get (Pid a)

start _ =
    let pid = spawn \me ->
        let rec loop state =
            match receive me
                when Set v -> loop v
                when Get r ->
                    let _ = send r state
                    in loop state
        in loop (receive (spawn \_ -> ()))
    in (\v -> send pid (Set v), \_ -> call pid (\r -> Get r))

let (set, get) = start ()
a = set "x"
b = get () + 1`, 18, []string{"String"}},
		{"an actor for two types from a method that is not known yet", `
import Std:Process (Pid, send)
type Cell b = Cell (Pid b)
trait Maker a where
    make : a -> Cell b
unwrap c = match c when Cell p -> p
bad : Maker a => a -> (Pid String, Pid Int)
bad m =
    let c = make m
    in (unwrap c, unwrap c)`, 9, []string{"Cell Int", "Cell String"}},
		{"an actor for two types from a function that uses such a method", `
import Std:Process (Pid, send)
trait Maker a where
    make : a -> Pid b
start m = make m
bad : Maker a => a -> (Pid String, Pid Int)
bad m =
    let c = start m
    in (c, c)`, 8, []string{"Pid Int", "Pid String"}},
		{"an actor for two types from an impl for a type that holds one", `
import Std:Process (Pid, spawn)
type Opt b = None | Some (Pid b)
trait Renew a where
    renew : a -> a
impl Renew (Opt b) where
    renew _ = Some (spawn \_ -> ())
twice : (Opt String, Opt Int)
twice =
    let c = renew None
    in (c, c)`, 10, []string{"Opt String", "Opt Int"}},
		{"an actor for two types, two impls and a helper away", `
import Std:Process (Pid, spawn)
type Opt b = None | Some (Pid b)
type Box a = Box a
trait Renew a where
    renew : a -> a
impl Renew (Opt b) where
    renew _ = Some (spawn \_ -> ())
impl Renew (Box a) where
    renew box = match box when Box x -> Box (renew x)
boxed x = renew (Box x)
twice : (Box (Opt String), Box (Opt Int))
twice =
    let c = boxed None
    in (c, c)`, 14, []string{"Opt String", "Opt Int"}},
		{"an actor that is passed to a function", `
import Std:Process (Pid, spawn, send, receive)
withActor : (Pid a -> b) -> b
withActor f = f (spawn \me -> let _ = receive me in ())
pid = withActor (\p -> p)
a = send pid "text"
b = send pid 1`, 6, []string{"Int"}},
		{"an actor that is passed to a function without a signature", `
import Std:Process (spawn, send, receive)
withActor f = f (spawn \me -> let _ = receive me in ())
pid = withActor (\p -> p)
a = send pid "text"
b = send pid 1`, 5, []string{"Int"}},
		{"an actor that a function may return", `
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (Pid, spawn)
withActor : (Pid a -> b) -> Maybe b
withActor f = Just (f (spawn \_ -> ()))
pid = withActor (\p -> p)
two : (Maybe (Pid Int), Maybe (Pid String))
two = (pid, pid)`, 7, []string{"Pid String"}},
		{"only the sending side of an actor", `
import Std:Process (spawn, send)
withSender : ((a -> ()) -> b) -> b
withSender f =
    let pid = spawn \_ -> ()
    in f (send pid)
put = withSender (\p -> p)
a = put 1
b = put "x"`, 8, []string{"String"}},
		{"an external that passes a cell to a function", `
external type Cell a
external withCell : a -> (Cell a -> b) -> b
cell = withCell [] (\c -> c)
two : (Cell [Int], Cell [String])
two = (cell, cell)`, 5, []string{"Cell [String]"}},
		{"an external that passes a cell to a function in a type", `
external type Cell a
type User a b = User (Cell a -> b)
external use : User a b -> b
cell = use (User (\c -> c))
two : (Cell Int, Cell String)
two = (cell, cell)`, 6, []string{"Cell String"}},
		{"an external that passes a function on a cell to a function", `
external withSetter : ((a -> ()) -> b) -> b
set = withSetter (\s -> s)
a = set 1
b = set "x"`, 4, []string{"String"}},
		{"a trait method that passes an actor to a function", `
import Std:Process (Pid, spawn)
type Msg b = Msg b
trait Maker a where
    with : a -> (Pid (Msg b) -> c) -> c
bad : Maker a => a -> (Pid (Msg String), Pid (Msg Int))
bad m =
    let c = with m (\p -> p)
    in (c, c)`, 8, []string{"Pid (Msg Int)", "Pid (Msg String)"}},
		{"the same with an impl", `
import Std:Process (Pid, spawn)
trait Maker a where
    with : a -> (Pid b -> c) -> c
impl Maker Int where
    with _ f = f (spawn \_ -> ())
bad : (Pid String, Pid Int)
bad =
    let c = with 1 (\p -> p)
    in (c, c)`, 9, []string{"Pid Int", "Pid String"}},
		{"a function that comes with an actor inside", `
import Std:Process (spawn)
log : String -> ()
log _ =
    let _ = spawn \_ -> ()
    in ()
describe =
    let _ = log "x"
    in \x -> x
a = (describe 1, describe "x")`, 9, []string{"Int", "String"}},
		{"an actor in an impl that has little to do with the definition", `
import Std:List (map)
import Std:Random (randomInt)
type Dice = Dice
impl Show Dice where
    show _ = "dice ${randomInt 1 6}"
type Coin = Coin
impl Show Coin where
    show _ = "coin ${randomInt 0 1}"
showAll : Show a => [a] -> [String]
showAll = map show`, 9, []string{"'showAll'", "something that uses one (through the impl Show Dice), and", "write out its parameters"}},
		{"an actor in an impl and one that the definition starts", `
import Std:Process (spawn)
import Std:Random (randomInt)
type Dice = Dice
impl Show Dice where
    show _ = "dice ${randomInt 1 6}"
label : Show a => a -> String
label =
    let
        f = \x -> show x
        _ = spawn (\_ -> ())
    in f`, 6, []string{"'label'", "something that uses one, and"}},
		{"the same, a function and another impl away", `
import Std:Random (randomInt)
type Dice = Dice
type Cup a = Cup a
impl Show (Cup a) where
    show c =
        match c
            when Cup x -> "cup of ${label x}"
impl Show Dice where
    show _ = "dice ${randomInt 1 6}"
label : Show a => a -> String
label x = show x
labels : Show a => a -> (a, String)
labels = (\f -> \x -> (x, f x)) label`, 12, []string{"'labels'", "through the impl Show Dice"}},
		{"an operator whose impl starts an actor", `
import Std:Process (spawn)
type Box = Box
impl Eq Box where
    eq _ _ =
        let _ = spawn \_ -> ()
        in true
isBox : Box -> Bool
isBox b = b == Box
pick = if isBox Box then \x -> x else \x -> x
a = (pick 1, pick "x")`, 10, []string{"Int", "String"}},
		{"the same without a function in between", `
import Std:Process (spawn)
type Box = Box
impl Eq Box where
    eq _ _ =
        let _ = spawn \_ -> ()
        in true
pick = if Box == Box then \x -> x else \x -> x
a = (pick 1, pick "x")`, 8, []string{"Int", "String"}},
		{"and for a string", `
import Std:Process (spawn)
type Box = Box
impl Show Box where
    show _ =
        let _ = spawn \_ -> ()
        in "box"
pick = match "${Box}"
    when _ -> \x -> x
a = (pick 1, pick "x")`, 9, []string{"Int", "String"}},
		{"a string whose impl starts an actor", `
import Std:Process (spawn)
type Box = Box
impl Show Box where
    show _ =
        let _ = spawn \_ -> ()
        in "box"
name : Box -> String
name b = "a ${b}"
pick = match name Box
    when _ -> \x -> x
a = (pick 1, pick "x")`, 11, []string{"Int", "String"}},
		{"an actor of an impl, created between two arguments", `
import Std:Process (Pid, spawn)
trait D a where
    d : a -> Int -> Pid b
impl D Int where
    d n =
        let c = spawn \_ -> ()
        in \_ -> c`, 5, []string{"impl D Int", "'d'", "before it has all its arguments", "b can be any type"}},
		{"an actor of an impl that keeps it in a function", `
import Std:Process (spawn)
trait Swap t where
    swap : t -> b -> b
keeper : () -> b -> b
keeper _ =
    let _ = spawn \_ -> ()
    in \x -> x
impl Swap Int where
    swap _ = keeper ()`, 9, []string{"impl Swap Int", "'swap'", "before it has all its arguments", "b can be any type"}},
		{"an actor of an impl that all uses would share", `
import Std:Process (Pid, spawn)
type Foo = Foo
trait D a where
    d : a -> Pid b
impl D Foo where
    d =
        let c = spawn \_ -> ()
        in \_ -> c`, 6, []string{"impl D Foo", "'d'", "before it has all its arguments", "b can be any type"}},
		{"an external that hides a cell in a type", `
external type Cell a
type Ref a = Ref (Cell a)
external newRef : a -> Ref a
two =
    let r = newRef (error "")
    in (r, r)
f : (Ref Int, Ref String)
f = two`, 8, []string{"Ref Int", "Ref String"}},
		{"an external that returns the number of a cell", `
type Ref a = Ref Int
external newRef : a -> Ref a
ref = newRef []
refs : (Ref [Int], Ref [String])
refs = (ref, ref)`, 5, []string{"Ref [Int]", "Ref [String]"}},
		{"the same next to a value", `
type Ref a = Ref Int
type Box a = Box a (Ref a)
external newBox : a -> Box a
box = newBox []
boxes : (Box [Int], Box [String])
boxes = (box, box)`, 6, []string{"Box [Int]", "Box [String]"}},
		{"comparing a type that grows and contains functions", `
type Grow a = End | Grow a (Grow (a -> a))
same : Grow Int -> Bool
same g = g == g`, 3, []string{"Grow Int has no Eq, because argument 2 of its constructor Grow contains a function"}},
		{"an external that passes a list of cells to a function", `
external type Cell a
external withCells : a -> ([Cell a] -> b) -> b
cells = withCells [] (\c -> c)
two : ([Cell [Int]], [Cell [String]])
two = (cells, cells)`, 5, []string{"Cell [Int]", "Cell [String]"}},
		{"an external that returns functions on a cell", `
external newRef : a -> (() -> a, a -> ())
store = newRef []
f =
    let (get, set) = store
    in (set [1], set ["a"])`, 5, []string{"String"}},
		{"an external that is one cell", `
external type Cell a
external shared : Cell a`, 2, []string{"'shared'", "Cell a", "one value"}},
		{"a signature that promises too much of an actor", `
import Std:Process (spawn, Pid)
sink : Pid a
sink = spawn \_ -> ()`, 2, []string{"'sink'", "one type"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := typecheck(strings.TrimPrefix(tt.code, "\n"))
			if err == nil {
				t.Fatal("accepted")
			}
			d := diag.Of(err)
			if d.Line != tt.line {
				t.Errorf("reported on line %d, want %d", d.Line, tt.line)
			}
			for _, want := range tt.want {
				if !strings.Contains(d.Msg, want) {
					t.Errorf("does not mention %q", want)
				}
			}
			if t.Failed() {
				t.Log(d.Msg)
			}
		})
	}
}

// TestErrorInImportedModule checks that an error says which file it is in.
// When two things share a name, messages say which one they are about.
func TestMessagesSayWhichOne(t *testing.T) {
	library := map[string]string{
		"Pages/A":  "export type Model = { n : Int }\n\nexport type Msg = Click Int | Other\n",
		"Pages/B":  "export type Model = { n : String }\n\nexport type Msg = Click Int | Other\n",
		"Lib":      "export trait Show a where\n    show : a -> Int\n\nimpl Show Int where\n    show x = x\n",
		"Describe": "export\ndescribe x = show x\n\nexport\nless a b = compare a b\n",
	}
	for _, tt := range []struct{ name, code, want string }{
		{"records with one field", `
import Pages.A as A
import Pages.B as B
f m = m.n`, "the record types Pages.A.Model and Pages.B.Model have it"},
		{"traits with one method", `
import Lib as L
x = Int:show 1`, "traits Lib.Show and Std:Prelude.Show both define 'show'"},
		{"trait that is hidden", `
import Describe (describe)
trait Show a where
    show : a -> Int
type Model = Mine
f : Model -> Int
f _ = 1
x = describe f`, "no Std:Prelude.Show instance for type Model -> Int"},
		{"trait in scope", `
trait Show a where
    show : a -> Int
type Model = Mine
x = show Mine`, "no Show instance for type Model"},
		{"type that is hidden", `
import Pages.A as A
trait Size a where
    size : a -> Int
type Model = Mine
x = size (A.Model 1)`, "no Size instance for type Pages.A.Model"},
		{"own Int", `
type Int = One
x = One + One`, "(+) works on built-in Int and Float, but this is Main.Int"},
		{"own Int where the built-in one is", `
type Int = One
trait Size a where
    size : a -> Bool
x = size 1.5
y = size 1`, "no Size instance for type Float"},
		{"own Bool", `
type Bool = Yes
x = if Yes then 1 else 2`, "if condition must be built-in Bool, got Main.Bool"},
		{"own Ord", `
trait Ord a where
    rank : a -> Int
x = (\y -> y) < (\y -> y)`, "no Std:Prelude.Ord instance for type a -> a"},
		{"main with an own Int", `
type Int = One
main _ = One`, "main must have type List String -> built-in Int, got a -> Int"},
		{"missing pattern", `
import Pages.A as A
import Pages.B (Msg, Click, Other)
f : (A.Msg, Msg) -> Float
f m =
    match m
        when (A.Click _, _) -> 1.0
        when (_, Click _) -> 2.0`, "(A.Other, Other)"},
		{"missing pattern with a name for the module", `
import Pages.A as X
f m =
    match m
        when X.Click _ -> 1`, "\n    X.Other\n"},
		{"suggested signature", `
import Lib as L
import Pages.A as X
type Model = Mine
f : a -> X.Model -> Model -> Int
f a _ _ = L.show a`, "needs L.Show a, but its signature does not say so. Change the signature to:\n\n    f : L.Show a => a -> X.Model -> Model -> Int"},
		{"in a test", `
import Pages.A as X
test "t" =
    import Pages.B (Model)
    assert (X.Model 1 == 2)`, "Pages.A.Model"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkWith(library, strings.TrimPrefix(tt.code, "\n"))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("want %q, got %v", tt.want, err)
			}
		})
	}
}

func TestErrorInImportedModule(t *testing.T) {
	source := "export\nlabel : Int -> String\nlabel n =\n    n\n"
	library := map[string]string{"Broken": source}
	_, err := checkWith(library, "\n\n\n\n\nimport Broken (label)\n")
	if d := diag.Of(err); err == nil || d.Line != 4 || d.Source != "    n" || d.File != "src/Broken.rex" {
		t.Errorf("got %#v", err)
	}
}

// A type that only its module can finish must not be left open for others.
func TestExportedActorNeedsItsType(t *testing.T) {
	module := "import Std:Process (spawn)\n\nexport\nsink = spawn \\_ -> ()\n"
	library := map[string]string{
		"Open":     module,
		"Indirect": "import Std:Process (spawn)\n\nworker = spawn \\_ -> ()\n\nexport\nsink = worker\n",
		"Pattern":  "import Std:Process (spawn)\n\nexport\nlet (sink, size) = (spawn (\\_ -> ()), 1)\n",
		"Closed":   strings.NewReplacer("sink =", "sink : Pid Int\nsink =", "(spawn)", "(Pid, spawn)").Replace(module),
		"Used":     module + "\nfirst = send sink 1\n\nimport Std:Process (send)\n",
	}
	for name, want := range map[string]string{
		"Open":     "'sink' is not fully known",
		"Indirect": "'sink' is not fully known",
		"Pattern":  "'sink' is not fully known",
		"Closed":   "",
		"Used":     "",
	} {
		_, err := checkWith(library, "import "+name+" (sink)\n")
		switch {
		case want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Two modules each number their variables. One that was left open in the first
// must not be taken for one of the second.
func TestOpenTypesOfOtherModulesStayOpen(t *testing.T) {
	library := map[string]string{
		"Store": "import Std:Process (spawn, send)\n\nworker = spawn \\_ -> ()\n\nexport\nfirst _ = send worker\n",
	}
	if _, err := checkWith(library, "import Store (first)\n\nput = first ()\na = put 1\nb = put \"x\"\n"); err == nil {
		t.Error("accepted")
	} else if !strings.Contains(err.Error(), "'first' is not fully known") {
		t.Errorf("got %v", err)
	}
}

// TestImplsOfOtherModules covers impls that only matter for a module together
// with those of another one.
func TestImplsOfOtherModules(t *testing.T) {
	const traits = `
export trait Renew t where
    renew : t -> t

export trait Refresh t where
    refresh : t -> t

export type Wrap a = Wrap a

impl Refresh (Wrap a) where
    refresh w =
        match w
            when Wrap x ->
                Wrap (renew x)
`
	const maker = `
import Std:Process (Pid, spawn, send)
import Traits (Renew, renew)

export type Opt b = None | Some (Pid b)

impl Renew (Opt b) where
    renew _ = Some (spawn \_ -> ())

export
put : Opt b -> b -> ()
put o v =
    match o
        when Some p ->
            send p v
        when None ->
            ()
`
	const games = `
import Std:Random (randomInt)

export type Dice = Dice
export type Coin = Coin

impl Show Dice where
    show _ = "dice ${randomInt 1 6}"

impl Show Coin where
    show _ = "coin ${randomInt 0 1}"
`
	tests := []struct {
		name, code string
		line       int
		want       []string
	}{
		{"an actor of an impl that another impl uses", `
import Maker (Opt, None)
import Traits (refresh, Wrap)

actor = refresh (Wrap None)
two : (Wrap (Opt Int), Wrap (Opt String))
two = (actor, actor)`, 6, []string{"Int", "String"}},
		{"an actor of an impl that only a test knows", `
import Traits (renew)

again x = renew x

test "t" =
    import Maker (None, put)
    let actor = again None
    let _ = put actor 1
    let _ = put actor "text"
    assert true`, 9, []string{"Int", "String"}},
		{"a local function before the import of the impl", `
import Traits (Renew, renew)

type Box a = Box a

impl Renew (Box a) where
    renew b =
        match b
            when Box x ->
                Box (renew x)

unbox b =
    match b
        when Box x ->
            x

test "t" =
    let local = \x -> unbox (renew (Box x))
    import Maker (None, put)
    let actor = local None
    let _ = put actor 1
    let _ = put actor "text"
    assert true`, 21, []string{"Int", "String"}},
		{"an actor in one of two imported impls", `
import Games (Coin, Dice)
import Std:List (map)

showAll : Show a => [a] -> [String]
showAll = map show`, 4, []string{"through the impl Show Coin"}},
		{"a name before its import", `
test "t" =
    let _ = put None 1
    import Maker (None, put)
    assert true`, 2, []string{"put"}},
		{"an impl that a test imports for another type of the same name", `
type Box a = Box a

impl Show (Box a) where
    show b =
        match b
            when Box x ->
                show x

bad = show (Box (\x -> x))

test "t" =
    import Boxes (Box)
    assert true`, 9, []string{"Show"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			library := map[string]string{
				"Traits": traits,
				"Maker":  maker,
				"Games":  games,
				"Boxes":  "export type Box a = Box a\n\nimpl Show (Box a) where\n    show _ = \"box\"\n",
			}
			_, err := checkWith(library, strings.TrimPrefix(tt.code, "\n"))
			if err == nil {
				t.Fatal("accepted")
			}
			if d := diag.Of(err); d.Line != tt.line {
				t.Errorf("not on line %d: %#v", tt.line, err)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("does not mention %q: %v", want, err)
				}
			}
		})
	}
}

// TestImplsWrittenLater covers a module that uses a trait for any type, while the
// impl is in another module. One of the two has to be rejected if the impl could
// hand out an actor for two types.
func TestImplsWrittenLater(t *testing.T) {
	const start = `
import Std:Process (Pid, spawn, send)

type Here = Here

start : () -> Pid b
start _ = spawn \_ -> ()
`
	tests := []struct {
		name, method string // method is the type of m
		use          string // in the module of the trait, for any t
		impl         string
		where        string // the module that is rejected, or "" for none
	}{
		{"hands out an actor", "t -> Pid b",
			`let p = m t in (send p 1, send p "")`, `\_ -> start ()`, "Trait"},
		{"passes it to a function", "t -> (Pid b -> c) -> c",
			`let p = m t (\p -> p) in (send p 1, send p "")`, `\_ f -> f (start ())`, "Trait"},
		{"passes it to a function, with a function in between", "t -> ((b -> ()) -> c) -> c",
			`let s = m t (\s -> s) in (s 1, s "")`, `\_ f -> f (send (start ()))`, "Trait"},
		{"keeps it in a function", "t -> b -> b",
			`let f = m t in (f 1, f "")`, `\_ -> let p = start () in \x -> let _ = send p x in x`, "Main"},
		{"keeps it between two arguments", "t -> Int -> b -> b",
			`let f = m t 1 in (f 1, f "")`, `\_ n -> let p = start () in \x -> let _ = send p x in x`, "Main"},
		{"keeps it before the first argument", "t -> b -> b",
			`let f = m t in (f 1, f "")`, `let p = start () in \_ x -> let _ = send p x in x`, "Main"},
		{"starts one for every use", "t -> b -> b",
			`let f = m t in (f 1, f "")`, `\_ x -> let _ = send (start ()) x in x`, ""},
		{"starts one for another type", "t -> b -> b",
			`let f = m t in (f 1, f "")`, `\_ -> let p = start () in let _ = send p 1 in \x -> x`, "Main"},
		{"has nothing to do with actors", "(Int -> b -> b) -> b -> t -> b",
			`let count = m (\_ n -> n + 1) 0 in (count t, m (\_ s -> s ++ "a") "" t)`, `\f b _ -> f 1 b`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			library := map[string]string{
				"Trait": "import Std:Process (Pid, send)\n\nexport trait T t where\n    m : " + tt.method +
					"\n\nexport\nuse t = " + tt.use + "\n",
			}
			_, err := checkWith(library, "import Trait (T, m, use)\n"+start+"\nimpl T Here where\n    m = "+tt.impl+"\n\nboth = use Here\n")
			where := ""
			if err != nil {
				where = strings.TrimSuffix(strings.TrimPrefix(diag.Of(err).File, "src/"), ".rex")
			}
			if where != tt.where {
				t.Errorf("rejected in %q, want %q: %v", where, tt.where, err)
			}
		})
	}
}
