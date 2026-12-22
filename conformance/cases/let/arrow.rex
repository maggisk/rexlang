-- x <- e takes the value out of an Ok or a Just. On an Err or Nothing, the let ends there, and nothing after it runs.
-- expect:
--   -- all good
--   get 1
--   got 1
--   get 2
--   got 2
--   Ok (3, a)
--   -- the first line
--   get -1
--   Err no -1
--   -- the second line
--   get 1
--   got 1
--   get -5
--   Err no -5
--   -- Maybe
--   Just 3
--   Nothing
--   Nothing
--   -- only the let around it ends
--   get -1
--   Err no -1, and it goes on
--   Ok 8
--   -- next to let
--   get 4
--   Ok 5
--   -- both in one function
--   get 7
--   Ok [7, 0]
--   get 7
--   Ok [7, 5]
--   -- nested
--   get 1
--   get -2
--   Ok no -2
--   get 1
--   get 2
--   Ok 3
--   -- patterns
--   Just [1, 2, 4]

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

get : Int -> Result Int String
get n =
    let println "get ${n}"
    in
    if n<0 then
        Err "no ${n}"
    else
        Ok n

type Point = { x : Int, y : Int }

two a b =
    let
        x <- get a
        println "got ${x}"
        y <- get b
        println "got ${y}"
        sum = x + y
    in Ok (sum, "a")

both : Maybe Int -> Maybe Int -> Maybe Int
both a b =
    let
        x <- a
        y <- b
    in Just (x + y)

onlyThatLet _ =
    let
        inner =
            let
                x <- get (-1)
                println "never"
            in Ok (x + 1)
        println "${inner}, and it goes on"
        y <- Ok 8
    in Ok y

nextToLet n =
    let x <- get n in Ok (x + 1)

mixed : Maybe Int -> Result [Int] String
mixed m =
    let
        x <- get 7
        y =
            match (let v <- m in Just (v + 1))
                when Just v ->
                    v
                when Nothing ->
                    0
    in Ok [x, y]

nested a b =
    let
        x <- get a
        text =
            match (let y <- get b in Ok (x + y))
                when Ok n ->
                    "${n}"
                when Err e ->
                    e
    in Ok text

patterns : Maybe (Int, Int) -> Maybe [Int]
patterns m =
    let
        (a, b) <- m
        (Point { y = c }) <- Just (Point 3 4)
        () <- Just ()
        _ <- Just "ignored"
    in Just [a, b, c]

export
main _ =
    let
        println "-- all good"
        println (two 1 2)
        println "-- the first line"
        println (two (-1) 2)
        println "-- the second line"
        println (two 1 (-5))
        println "-- Maybe"
        println (both (Just 1) (Just 2))
        println (both Nothing (Just 2))
        println (both (Just 1) Nothing)
        println "-- only the let around it ends"
        println (onlyThatLet ())
        println "-- next to let"
        println (nextToLet 4)
        println "-- both in one function"
        println (mixed Nothing)
        println (mixed (Just 4))
        println "-- nested"
        println (nested 1 (-2))
        println (nested 1 2)
        println "-- patterns"
        println (patterns (Just (1, 2)))
    in 0
