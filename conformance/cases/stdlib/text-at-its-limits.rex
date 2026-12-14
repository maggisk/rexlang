-- What these do with numbers below 0, with nothing, and with line breaks of both kinds.
-- expect:
--   || |ab| ||
--   xxxhi hixxx |hi| |hi| |hi| |hi|
--   😀😀é é😀😀 ab
--   [a, b] [a, , b] [] [] [a] [, a] 1
--   [] [a, b]
--   [] []
--   | a| |a |

import Std:IO (println)
import Std:List as List
import Std:String (repeat, padLeft, padRight, lines, words, split, trimLeft, trimRight)

export
main _ =
    let
        _ = println "|${repeat (-1) "ab"}| |${repeat 1 "ab"}| |${repeat 0 "ab"}|"
        _ = println "${padLeft 5 "xyz" "hi"} ${padRight 5 "xyz" "hi"} |${padLeft 2 "x" "hi"}| |${padLeft (-2) "x" "hi"}| |${padRight 5 "" "hi"}| |${padRight 0 "x" "hi"}|"
        _ = println "${padLeft 3 "😀x" "é"} ${padRight 3 "😀x" "é"} ${padLeft 1 "😀" "ab"}"
        _ = println "${lines "a\nb\n"} ${lines "a\r\n\r\nb"} ${lines ""} ${lines "\n" |> List.filter (\l -> l != "")} ${lines "a\r\n"} ${lines "\na"} ${List.length (lines "\n")}"
        _ = println "${words " \n\t "} ${words "  a 　b "}"
        _ = println "${words ""} ${split "" ""}"
        _ = println "| ${trimRight "a  "}| |${trimLeft "  a"} |"
    in 0
