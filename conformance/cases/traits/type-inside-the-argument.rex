-- The trait's type can be part of an argument, or what a function returns.
-- expect:
--   ints: 2
--   strings: 1
--   8
--   cc

import Std:IO (println)

trait Names a where
    describe : [a] -> String

impl Names Int where
    describe xs = "ints: " ++ size xs

impl Names String where
    describe xs = "strings: " ++ size xs

size xs =
    match xs
        when [] ->
            "0"
        when [_] ->
            "1"
        when _ ->
            "2"

trait Twice a where
    twice : (Int -> a) -> a

impl Twice Int where
    twice f = f 3 + f 5

impl Twice String where
    twice f = f 3 ++ f 5

export
main _ =
    let
        _ = println (describe [1, 2])
        _ = println (describe ["a"])
        _ = println "${twice (\n -> n)}"
        _ = println (twice (\_ -> "c"))
    in 0
