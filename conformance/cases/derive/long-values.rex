-- A type whose last argument is the type itself is like a list. Comparing and showing a long one
-- takes no stack, and time that grows with its length.
-- expect:
--   true false
--   EQ LT GT
--   7088898 More 1 More 2 More 3
--   true false

import Std:IO (println)
import Std:String (length, substring)

type L a = End | More a (L a)

-- This one grows to the left
type Left = Leaf | Node Left Int

-- Here it is in the middle of several constructors
type Walk = Start Int | Left Walk | Right Int Walk | Last Int

build n last =
    let rec go i acc =
        if i == 0 then
            acc
        else
            go (i - 1) (More i acc)
    in go n last

left n last =
    let rec go i acc =
        if i == 0 then
            acc
        else
            go (i - 1) (Node acc i)
    in go n last

walk n last =
    let rec go i acc =
        if i == 0 then
            acc
        else
            go (i - 1) (if i % 2 == 0 then Left acc else Right i acc)
    in go n last

export
main _ =
    let
        n = 600000
        a = build n End
        _ = println (show (eq a (build n End)) ++ " " ++ show (eq a (build n (More 0 End))))
        _ = println (show (compare a (build n End)) ++ " " ++ show (compare a (build n (More 0 End))) ++ " " ++ show (compare (walk n (Last 2)) (walk n (Last 1))))
        text = show a
        _ = println (show (length text) ++ " " ++ substring 0 20 text)
        _ = println (show (eq (left n Leaf) (left n Leaf)) ++ " " ++ show (eq (left n Leaf) (left n (Node Leaf 1))))
    in 0
