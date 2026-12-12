-- expect:
--   a, b AB
--   00042 [a, b]
--   [a, , b] aXbX true

import Std:IO (println)
import Std:String (join, toUpper, padLeft, words, split, replace, contains)

export
main _ =
    let
        _ = println "${join ", " ["a", "b"]} ${toUpper "ab"}"
        _ = println "${padLeft 5 "0" "42"} ${words " a  b "}"
        _ = println "${split "-" "a--b"} ${replace "-" "X" "a-b-"} ${contains "b" "abc"}"
    in 0
