-- Arms with alternatives that ask for the same constructors as other arms, in an order that matters.
-- expect:
--   [zero, red, red or green, red or green, blue, dot]
--   [a, b, b, c, d]
--   [1, 1, 2, 3, 3]
-- warns:
--   unreachable alternative 1: what comes before it
--   unreachable alternative 3: what comes before it
import Std:IO (println)
import Std:List (map)

type Shape = Red Int | Green Int | Blue Int | Dot

name shape =
    match shape
        when Red 0 ->
            "zero"
        when Red 1 ->
            "red"
        when Red _ | Green _ ->
            "red or green"
        when Blue _ ->
            "blue"
        when Dot ->
            "dot"

number n =
    match n
        when 1 ->
            "a"
        when 1 | 2 | 3 ->
            "b"
        when 3 | 4 ->
            "c"
        when _ ->
            "d"

pair p =
    match p
        when (Red _ | Green _, true) ->
            1
        when (Red 5 | Blue _ | Dot, _) ->
            2
        when _ ->
            3

main _ =
    let
        println (map name [Red 0, Red 1, Red 2, Green 0, Blue 0, Dot])
        println (map number [1, 2, 3, 4, 5])
        println (map pair [(Red 5, true), (Green 1, true), (Red 5, false), (Red 1, false), (Green 0, false)])
    in 0
