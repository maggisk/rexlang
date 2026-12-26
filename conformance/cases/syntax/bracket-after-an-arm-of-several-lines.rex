-- What closes a bracket around a match can stand behind the last arm, also if that has several lines.
-- expect:
--   x 0
--   y 1
--   (2, 3)
--   [2, 3]
import Std:IO (println)

inside : Bool -> Int
inside b =
    1 * (match b
        when true ->
            let println "x 0"
            in 0
        when false ->
            let println "y 1"
            in 1)

main _ =
    let
        _ = inside true + inside false
        println "${(match 1
            when _ ->
                let n = 2
                in n, 3)}"
        println "${[match 1
            when _ ->
                let n = 2
                in n, 3]}"
    in 0
