-- Lambdas with patterns: as arguments, after |>, in each other, with some of their arguments, and as values.
-- expect:
--   [Ann: 1, Bob: 2]
--   [11, 22]
--   6
--   [(1, Ann), (2, Bob)]
--   [[4, 5], [5, 6]]
--   21
--   [101, 102]
--   (3, 30)
--   12
--   [1, 1]
--   9
--   [5, 7]
--   7

import Std:IO (println)
import Std:List (map, foldl)

type Op = { name : String, run : (Int, Int) -> Int -> Int }

people = [("Ann", 1), ("Bob", 2)]

pairs = [(1, 10), (2, 20)]

add (a, b) c = a + b + c

addUp (sum, count) (a, b) = (sum + a, count + b)

definedWith = \(a, b) -> a + b

curried = \(a, b) -> \(c, d) -> a + b + c + d

keep : (a, b) -> c -> a
keep (a, _) _ = a

export
main _ =
    let
        println (map (\(name, age) -> "${name}: ${age}") people)
        println (pairs |> map (\(a, b) -> a + b))
        println (foldl (\sum (_, n) -> sum + n) 3 people)
        turned =
            people |> map \(name, age) ->
                (age, name)
        println turned
        nested =
            [1, 2]
                |> map \x ->
                    [(3, 1), (4, 1)] |> map \(a, one) ->
                        a + x * one
        println nested
        op = Op { name = "add", run = add }
        println (op.run (1, 2) 18)
        println ([1, 2] |> map (add (40, 60)))
        println (foldl addUp (0, 0) pairs)
        println (map (\(f, x) -> f x) [(add (1, 1), 10)] |> foldl (\a b -> a + b) 0)
        println (map (keep (1, 2)) ["a", "b"])
        println (curried (1, 2) (3, 3))
        halfway = map (\(a, b) (c, _) -> a + b + c) [(1, 1), (2, 2)]
        println (halfway |> map (\f -> f (3, 4)))
        println (definedWith (3, 4))
    in 0
