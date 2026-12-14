-- The call has ended when its target has, and only then do others hear of that end. So what a monitor sends, or somebody who was told by
-- one, is no answer any more. What comes before is one, also if the target has ended long ago.
-- expect:
--   Err ActorDied
--   Err ActorDied
--   Ok watched
--   Ok first

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, tryCall, monitor)

-- The target ends without an answer. The reply itself is the watcher
watches : Pid (Pid String) -> Pid String -> Pid String
watches target reply =
    let _ = monitor reply target "ended"
    in reply

-- The target gives the reply to somebody who hears of its end, and then answers
delegates : Pid (Pid String) -> ()
delegates me =
    let
        reply = receive me
        helper = spawn \own -> send (receive own) "too late"
    in monitor helper me reply

export
main _ =
    let
        target = spawn \me ->
            let _ = receive me
            in ()
        _ = println "${tryCall target (watches target)}"
        _ = println "${tryCall (spawn delegates) (\reply -> reply)}"
        -- this target has ended before
        _ = println "${tryCall target (\reply ->
            let _ = monitor reply target "watched"
            in reply)}"
        _ = println "${tryCall (spawn receive) (\reply ->
            let
                _ = send reply "first"
                _ = send reply "second"
            in reply)}"
    in 0
