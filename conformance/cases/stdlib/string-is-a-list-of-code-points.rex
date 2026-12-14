-- JavaScript counts what is above U+FFFF as two.
-- expect:
--   4 1 2 0
--   Just 😀 Just b Nothing Nothing Nothing
--   😀b |a😀bß| || |b| ||
--   a😀 | a😀bß | bß |  | a😀bß
--   Just 2 Just 0 Nothing Just 1
--   ßb😀a [a, 😀, b, ß] [a, 😀, b, ß] []
--   [a, 😀] [] []
--   -a-😀- axxb
--   Just 128512 Just 😀 Nothing Nothing Nothing Just 

import Std:IO (println)
import Std:String (length, charAt, substring, take, drop, indexOf, reverse, toList, split, replace, charCode, fromCharCode)

export
main _ =
    let
        s = "a😀bß"
        _ = println "${length s} ${length "😀"} ${length "á"} ${length ""}"
        _ = println "${charAt 1 s} ${charAt 2 s} ${charAt 4 s} ${charAt (-1) s} ${charAt 0 ""}"
        _ = println "${substring 1 3 s} |${substring (-5) 100 s}| |${substring 3 1 s}| |${substring 2 3 s}| |${substring (-5) (-1) s}|"
        _ = println "${take 2 s} | ${take 100 s} | ${drop 2 s} | ${take (-1) s}${drop 100 s} | ${drop (-1) s}"
        _ = println "${indexOf "b" s} ${indexOf "" s} ${indexOf "x" s} ${indexOf "😀b" s}"
        _ = println "${reverse s} ${toList s} ${split "" s} ${toList ""}"
        _ = println "${split "x" "ax😀"} ${split "" ""} ${toList ""}"
        _ = println "${replace "" "-" "a😀"} ${replace "😀" "xx" "a😀b"}"
        _ = println "${charCode "😀x"} ${fromCharCode 128512} ${fromCharCode 0xD800} ${fromCharCode 0xDFFF} ${fromCharCode 0x110000} ${fromCharCode 0xE000}"
    in 0
