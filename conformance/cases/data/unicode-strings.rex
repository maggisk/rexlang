-- Strings count and index characters, not bytes.
-- expect:
--   6
--   👍olléh
--   Just 2
--   él
--   Just é
--   HÉLLO👍

import Std:IO (println)
import Std:String (length, reverse, charAt, substring, indexOf, toUpper)

export
main _ =
    let
        s = "héllo👍"
        _ = println "${length s}"
        _ = println (reverse s)
        _ = println "${indexOf "l" s}"
        _ = println (substring 1 3 s)
        _ = println "${charAt 1 s}"
        _ = println (toUpper s)
    in 0
