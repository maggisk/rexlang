-- spawn gives the function its own pid.
-- expect:
--   from myself

import Std:IO (println)
import Std:Process (spawn, send, receive, call)

type Msg = Note String | Ask (Pid String)

export
main _ =
    let
        pid = spawn \me ->
            let
                _ = send me (Note "from myself")
                first = receive me
                second = receive me
            in
            match (first, second)
                when (Note text, Ask reply) ->
                    send reply text
                when (Ask reply, _) ->
                    send reply "no note came first"
                when _ ->
                    ()
        _ = println (call pid Ask)
    in 0
