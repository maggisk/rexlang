-- What parse says about a text that is wrong: where, and what was expected or found there.
-- expect:
--   line 1, column 1: expected a value, but the text ends here
--   line 1, column 1: expected a value, but found 'undefined'
--   line 2, column 8: expected a value, but found 'nul'
--   line 1, column 4: expected a value, but found ']'
--   line 1, column 4: expected ',' or ']', but found '2'
--   line 1, column 3: expected ',' or ']', but the text ends here
--   line 1, column 2: expected a key in double quotes or '}', but found 'a'
--   line 1, column 9: expected a key in double quotes, but found '}'
--   line 1, column 6: expected ':', but found '1'
--   line 1, column 9: expected ',' or '}', but found '"'
--   line 1, column 3: expected the end of the text, but found '2'
--   line 1, column 2: expected the end of the text, but found '1'
--   line 1, column 3: expected a digit, but the text ends here
--   line 1, column 2: expected a digit, but found 'x'
--   line 1, column 2: the number 1e400 is too large for a Float
--   line 1, column 2: this string has no end
--   line 1, column 3: a string cannot have U+000A in it. Write \u000a
--   line 1, column 5: expected one of " \ / b f n r t u after the backslash, but found 'x'
--   line 1, column 8: expected 4 hexadecimal digits after \u, but found 'g'
--   line 1, column 1: expected a value, but found U+FEFF
--   line 1, column 2: expected the end of the text, but found U+00A0
--   line 1, column 1: expected a value, but found 'abcdefghijklmnopqrst...'
--   line 1, column 1001: there are more than 1000 lists and objects inside each other
--   Ok

import Std:IO (println)
import Std:Json (parse)
import Std:Result (Ok, Err)
import Std:String (repeat)

read text =
    match parse text
        when Ok _ ->
            println "Ok"
        when Err e ->
            println e

export
main _ =
    let
        _ = read ""
        _ = read "undefined"
        _ = read "{\n  \"a\": nul\n}"
        _ = read "[1,]"
        _ = read "[1 2]"
        _ = read "[1"
        _ = read "{a: 1}"
        _ = read "{\"a\": 1,}"
        _ = read "{\"a\" 1}"
        _ = read "{\"a\": 1 \"b\": 2}"
        _ = read "1 2"
        _ = read "01"
        _ = read "1."
        _ = read "-x"
        _ = read "[1e400]"
        _ = read "[\"a]"
        _ = read "\"a\nb\""
        _ = read "\"日😀\\x\""
        _ = read "\"abc\\u1g\""
        _ = read "﻿1"
        _ = read "1 "
        _ = read "abcdefghijklmnopqrstuvwxyz"
        _ = read (repeat 1001 "[")
        _ = read (repeat 1000 "[" ++ repeat 1000 "]")
    in 0
