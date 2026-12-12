-- expect:
--   20000 199990000 19999

import Std:IO (println)
import Std:List as L

export
main _ =
    let
        xs = L.range 0 20000
        ys = L.map (\x -> x) xs
        _ = println "${L.length ys} ${L.foldl (\a b -> a + b) 0 ys} ${L.length (L.filter (\x -> x > 0) ys)}"
    in 0
