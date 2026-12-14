-- Constructors order as declared, then by what they carry.
-- expect:
--   LT GT
--   [Todo, Doing 1, Doing 2, Waiting a 2, Waiting b 1, Done]
--   true true

import Std:IO (println)
import Std:List (foldl)

type Column = Todo | Doing Int | Waiting String Int | Done

-- A sort of its own, so that this is only about the order. List.sort is in stdlib/list-sort.rex
sorted : Ord a => [a] -> [a]
sorted xs =
    foldl (\done x -> insert x done) [] xs

insert : Ord a => a -> [a] -> [a]
insert x xs =
    match xs
        when [first|rest] ->
            if compare first x == LT then
                first :: insert x rest
            else
                x :: xs
        when [] ->
            [x]

export
main _ =
    let
        _ = println "${compare Todo Done} ${compare (Doing 2) (Doing 1)}"
        _ = println (show (sorted [Done, Waiting "b" 1, Doing 2, Todo, Waiting "a" 2, Doing 1]))
        _ = println "${eq (compare (Waiting "a" 1) (Waiting "a" 1)) EQ} ${eq (compare Done Done) EQ}"
    in 0
