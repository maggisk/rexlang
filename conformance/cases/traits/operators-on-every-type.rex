-- Each line has ==, !=, <, >, <= and >= for two values, and then for one value with itself.
-- expect:
--   false true true false true false | true false false false true true
--   false true false true false true | true false false false true true
--   false true true false true false | true false false false true true
--   false true false true false true | true false false false true true
--   false true true false true false | true false false false true true
--   false true false true false true | true false false false true true
--   false true true false true false | true false false false true true
--   true false false false true true | true false false false true true
--   false true true false true false | true false false false true true
--   false true false true false true | true false false false true true

import Std:IO (println)
import Std:Map as M
import Std:Maybe (Just, Nothing)

type Card = { id : Int, title : String }

type Level = Low | Middle Int | High

all x y =
    println "${each x y} | ${each x x}"

each x y =
    "${x == y} ${x != y} ${x < y} ${x > y} ${x <= y} ${x >= y}"

export
main _ =
    let
        _ = all false true
        _ = all "b" "a"
        _ = all (Card 1 "b") (Card 2 "a")
        _ = all High (Middle 3)
        _ = all (Middle 1) (Middle 2)
        _ = all (Just [1, 2]) Nothing
        _ = all (1, "a", 2.5) (1, "a", 3.0)
        _ = all () ()
        _ = all (M.fromList [(1, "a")]) (M.fromList [(1, "b")])
        _ = all [[1], []] [[1]]
    in 0
