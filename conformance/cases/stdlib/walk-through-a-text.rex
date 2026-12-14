-- take, drop and charAt only look at the part of a text that they need, so going through a long one with them is fast.
-- expect:
--   50000 50000
--   Just 日 Just a

import Std:IO (println)
import Std:Maybe (Just)
import Std:String (drop, take, charAt, repeat)

count s n =
    if s == "" then
        n
    else
        count (drop 1 s) (if take 1 s == "a" && charAt 0 s == Just "a" then n + 1 else n)

export
main _ =
    let
        wide = repeat 50000 "abc日"
        _ = println "${count (repeat 50000 "abcd") 0} ${count wide 0}"
        _ = println "${charAt 199999 wide} ${charAt 199996 wide}"
    in 0
