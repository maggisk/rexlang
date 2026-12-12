-- expect:
--   14 ok

import Std:IO (println)

type Type = Func Int | Map | Class

var x = x

func a = a + 1

class = 3

delete t =
    match t
        when Func _ ->
            "bad"
        when Map ->
            "ok"
        when Class ->
            "bad"

export
main _ =
    let
        range = 1
        new = 3
        default = 4
        void = 2
        _ = println "${var range + func void + new + default + class} ${delete Map}"
    in 0
