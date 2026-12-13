-- println writes what show gives, and returns what it got.
-- expect:
--   a
--   1
--   2.0
--   ()
--   [a, b]
--   Card { id = 1 }
--   2cm
--   [2cm]
--   <function>
--   1
--   2
--   [1, 2]
--   start
--   start
--   Card { id = 1 } a

import Std:IO (println)
import Std:List (map)
import Std:String (toString)

type Card = { id : Int }

type Length = Cm Int

impl Show Length where
    show l =
        match l
            when Cm n ->
                "${n}cm"

type Handler = Handler (Int -> Int)

impl Show Handler where
    show handler =
        match handler
            when Handler _ ->
                "<function>"

traced : Show a => String -> a -> a
traced text x =
    let _ = println text
    in x

export
main _ =
    let
        _ = println "a"
        _ = println 1
        _ = println 2.0
        _ = println ()
        _ = println ["a", "b"]
        _ = println (Card 1)
        _ = println (Cm 2)
        _ = println [Cm 2]
        _ = println (Handler (\x -> x))
        _ = [1, 2] |> map println |> println
        _ = println (toString (traced "start" (Card 1)) ++ " " ++ traced "start" "a")
    in 0
