-- Impls, types and what they use can stand in any order, and impls can use
-- each other.
-- expect:
--   1 (2, 3 (4))

import Std:IO (println)

export
main _ =
    let
        forest = Forest [Node 2 (Forest []), Node 3 (Forest [Node 4 (Forest [])])]
        _ = println (show (Node 1 forest))
    in 0

impl Show (Tree a) where
    show tree =
        match tree
            when Node value (Forest []) ->
                show value
            when Node value forest ->
                show value ++ " (" ++ show forest ++ ")"

type Tree a = Node a (Forest a)

impl Show (Forest a) where
    show forest =
        match forest
            when Forest [] ->
                ""
            when Forest [tree] ->
                show tree
            when Forest [tree|rest] ->
                show tree ++ ", " ++ show (Forest rest)

type Forest a = Forest [Tree a]
