-- expect:
--   Ann 30 Oslo
--   Just Bob Nothing
--   Ok Ann Err none
--   Eve Oslo
--   b
--   top 1970

import Std:DateTime as DT
import Std:IO (println)
import Std:Maybe (Just, Maybe, Nothing)
import Std:Result (Result, Ok, Err)

type Home = { city : String }
type Person = { name : String, age : Int, home : Home }

ann = Person { name = "Ann", age = 30, home = Home { city = "Oslo" } }

let Person { name = first } = { ann | name = "top" }

text person =
    let
        Person { name = n, age = a, home = Home { city = c } } = person
    in "${n} ${a} ${c}"

name person = let Person { name = n } = person in n

nameOf : Maybe Person -> Maybe String
nameOf person =
    let Person { name = n } <- person in Just n

find ok =
    let
        Person {
            name = n
        } <- if ok then Ok ann else Err "none"
    in Ok n

-- A line can also start with a value of the type
nothing _ =
    let
        Person { name = "x", age = 1, home = ann.home } |> ignore
        Person {
            name = n, age = _
        } = { ann | name = "Eve" }
            |> id
        older = Person { name = "x", age = 1, home = ann.home } == ann
        _ = older
        Home { city = c } = ann.home
    in "${n} ${c}"

id x = x

ignore _ = ()

export
main _ =
    let
        println (text ann)
        println "${nameOf (Just ({ ann | name = "Bob" }))} ${nameOf Nothing}"
        println "${find true} ${find false}"
        println (nothing ())
        println (let Home { city = c } = Home { city = "b" } in c)
        DT.DateTimeParts { year = y, month = _ } = DT.toParts (DT.fromMillis 0)
        println "${first} ${y}"
    in 0
