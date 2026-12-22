-- A line of a let can be an expression that only does something. It can go on in the next lines.
-- expect:
--   one line
--   1
--   [2, 4]
--   the text goes on
--   small
--   none
--   a comment is between them
--   in a lambda
--   in a lambda
--   in an arm
--   in a block in a block
--   after it
--   qualified
--   in parentheses
--   -2 is less than -1
--   -2 is less than -1
--   -7
--   9
--   undecided
--   only lines
--   nothing else
--   next to let
--   3

import Std:IO (println)
import Std:IO as IO
import Std:List (map)
import Std:Maybe (Maybe, Just, Nothing)

run f x =
    let
        f x
    in x

onlyLines _ =
    let
        println "only lines"
        println "nothing else"
    in 3

arm m =
    match m
        when Just text ->
            let
                println text
                again = text
            in again
        when Nothing ->
            ""

export
main _ =
    let
        println "one line"
        x = 1
        println x
        [1, 2]
            |> map (\n -> n * 2)
            |> println
        println
            ("the text"
                ++ " goes on")
        if x > 3 then
            println "large"
        else
            println "small"
        match Nothing
            when Just 1 ->
                println "one"
            when _ ->
                println "none"
        -- a comment

          -- and one that is indented further
        println "a comment is between them"

        _ = map (\_ -> let println "in a lambda" in 1) [1, 2]
        _ = arm (Just "in an arm")
        let
            let
                println "in a block in a block"
            in ()
            println "after it"
        in ()
        IO.println "qualified"
        (println "in parentheses")
        if x<-1 then println "wrong" else println "-2 is less than -1"
        if (x - 3)<-1 then println "-2 is less than -1" else println "wrong"
        -7 |> println
        println (10
        -1)
        run (\_ -> error "never runs" |> (\y -> y)) |> (\_ -> println "undecided")
        n = onlyLines ()
    in
    let println "next to let"
    in
    let println n in 0
