-- Actor model example: a stateful counter with typed messages.
--
-- The Msg ADT defines the protocol:
--   Inc          — fire-and-forget, bumps the counter
--   Get (Pid Int) — request-reply, sends current count to the caller
--   Stop         — graceful shutdown

import Std:IO (println)
import Std:String (toString)
import Std:Process (Pid, ActorDied, spawn, send, receive, call, tryCall)
import Std:Result (Ok, Err)

type Msg = Inc | Get (Pid Int) | Stop

counter =
    spawn \me ->
        let rec loop n =
            match receive me
                when Inc ->
                    loop (n + 1)
                when Get replyTo ->
                    let _ = send replyTo n
                    in loop n
                when Stop ->
                    ()
        in
        loop 0

_ = send counter Inc
_ = send counter Inc
_ = send counter Inc
n = call counter Get
_ = send counter Stop

main _ =
    let _ = n |> toString |> println
    in 0


-- An actor that fails ends alone. The others go on, and tryCall says that there is no answer.

divider _ =
    spawn \me ->
        let rec loop _ =
            let
                (replyTo, n) = receive me
                _ = send replyTo (100 / n)
            in loop ()
        in
        loop ()

ask pid n = tryCall pid (\replyTo -> (replyTo, n))

test "an actor that fails" =
    let pid = divider ()
    assert (ask pid 5 == Ok 20)
    assert (ask pid 0 == Err ActorDied)
    assert (ask pid 5 == Err ActorDied)
    assert (ask (divider ()) 5 == Ok 20)
