-- expect:
--   1970-01-01 00:00:00
--   2024-03-01
--   1970-01-01T00:00:01 2000ms Thursday
--   true

import Std:IO (println)
import Std:DateTime as DT

export
main _ =
    let
        epoch = DT.fromMillis 0
        _ = println (DT.format "YYYY-MM-DD HH:mm:ss" epoch)
        _ = println (DT.format "YYYY-MM-DD" (DT.fromMillis 1709251200000))
        second = DT.fromMillis 1000
        _ = println "${show second} ${show (DT.seconds 2)} ${show (DT.weekday epoch)}"
        _ = println "${DT.toMillis (DT.now ()) > 1709164800000}"
    in 0
