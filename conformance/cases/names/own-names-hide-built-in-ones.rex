-- A type or trait can have the name of a built-in one or of one of the Prelude.
-- It takes its place in this module. Everything else keeps using the other one.
-- expect:
--   3 [1, 2]
--   first
--   17 17
--   greater

import Std:IO (println)

type List a = Nil | Cons a (List a)

type Ordering = First | Second

trait Show a where
    show : a -> Int

impl Show Int where
    show n = n + 10

sum : List Int -> Int
sum list =
    match list
        when Nil ->
            0
        when Cons x rest ->
            x + sum rest

name : Ordering -> String
name o =
    match o
        when First ->
            "first"
        when Second ->
            "second"

builtIn o =
    match o
        when GT ->
            "greater"
        when _ ->
            "not greater"

export
main _ =
    let
        _ = println "${sum (Cons 1 (Cons 2 Nil))} ${[1, 2]}"
        _ = println (name First)
        _ = println "${show 7} ${Int:show 7}"
        _ = println (builtIn GT)
    in 0
