-- The helper of an impl uses the impl again. No signature is needed.
-- expect:
--   ((. 1 .) 2 (. 3 .))
--   (. a .)

import Std:IO (println)

type Tree a = Leaf | Node (Tree a) a (Tree a)

impl Show (Tree a) where
    show t = treeText t

treeText t =
    match t
        when Leaf ->
            "."
        when Node l x r ->
            "(" ++ show l ++ " " ++ show x ++ " " ++ show r ++ ")"

single x = Node Leaf x Leaf

export
main _ =
    let
        _ = println (treeText (Node (single 1) 2 (single 3)))
        _ = println (show (single "a"))
    in 0
