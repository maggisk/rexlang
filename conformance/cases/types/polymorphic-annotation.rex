-- expect:
--   1 a
--   1

import Std:IO (println)

identity : a -> a
identity x = x

always : a -> b -> a
always x _ = x

-- An annotation may also be narrower than the body.
onlyInts : Int -> Int
onlyInts x = x

export
main _ =
    let
        _ = println "${identity 1} ${identity "a"}"
        _ = println "${always (onlyInts 1) "ignored"}"
    in 0
