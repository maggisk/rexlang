-- Arguments of constructors stand there without parentheses, and strings without quotes.
-- expect:
--   Card { id = 1, title = a b }
--   Red Rgb 1 2 3 [Red, Rgb -1 0 2]
--   Node Node Leaf 1 Leaf 2 Leaf
--   Pair { first = 1.0, second = Just Pair { first = (), second = [a] } }
--   Step true Other Step false Other Done
--   Nest Nest Flat [[1, 2], []]
--   (1, a, 2.0, true, (), LT, 7, 8)
--   [Ok 1, Err no] Nothing Just Just 1
--   Tag 1 One

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

type Card = { id : Int, title : String }

type Color = Red | Rgb Int Int Int

type Tree a = Leaf | Node (Tree a) a (Tree a)

type Pair a b = { first : a, second : b }

-- These contain each other
type Walk a = Done | Step a (Turn a)

type Turn a = Other (Walk a)

-- The parameter is used at another type
type Nested a = Flat a | Nest (Nested [a])

-- Nothing of type a is in a value
type Tag a = Tag Int

type One = One

tagged : (Int -> Int) -> Tag (Int -> Int)
tagged _ = Tag 1

export
main _ =
    let
        _ = println (show (Card { id = 1, title = "a b" }))
        _ = println (show Red ++ " " ++ show (Rgb 1 2 3) ++ " " ++ show [Red, Rgb (-1) 0 2])
        _ = println (show (Node (Node Leaf 1 Leaf) 2 Leaf))
        _ = println (show (Pair { first = 1.0, second = Just (Pair { first = (), second = ["a"] }) }))
        _ = println (show (Step true (Other (Step false (Other Done)))))
        _ = println (show (Nest (Nest (Flat [[1, 2], []]))))
        _ = println (show (1, "a", 2.0, true, (), LT, 7, 8))
        _ = println (show [Ok 1, Err "no"] ++ " " ++ show Nothing ++ " " ++ show (Just (Just 1)))
        _ = println (show (tagged (\x -> x)) ++ " " ++ show One)
    in 0
