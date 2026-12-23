-- A parameter can be a pattern in all functions: at the top level, in a let, in a let rec, in an impl and in a lambda.
-- expect:
--   5.0
--   Ann: 31
--   (2, 1)
--   10
--   1 of [2, 3]
--   Point 1 2
--   7
--   (1, (2, 3), [4, 5])
--   1
--   3

import Std:IO (println)
import Std:Math (sqrt)

type Person = { name : String, age : Int }
type Point = Point Int Int

distance : (Float, Float) -> (Float, Float) -> Float
distance (x1, y1) (x2, y2) =
    sqrt (square (x2 - x1) + square (y2 - y1))

square x = x * x

older by (Person { name = n, age = a }) = "${n}: ${a + by}"

impl Show Point where
    show (Point x y) = "Point ${x} ${y}"

trait Sum a where
    sum : (a, a) -> Int -> Int

impl Sum Int where
    sum (a, b) c = a + b + c

first2 (((x))) = x

let last (_, x) = x

export
main _ =
    let
        println (distance (0.0, 0.0) (3.0, 4.0))
        println (older 1 (Person { name = "Ann", age = 30 }))
        swap (a, b) = (b, a)
        println (swap (1, 2))
    in
    let rec total (n, sum) = if n == 0 then sum else more (n, sum)
    and more (n, sum) = total (n - 1, sum + n)
    in
    let
        println (total (4, 0))
        show2 = \(a, bs) -> "${a} of ${bs}"
        println (show2 (1, [2, 3]))
        println (Point 1 2)
        println (sum (1, 2) 4)
        println ((\(a, b) c (d, _) -> (a, (b, c), d)) (1, 2) 3 ([4, 5], 6))
        println (first2 1)
        println (last (2, 3))
    in 0
