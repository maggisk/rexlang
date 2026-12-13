-- A method can have any number of parameters, and its type can stand anywhere.
-- expect:
--   1 a true
--   a true 1
--   [3, 2, 1] [4, 3]
--   12

import Std:IO (println)

trait Mix a where
    first : a -> String -> Bool -> String
    last : String -> Bool -> a -> String
    both : Int -> a -> Int -> a

impl Mix Int where
    first n s b = "${n} ${s} ${b}"
    last s b n = "${s} ${b} ${n}"
    both a n b = a + n + b

impl Mix (List a) where
    first _ _ _ = "list"
    last _ _ _ = "list"
    both _ xs _ =
        let rec go acc rest =
            match rest
                when [] ->
                    acc
                when [x|more] ->
                    go (x :: acc) more
        in go [] xs

twice : Mix a => a -> a
twice x = both 5 x 4

export
main _ =
    let
        _ = println (first 1 "a" true)
        _ = println (last "a" true 1)
        _ = println (show (twice [1, 2, 3]) ++ " " ++ show (both 1 [3, 4] 1))
        _ = println (show (twice 3))
    in 0
