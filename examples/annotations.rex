-- Type annotations

double : Int -> Int
double x = x * 2

identity : a -> a
identity x = x

greet : String -> String
greet name = "Hello, ${name}!"

test "annotated functions" =
    assert (double 21 == 42)
    assert (identity "hello" == "hello")
    assert (identity 42 == 42)
    assert (greet "Rex" == "Hello, Rex!")

-- What an annotation says is known inside the body: u is a User, so u.name is
-- the name of a user and not of a pet.
type User = { name : String, age : Int }

type Pet = { name : String, kind : String }

greetUser : User -> String
greetUser u = greet u.name

-- An annotation says which traits it needs.
quoted : Show a => a -> String
quoted x = "'${show x}'"

test "annotations guide the body" =
    assert (greetUser (User { name = "Ann", age = 30 }) == "Hello, Ann!")
    assert (quoted 1 == "'1'")
    assert (quoted "a" == "'a'")
