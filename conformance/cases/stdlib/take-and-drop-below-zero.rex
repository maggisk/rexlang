-- With a number below 0, take gives nothing and drop gives everything, for lists, streams and Strings.
-- expect:
--   [] [1, 2, 3] [] [1, 2, 3]
--   [] [1, 2, 3] [] [1, 2, 3]
--   || |abc| || |abc|

import Std:IO (println)
import Std:List as L
import Std:Stream as S
import Std:String as T

export
main _ =
    let
        xs = [1, 2, 3]
        stream = S.fromList xs
        _ = println "${L.take (-1) xs} ${L.drop (-1) xs} ${L.take 0 xs} ${L.drop 0 xs}"
        _ = println "${S.take (-1) stream} ${S.drop (-1) stream |> S.toList} ${S.take 0 stream} ${S.drop 0 stream |> S.toList}"
        _ = println "|${T.take (-1) "abc"}| |${T.drop (-1) "abc"}| |${T.take 0 "abc"}| |${T.drop 0 "abc"}|"
    in 0
