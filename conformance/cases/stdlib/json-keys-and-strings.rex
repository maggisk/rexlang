-- Objects keep the order of the text, whatever the keys are. If a key is there twice, the last value counts, at the place of the first one. Half of
-- a surrogate pair is no character, and control characters are written with their number.
-- expect:
--   {"b": 4, "10": 2, "2": 3, "__proto__": {"constructor": 5}, "": 6}
--   JObj [(b, JNum 4.0), (10, JNum 2.0), (2, JNum 3.0), (__proto__, JObj [(constructor, JNum 5.0)]), (, JNum 6.0)]
--   "\u0000 \u0008\u000c\u001f \n\r\t \\ \" /  é"
--   [128512, 65533, 65533, 65, 65533, 128512]
--   [null, null, null, -0, 1e+21, 1e-7, 0.1]
--   true

import Std:IO (println)
import Std:Json (parse, stringify, encodeStr, encodeArr, encodeNum, JStr)
import Std:List (map)
import Std:Maybe (withDefault)
import Std:Result (Ok, Err)
import Std:String (toList, charCode, fromCharCode)

text = "{\"b\": 1, \"10\": 2, \"2\": 3, \"b\": 4, \"__proto__\": {\"constructor\": 5}, \"\": 6}"

char code = withDefault "?" (fromCharCode code)

export
main _ =
    let
        _ =
            match parse text
                when Ok json ->
                    let _ = println (stringify json)
                    in println "${json}"
                when Err e ->
                    println e
        odd = "${char 0} ${char 8}${char 12}${char 31} \n\r\t \\ \" / ${char 127} é"
        _ = println (stringify (encodeStr odd))
        _ =
            match parse "\"\\ud83d\\ude00\\ud83d\\udabcA\\udc00😀\""
                when Ok (JStr s) ->
                    s |> toList |> map (\c -> withDefault 0 (charCode c)) |> println |> map (\_ -> ())
                when _ ->
                    []
        zero = 0.0
        numbers = encodeArr (map encodeNum [zero / zero, 1.0 / zero, -1.0 / zero, -zero, 1000000000000000000000.0, 0.0000001, 0.1])
        _ = println (stringify numbers)
        _ = println (parse (stringify (encodeStr odd)) == Ok (JStr odd))
    in 0
