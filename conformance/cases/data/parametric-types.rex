-- expect:
--   3
--   [1, 2, 3]

import Std:IO (println)

type Tree a = Leaf | Node (Tree a) a (Tree a)

insert x tree =
    match tree
        when Leaf ->
            Node Leaf x Leaf
        when Node l y r ->
            if x < y then
                Node (insert x l) y r
            else
                Node l y (insert x r)

size tree =
    match tree
        when Leaf ->
            0
        when Node l _ r ->
            size l + 1 + size r

flatten tree =
    match tree
        when Leaf ->
            []
        when Node l x r ->
            append (flatten l) (x :: flatten r)

append xs ys =
    match xs
        when [] ->
            ys
        when [x | rest] ->
            x :: append rest ys

export
main _ =
    let
        tree = Leaf |> insert 2 |> insert 1 |> insert 3
        _ = println "${size tree}"
        _ = println "${flatten tree}"
    in 0
