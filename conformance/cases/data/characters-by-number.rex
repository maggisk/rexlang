-- \u{...} is a character by its number, in every kind of string, and in patterns.
-- expect:
--   é É caf\u{e9} ${x} "quoted\
--   1 1 2 3
--   Just 0 Just 49 Just 8232 Just 60 Just 127
--   true true
--   é then ${x}, and 2 lines
--   [a é${`|b]
--   accent letter other
--   "\u{e9}": é

import Std:IO (println)
import Std:List (map)
import Std:String (charCode, join, length, toList)

tag parts values =
    "[${join "|" parts}]"

kind text =
    match text
        when "e\u{301}" ->
            "accent"
        when "\u{e9}" ->
            "letter"
        when _ ->
            "other"

export
main _ =
    let
        x = "x"
        println "\u{e9} \u{C9} caf\\u{e9} \u{24}{x} \u{22}quoted\u{5c}"
        println "${length "\u{e9}"} ${length "\u{1f600}"} ${length "e\u{301}"} ${length "a\u{10ffff}b"}"
        println ("\u{0}1\u{2028}\u{3c}\u{7f}" |> toList |> map charCode |> map show |> join " ")
        println "${"\u{1F600}" == "😀"} ${"\u{0000e9}" == "é"}"
        println """
\u{e9} then \u{24}{x}, and ${1 + 1} lines"""
        println (tag`a \u{e9}\u{24}{\u{60}${x}b`)
        println "${kind (join "" ["e", "\u{301}"])} ${kind "é"} ${kind "\u{ea}"}"
        println "\"\\u{e9}\": ${"${"\u{e9}"}"}"
    in 0
