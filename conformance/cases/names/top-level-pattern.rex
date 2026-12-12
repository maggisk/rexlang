-- Constants, with their effects, come before main.
-- expect:
--   once
--   3
--   9 8
--   a 1

import Std:IO (println)

swapped = (high, low)

let (a, b) = (1, 2)

let (low, (high, _)) = (8, (9, "unused"))

let (keep, _) = (\x -> x, 0)

let () = println "once" |> ignore

ignore _ = ()

export
main _ =
    let
        _ = println "${a + b}"
        (h, l) = swapped
        _ = println "${h} ${l}"
        _ = println "${keep "a"} ${keep 1}"
    in 0
