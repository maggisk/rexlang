-- Strings are ordered by their code points, also where JavaScript's own order is another one: what is above U+FFFF has two units there, which
-- are smaller than those from U+E000 on.
-- expect:
--   true false true false
--   false true false true
--   LT GT EQ LT LT
--   [, a, ab, é, 日本, ～, ～a, 😀, 😀～, 😀😀, 🙂]
--   Map [(a, 3), (～, 1), (😀, 2)]
--   true true false
--   false true true false
--   Just 😀 Just ～

import Std:IO (println)
import Std:List (sort, maximum, minimum)
import Std:Map as Map

type Name = Name String

below : Ord a => a -> a -> Bool
below x y = x < y

export
main _ =
    let
        wide = "～"
        smile = "😀"
        _ = println "${wide < smile} ${wide > smile} ${wide <= smile} ${wide >= smile}"
        _ = println "${smile < wide} ${smile > wide} ${smile <= wide} ${smile >= wide}"
        _ = println "${compare wide smile} ${compare smile wide} ${compare smile "😀"} ${compare "" smile} ${compare "😀" "😀a"}"
        _ = println "${sort ["🙂", "😀😀", "😀～", "～a", smile, "é", "ab", wide, "日本", "", "a"]}"
        _ = println "${Map.fromList [(smile, 2), (wide, 1), ("a", 3)]}"
        _ = println "${below wide smile} ${Name wide < Name smile} ${"a" > smile}"
        _ = println "${smile < "～"} ${"～" < smile} ${"😀" >= wide} ${wide >= "😀"}"
        _ = println "${maximum [wide, smile, "z"]} ${minimum [smile, wide]}"
    in 0
