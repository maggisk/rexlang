-- expect:
--   minus one, zero, one, smallest, other
--   [low, zero, zero, high, tiny, many, other]
--   both first second neither
--   starts minus two, one minus one, 1 other
--   debt nothing deep plain
--   below same

import Std:IO (println)
import Std:List (map)
import Std:Maybe (Just, Maybe, Nothing)
import Std:String (join)

type Account = { name : String, balance : Int }
type Shape = Dot | At Int Float

int n =
    match n
        when -1 -> "minus one"
        when 0 -> "zero"
        when 1 -> "one"
        when -9223372036854775808 -> "smallest"
        when _ -> "other"

float x =
    match x
        when -1.5 ->
            "low"
        when -0.0 ->
            "zero"
        when 1.5 ->
            "high"
        when -1e-7 ->
            "tiny"
        when -1e+21 ->
            "many"
        when _ ->
            "other"

pair p =
    match p
        when (-1, -2.5) ->
            "both"
        when (-1, _) ->
            "first"
        when (_, -2.5) ->
            "second"
        when _ ->
            "neither"

list xs =
    match xs
        when [-1] ->
            "minus one"
        when [-2 | rest] ->
            "starts minus two, ${list rest}"
        when [n, -1] ->
            "one ${list [-1]}, ${n}"
        when _ ->
            "other"

account a =
    match a
        when Account { balance = -10 } ->
            "debt"
        when _ ->
            "nothing"

shape s =
    match s
        when Just (At (-1) (-0.5)) ->
            "deep"
        when Just (At -- a comment
            (-1) _) ->
            "half"
        when _ ->
            "plain"

sign x =
    let
        text =
            match x
                when -1 ->
                    "below"
                when _ ->
                    "same"
        -1 |> int |> ignore
    in text

ignore _ = ()

export
main _ =
    let
        [-1, 0, 1, -9223372036854775807 - 1, -2] |> map int |> join ", " |> println
        println (map float [-1.5, 0.0, -0.0, 1.5, -0.0000001, -1000000000000000000000.0, 1000000000000000000000.0])
        println "${pair (-1, -2.5)} ${pair (-1, 2.5)} ${pair (1, -2.5)} ${pair (1, 2.5)}"
        println "${list [-2, 1, -1]} ${list [2]}"
        println "${account (Account { name = "a", balance = -10 })} ${account (Account { name = "a", balance = 10 })} ${shape (Just (At (-1) (-0.5)))} ${shape (Just Dot)}"
        println "${sign (-1)} ${sign 1}"
    in 0
