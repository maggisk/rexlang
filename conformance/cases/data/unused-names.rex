-- Unused names are no error.
-- expect:
--   working
--   3 2 T

import Std:IO (println)
import Std:Maybe (Just, Nothing)

second m =
    match m
        when Just n ->
            let
                a = n
                b = 2
            in b
        when Nothing ->
            0

type T = T

impl Show T where
    show t = "T"

local x =
    let
        helper y = y + x
        other = helper 1
        result = println "working"
    in
    let rec
        even n = n == 0 || odd (n - 1)
        and odd n = n != 0 && even (n - 1)
    in ()

export
main _ =
    let
        unused = 5
        used = 3
        _ = local 1
        _ = println "${used} ${second (Just 1)} ${show T}"
    in 0
