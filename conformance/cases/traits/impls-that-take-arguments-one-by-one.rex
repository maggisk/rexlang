-- Every impl of a method can do something before it has all arguments, after another number of
-- them. It happens at the same time and as often, whatever way the method is used. An impl can
-- also return a function that lacks arguments.
-- expect:
--   arg1
--   arg2
--   A runs
--   A12
--   p1
--   p2
--   A runs
--   A runs
--   A12A13
--   A runs
--   A runs
--   A45A67
--   A runs
--   A runs
--   [A89, A89]
--   unit A
--   3
--   A runs
--   A runs
--   A12A13
--   A runs
--   A runs
--   A12A13
--   ------ B
--   B zero
--   arg1
--   arg2
--   B12
--   B zero
--   p1
--   p2
--   B12B13
--   B zero
--   B45B67
--   B zero
--   [B89, B89]
--   size B
--   size B
--   size B
--   6
--   B zero
--   B12B13
--   B zero
--   B12B13
--   ------ C
--   arg1
--   full
--   arg2
--   C12
--   p1
--   full
--   p2
--   C12C13
--   full
--   full
--   C45C67
--   full
--   full
--   [C89, C89]
--   9
--   full
--   C12C13
--   full
--   C12C13
--   ------ D
--   arg1
--   arg2
--   D12
--   p1
--   p2
--   D12D13
--   D45D67
--   [D89, D89]
--   12
--   D12D13
--   D12D13
--   ------ [C]
--   arg1
--   full
--   cons
--   arg2
--   C12
--   p1
--   full
--   cons
--   p2
--   C12C13
--   full
--   cons
--   full
--   cons
--   C45C67
--   full
--   cons
--   full
--   cons
--   [C89, C89]
--   unit list
--   9
--   full
--   cons
--   C12C13
--   full
--   cons
--   C12C13
--   B zero
--   d1
--   d2
--   d1
--   full
--   d2
--   d1
--   cons
--   d2
--   B12C12D12

import Std:IO (println)
import Std:List (map)

say s x = let _ = println s in x

type A = A
type B = B
type C = C
type D = D

-- zero, one, two and all arguments at once; some with a known function that lacks arguments
trait Op a where
    op : a -> Int -> Int -> String
    unit : a
    size : a -> Int

named s a b = "${s}${a}${b}"

full _ = \n -> say "full" (\m -> "C${n}${m}")

impl Op A where
    op a n m = say "A runs" (named "A" n m)
    unit = say "unit A" A
    size _ = 1

impl Op B where
    op = say "B zero" (\_ n m -> named "B" n m)
    unit = B
    size = say "size B" (\_ -> 2)

impl Op C where
    op = full
    unit = C
    size _ = 3

impl Op D where
    op _ = named "D"
    unit = D
    size _ = 4

impl Op [a] where
    op xs n = match xs
        when [] -> say "empty" (\m -> "[]")
        when [x|_] -> say "cons" (op x n)
    unit = say "unit list" [unit, unit]
    size xs = match xs
        when [] -> 0
        when [x|_] -> size x

viaDict x = op x (say "arg1" 1) (say "arg2" 2)

partly x = let f = op x (say "p1" 1) in f (say "p2" 2) ++ f 3

value x = let f = op in f x 4 5 ++ f x 6 7

values xs = map op xs |> map (\f -> f 8 9)

unitOf : Op a => a -> a
unitOf _ = unit

sizes x = size x + size [x] + size (unitOf x)

always : Op a => a -> Int -> Int -> String
always = op

alwaysOne : Op a => a -> Int -> String
alwaysOne x = op x 1

all x =
    let _ = println (viaDict x)
    in
    let _ = println (partly x)
    in
    let _ = println (value x)
    in
    let _ = println "${values [x, x]}"
    in
    let _ = println "${sizes x}"
    in
    let g = always x 1
    in
    let _ = println (g 2 ++ g 3)
    in
    let h = alwaysOne x
    in println (h 2 ++ h 3)

export
main _ =
    let _ = all A
    in
    let _ = println "------ B"
    in
    let _ = all B
    in
    let _ = println "------ C"
    in
    let _ = all C
    in
    let _ = println "------ D"
    in
    let _ = all D
    in
    let _ = println "------ [C]"
    in
    let _ = all [C, C]
    in
    let _ = println (op B (say "d1" 1) (say "d2" 2) ++ op C (say "d1" 1) (say "d2" 2) ++ op [D] (say "d1" 1) (say "d2" 2))
    in 0
