-- parse and initial have no argument of type a. The impl follows from the type
-- that is expected of the result.
-- expect:
--   1 true
--   6
--   7 none

import Std:IO (println)

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse s =
        if s == "one" then
            1
        else
            2

impl Parse Bool where
    parse s = s == "yes"

trait Initial a where
    initial : a

impl Initial Int where
    initial = 7

impl Initial String where
    initial = "none"

number : String -> Int
number s = parse s

agrees : String -> Bool
agrees s = parse s

firstNumber : Int
firstNumber = initial

firstName : String
firstName = initial

export
main _ =
    let
        _ = println "${number "one"} ${agrees "yes"}"
        _ = println "${5 + parse "one"}"
        _ = println "${firstNumber} ${firstName}"
    in 0
