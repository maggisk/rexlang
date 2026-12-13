-- Functions for any two kinds of numbers calculate with each as it should be, also where the
-- two change places.
-- expect:
--   [1.0, 2.0] 2 2.5 (5.0, 1, -2.5, -1) (2, 6.25, -1, -2.5)
--   (11, 24.0) (11.5, 16) 1 1.75
--   0.0 3.5 6.5 1.5

import Std:IO (println)
import Std:List (map, sum, product)
import Std:Math (fromInt, abs)

conv : Num a => [Int] -> [a]
conv xs = map fromInt xs

floats : [Float]
floats = conv [1, 2]

half x = x / fromInt 2

-- two Num parameters that a jump swaps
swapn : (Num a, Show a, Num b, Show b) => Int -> a -> b -> String
swapn n a b = if n == 0 then show (a + a, b * b, -a, -b) else swapn (n - 1) b a

sumTo : (Num a, Num b) => Int -> a -> b -> (a, b)
sumTo n x y = if n == 0 then (x, y) else sumTo (n - 1) (x + fromInt n) (y * fromInt 2)

poly : (Num a, Show a) => Int -> a -> String
poly n x = if n == 0 then show x else poly (n - 1) (x / fromInt 2)

export
main _ =
    let _ = println "${floats} ${half 5} ${half 5.0} ${swapn 3 1 2.5} ${swapn 2 1 2.5}"
    in
    let _ = println "${sumTo 4 1 1.5} ${sumTo 4 1.5 1} ${poly 2 7} ${poly 2 7.0}"
    in
    let _ = println "${sum ([] |> conv2)} ${sum [1.5, 2.0]} ${product (conv [2, 3]) + 0.5} ${abs (half (-3.0))}"
    in 0

conv2 : [Int] -> [Float]
conv2 = conv
