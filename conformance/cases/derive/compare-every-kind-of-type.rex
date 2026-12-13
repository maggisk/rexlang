-- Fields, arguments and parts of tuples are compared from left to right, and the first
-- difference decides.
-- expect:
--   [LT, GT, GT, EQ] [false, false, false, true]
--   [LT, LT, GT, EQ] [false, false, false, true]
--   [LT, GT, GT, EQ] [false, false, false, true]
--   [LT, EQ, GT] [false, true, false]
--   [GT, LT, LT, EQ] [false, false, false, true]
--   [LT, LT, EQ, GT, GT] [false, false, true, false, false]
--   [LT, GT, EQ] [false, false, true]
--   [EQ, LT] [true, false]

import Std:IO (println)
import Std:List (map)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

type Card = { name : String, id : Int, tags : [Float] }

type Tree a = Leaf | Node (Tree a) a (Tree a)

type Walk a = Done | Step a (Turn a)

type Turn a = Other (Walk a)

type Nested a = Flat a | Nest (Nested [a])

type Suit = Clubs | Diamonds | Hearts | Spades

type Box a = Box a

results x ys =
    show (map (compare x) ys) ++ " " ++ show (map (eq x) ys)

export
main _ =
    let
        card = Card { name = "b", id = 2, tags = [1.0] }
        one = Node Leaf 1 Leaf
        _ = println (results card [Card "c" 1 [], Card "b" 1 [9.0], Card "b" 2 [], Card "b" 2 [1.0]])
        _ = println (results one [Node Leaf 2 Leaf, Node one 0 Leaf, Leaf, Node Leaf 1 Leaf])
        _ = println (results (Step 1 (Other Done)) [Step 1 (Other (Step 0 (Other Done))), Step 0 (Other (Step 9 (Other Done))), Done, Step 1 (Other Done)])
        _ = println (results (Nest (Flat [1, 2])) [Nest (Flat [1, 3]), Nest (Flat [1, 2]), Flat 5])
        _ = println (results (1, "b", (), 4, 5, 6, 7) [(1, "a", (), 5, 5, 6, 7), (1, "b", (), 5, 0, 0, 0), (1, "b", (), 4, 5, 6, 8), (1, "b", (), 4, 5, 6, 7)])
        _ = println (results Hearts [Spades, Spades, Hearts, Clubs, Diamonds])
        _ = println (results (Ok 2) [Err "a", Ok 1, Ok 2])
        _ = println (results (Box Nothing) [Box Nothing, Box (Just EQ)])
    in 0
