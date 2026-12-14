-- White space is the same for every function, and what Unicode calls White_Space: U+0085 and U+3000 are, but U+FEFF, U+180E and U+200B are
-- not, although some of these look as if nothing were there.
-- expect:
--   [9, 10, 11, 12, 13, 32, 133, 160, 5760, 8192, 8193, 8194, 8195, 8196, 8197, 8198, 8199, 8200, 8201, 8202, 8232, 8233, 8239, 8287, 12288]
--   true true true true true

import Std:IO (println)
import Std:List (range, filter, concat, any, all)
import Std:Maybe (Just, withDefault)
import Std:String (fromCharCode, trim, trimLeft, trimRight, words, parseInt, parseFloat)

text code = withDefault "x" (fromCharCode code)

export
main _ =
    let
        candidates = concat [range 0 0x300, range 0x1600 0x1900, range 0x1FF0 0x2100, range 0x3000 0x3010, range 0xFE00 0x10000]
        spaces = filter (\code -> trim (text code) == "") candidates
        others = filter (\code -> trim (text code) != "") candidates
        isEverywhere f = all (\code -> f (text code)) spaces && not (any (\code -> f (text code)) others)
        _ = println spaces
        _ = println "${isEverywhere (\c -> trimLeft (c ++ "a") == "a")} ${isEverywhere (\c -> trimRight ("a" ++ c) == "a")} ${isEverywhere (\c -> words ("a" ++ c ++ "b") == ["a", "b"])} ${isEverywhere (\c -> parseInt (c ++ "1" ++ c) == Just 1)} ${isEverywhere (\c -> parseFloat (c ++ "1" ++ c) == Just 1.0)}"
    in 0
