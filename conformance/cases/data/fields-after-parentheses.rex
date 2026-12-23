-- .name directly after a closing parenthesis reads a field of what is in the parentheses.
-- expect:
--   Ann Ann Ann 3 Oslo
--   Ann! 31 -30 true [Ann, Oslo]
--   Bob 41 {Ann}
--   Cleo Dan
--   4 7 Ann
--   Person { name = Eve, age = 30, home = Home { city = Oslo } }

import Std:IO (println)
import Std:List as L
import Std:String (length)

type Home = { city : String }
type Person = { name : String, age : Int, home : Home }
type Task = { owner : Person, title : String }
type Counter = { next : Int -> Int }

ann = Person { name = "Ann", age = 30, home = Home { city = "Oslo" } }

owner task = task.owner

-- Which record it is, only the body says
nameOf x = (id x).name

id x = x

older n person =
    { person | age = person.age + n }

counter n =
    Counter { next = \x -> x + n }

-- What f gives is only known through the second line
later f =
    let
        a = (f ()).title
        _ = (f ()).owner.age + 1
    in a

export
main _ =
    let
        task = Task { owner = ann, title = "a" }
        println "${(owner task).name} ${nameOf (Person "Ann" 1 (Home "x"))} ${(ann).name} ${length (owner task).name} ${(owner task).home.city}"
        println "${(owner task).name ++ "!"} ${(owner task).age + 1} ${-(owner task).age} ${(owner task).age == ann.age} ${[(owner task).name, (owner task).home.city]}"
        println "${({ ann | name = "Bob" }).name} ${(ann |> older 10
            |> older 1).age} {${(\t -> t.owner) task |> nameOf}}"
        println "${(Person { name = "Cleo", age = 1, home = ann.home }).name} ${(L.map (\n -> { ann | name = n }) ["Dan"] |> first).name}"
        println "${(counter 1).next 3} ${(counter ((counter 1).next 3)).next 3} ${(let t = task in t.owner).name}"
        println { (owner task) | name = "Eve" }
        _ = later (\_ -> task)
    in 0

first list =
    match list
        when [x | _] ->
            x
        when [] ->
            ann
