-- expect:
--   a@b.c

import Std:IO (println)
import Email (parse, text)
import Std:Result (Ok, Err)

export
main _ =
    match parse "a@b.c"
        when Ok email ->
            let _ = println (text email)
            in 0
        when Err _ ->
            1
