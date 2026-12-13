-- Where the last arm leaves the rest to ==, it would call the impl again with the same values.
-- rejects:
--   in impl Eq Shape, 'eq' uses (==) for the values that it gets
--   then Shape gets one that does that
-- shows:
--   eq a b =

import Std:IO (println)

type Shape = Circle Float | Square Int | Point

impl Eq Shape where
    eq a b =
        match (a, b)
            when (Circle x, Circle y) ->
                x - y < 0.01 && y - x < 0.01
            when _ ->
                a == b

export
main _ =
    let _ = println "${Circle 1.0 == Circle 1.001} ${Point == Point}"
    in 0
