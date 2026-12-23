-- Fields of what a function gives: the '.' comes directly after the ')'

type Person = { name : String, age : Int }
type Task = { title : String, owner : Person }

task =
    Task { title = "Write", owner = Person { name = "Ann", age = 30 } }

ownerOf t = t.owner

older person =
    { person | age = person.age + 1 }

test "field of a call" =
    assert ((ownerOf task).name == "Ann")

test "it binds like task.owner" =
    assert (show (ownerOf task).age == "30")
    assert (-(ownerOf task).age == -30)

test "any expression in parentheses" =
    assert ((task.owner |> older).age == 31)
    assert ("${(older (ownerOf task)).age}" == "31")

test "update" =
    let grown = { (ownerOf task) | age = 40 }
    assert (grown.name == "Ann")
