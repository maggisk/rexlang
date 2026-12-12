-- A function that calls a mutually recursive pair stays polymorphic.
-- expect:
--   3 a!!

import Std:IO (println)

isEven n =
    if n == 0 then
        true
    else
        isOdd (n - 1)

isOdd n =
    if n == 0 then
        false
    else
        isEven (n - 1)

twice f x =
    if isEven 2 then
        f (f x)
    else
        x

export
main _ =
    let _ = println "${twice (\n -> n + 1) 1} ${twice (\s -> s ++ "!") "a"}"
    in 0
