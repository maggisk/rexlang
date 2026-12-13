-- Types with many constructors: the order is that of the declaration, and then that of the
-- arguments. A value is equal to itself and to no other one.
-- expect:
--   169 of 169
--   64 of 64
--   [F 1 2, F 1 3, F 2 0, G R, H []]
--   true false true

import Std:IO (println)
import Std:List (concat, filter, indexedMap, length, map)

type Many = A | B | C Int | D | E String | F Int Int | G Plain | H [Many] | I | J Many | K

type Plain = P | Q | R | S | T | U | V | W

-- in their order
many = [A, B, C 1, C 2, D, E "a", F 1 2, F 1 3, F 2 0, G R, H [], J A, K]

plain = [P, Q, R, S, T, U, V, W]

-- how often eq and compare say the same as the places in a list, and how many pairs there are
right xs =
    let
        placed = indexedMap (\i x -> (i, x)) xs
        pairs = placed |> map (\a -> map (\b -> (a, b)) placed) |> concat
        good = filter agrees pairs
    in "${length good} of ${length pairs}"

agrees p =
    match p
        when ((i, x), (j, y)) ->
            compare x y == compare i j && (x == y) == (i == j) && (x < y) == (i < j) && (x >= y) == (i >= j)

export
main _ =
    let
        _ = println (right many)
        _ = println (right plain)
        _ = println "${filter (\x -> x > E "b" && x <= H []) many}"
        _ = println "${J (J K) == J (J K)} ${J (J K) == J (J I)} ${H [A, G W] > H [A, G V]}"
    in 0
