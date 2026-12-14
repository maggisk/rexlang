-- What these do with numbers below 0, with nothing, and with line breaks of both kinds.
-- expect:
--   || |ab| ||
--   xxxhi hixxx |hi| |hi| |hi| |hi|
--   😀😀é é😀😀 ab
--   [a, b] [a, , b] [] [] [a] [, a] 1
--   [] [a, b]
--   [] []
--   | a| |a |
--   || |hello| |hello| |hello| || |hello| ||
--   Nothing Nothing |hello| || |llo|

import Std:IO (println)
import Std:List as List
import Std:Math (round)
import Std:String (charAt, take, drop, substring, repeat, padLeft, padRight, lines, words, split, trimLeft, trimRight)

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
        smallest = round (-1.0 / 0.0)
        largest = round (1.0 / 0.0)
        _ = println "|${substring 2 smallest "hello"}| |${substring smallest largest "hello"}| |${padLeft smallest "x" "hello"}| |${padRight smallest "x" "hello"}| |${take smallest "hello"}| |${drop smallest "hello"}| |${repeat smallest "hello"}|"
        _ = println "${charAt smallest "hello"} ${charAt largest "hello"} |${take largest "hello"}| |${drop largest "hello"}| |${substring 2 largest "hello"}|"
    in 0
