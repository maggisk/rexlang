-- expect:
--   ok

import Std:IO (println)

let rec
    even : Int -> Bool
    even n = if n == 0 then true else odd (n - 1)
and
    odd : Int -> Bool
    odd n = if n == 0 then false else even (n - 1)

test "a let" =
    let
        same : a -> a
        same x = x
    in assert (same 1 == 1 && same "a" == "a")

test "let rec" =
    let rec
        go : Int -> Int
        go n = if n == 0 then n else go (n - 1)
    assert go 3 == 0

export
main _ =
    let println (if even 4 then "ok" else "no")
    in 0
