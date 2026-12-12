-- expect:
--   (.3(.4.))

import Std:IO (println)

type Tree a = Leaf | Node (Tree a) a (Tree a)

impl Show (Tree a) where
    show t =
        match t
            when Leaf ->
                "."
            when Node l x r ->
                "(" ++ show l ++ show x ++ show r ++ ")"

export
main _ =
    let _ = println (show (Node Leaf 3 (Node Leaf 4 Leaf)))
    in 0
