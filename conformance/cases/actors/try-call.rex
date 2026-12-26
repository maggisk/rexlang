-- tryCall says whether there was an answer. It is ActorDied if the actor has ended, or ends instead
-- of answering, whatever the reason.
-- expect:
--   Ok 42
--   Err ActorDied
--   Err ActorDied
--   Err ActorDied
--   Err ActorDied true
--   7
--   Ok 1
-- logs:
--   in an actor: error: boom (line 39)
--   in an actor: error: division by zero (line 43)

import Std:IO (println)
import Std:Process (Pid, CallError, ActorDied, spawn, receive, send, tryCall)
import Std:Result (Result, Ok, Err)

text : Result Int CallError -> Int
text r =
    match r
        when Ok n ->
            n
        when Err ActorDied ->
            7

export
main _ =
    let
        once = spawn \me -> send (receive me) 42
        _ = println "${tryCall once (\reply -> reply)}"
        -- it has ended
        second = tryCall once (\reply -> reply)
        _ = println "${second}"
        silent = spawn \me ->
            let _ = receive me
            in ()
        _ = println "${tryCall silent (\reply -> reply)}"
        fails = spawn \me -> send (receive me) (1 + error "boom")
        _ = println "${tryCall fails (\reply -> reply)}"
        divides = spawn \me ->
            let (reply, n) = receive me
            in send reply (1 / n)
        third = tryCall divides (\reply -> (reply, 0))
        _ = println "${third} ${third == Err ActorDied}"
        _ = println "${text second}"
        -- this actor never says anything, but the answer is there already
        _ = println "${tryCall (spawn \me -> receive me) (\reply -> let _ = send reply 1 in reply)}"
    in 0
