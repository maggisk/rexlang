-- Whoever has the reply can answer. But a call watches the actor that it has asked: if that one ends
-- first, there is no answer. An answer that has come counts.
-- expect:
--   from the helper
--   Err ActorDied
--   Ok last words

import Std:IO (println)
import Std:Process (Pid, spawn, receive, send, call, tryCall)

helper = spawn \me ->
    let rec loop _ =
        let _ = send (receive me) "from the helper"
        in loop ()
    in loop ()

-- never answers
sink : Pid (Pid String)
sink = spawn \me ->
    let rec loop kept = loop (receive me :: kept)
    in loop []

passesOn to = spawn \me ->
    let rec loop _ =
        let _ = send to (receive me)
        in loop ()
    in loop ()

passesOnOnce to = spawn \me -> send to (receive me)

export
main _ =
    let
        _ = println (call (passesOn helper) (\reply -> reply))
        _ = println "${tryCall (passesOnOnce sink) (\reply -> reply)}"
        lastWords = spawn \me -> send (receive me) "last words"
        _ = println "${tryCall lastWords (\reply -> reply)}"
    in 0
