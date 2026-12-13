-- The time to show a value grows with its size, and showing many elements takes no stack.
-- expect:
--   688895 [1, 2, 3
--   688895
--   1588894 Node Node
--   1577794 Map [(1, 1), (2, 2)
--   1088898 More 1 More 2
--   1377799 (1, [1, 2, 3

import Std:IO (println)
import Std:List (range, map)
import Std:Map as M
import Std:String (length, substring, toString)

type Tree = Leaf | Node Tree Int Tree

type L = End | More Int L

tree lo hi =
    if lo == hi then
        Leaf
    else
        let mid = (lo + hi) / 2
        in Node (tree lo mid) mid (tree (mid + 1) hi)

long n acc =
    if n == 0 then
        acc
    else
        long (n - 1) (More n acc)

start n text =
    "${length text} ${substring 0 n text}"

export
main _ =
    let
        xs = range 1 100001
        _ = println (start 8 "${xs}")
        _ = println (length (toString xs))
        _ = println (start 9 "${tree 0 100000}")
        _ = println (start 19 (toString (M.fromList (map (\x -> (x, x)) xs))))
        _ = println (start 13 (show (long 100000 End)))
        _ = println (start 12 (show (1, xs, [xs])))
    in 0
