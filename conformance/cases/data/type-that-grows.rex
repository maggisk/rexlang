-- A type can contain itself with other arguments, here ever larger ones. The
-- compiler must not follow that to the end.
--
-- expect:
--   4 true false
--   2
--   2

import Std:IO (println)

type Perfect a = Zero a | Succ (Perfect (a, a))

type Node a = { value : a, next : Link (a, a) }
type Link a = End | Link (Node a)

size : Perfect a -> Int
size p =
    match p
        when Zero _ ->
            1
        when Succ q ->
            2 * size q

depth p =
    match p
        when Succ (Succ (Succ _)) ->
            3
        when Succ (Succ (Zero ((_, _), _))) ->
            2
        when Succ (Zero _) ->
            1
        when Zero _ ->
            0

length : Link a -> Int
length l =
    match l
        when End ->
            0
        when Link (Node { next = n }) ->
            1 + length n

four = Succ (Succ (Zero ((1, 2), (3, 4))))

export
main _ =
    let
        second = Link (Node { value = (2, 3), next = End })
        _ = println "${size four} ${four == four} ${four == Zero 1}"
        _ = println "${depth four}"
        _ = println "${length (Link (Node { value = 1, next = second }))}"
    in 0
