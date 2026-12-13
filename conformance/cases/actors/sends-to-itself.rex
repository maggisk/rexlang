-- spawn gives the function its own pid. The note and the question can arrive in
-- either order.
-- expect:
--   from myself

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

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
                when (Ask reply, Note text) ->
                    send reply text
                when _ ->
                    ()
        _ = println (call pid Ask)
    in 0
