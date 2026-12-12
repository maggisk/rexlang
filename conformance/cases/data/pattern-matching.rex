-- expect:
--   empty
--   one 1
--   starts with 1 2, 1 more
--   hello!
--   ten
--   yes
--   leaf 3

import Std:IO (println)
import Std:List (length)
import Std:Maybe (Just, Nothing)

type Tree = Leaf Int | Node Tree Tree

list xs =
    match xs
        when [] ->
            "empty"
        when [x] ->
            "one ${x}"
        when [a, b | rest] ->
            "starts with ${a} ${b}, ${length rest} more"

word s =
    match s
        when "hello" ->
            "hello!"
        when _ ->
            "?"

number n =
    match n
        when 0 ->
            "zero"
        when 10 ->
            "ten"
        when _ ->
            "other"

flag b =
    match b
        when true ->
            "yes"
        when false ->
            "no"

leftmost t =
    match t
        when Leaf n ->
            "leaf ${n}"
        when Node (Leaf n) _ ->
            "leaf ${n}"
        when Node left _ ->
            leftmost left

export
main _ =
    let
        _ = println (list [])
        _ = println (list [1])
        _ = println (list [1, 2, 3])
        _ = println (word "hello")
        _ = println (number 10)
        _ = println (flag true)
        _ = println (leftmost (Node (Node (Leaf 3) (Leaf 4)) (Leaf 5)))
    in 0
