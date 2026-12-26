-- monitor sends its message once the target has ended, after everything that the target itself has sent. If
-- the target has ended before, the message comes at once.
-- expect:
--   [one, two, three, ended]
--   [ended]
--   [first, second]
--   [failed]
--   [from outside]
--   [still there]
--   [only this one]
--   [a message, ended]
--   [first, second]
-- logs:
--   in an actor: error: boom (line 79)

import Std:IO (println)
import Std:Process (Pid, spawn, receive, receiveTimeout, send, call, monitor)
import Std:Maybe (Just, Nothing)

-- the next messages
take : Pid String -> Int -> [String]
take me n =
    if n == 0 then
        []
    else
        let msg = receive me
        in msg :: take me (n - 1)

-- never ends and never answers
idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

-- runs a function in an actor of its own, and returns what it returns
inActor : (Pid a -> b) -> b
inActor f =
    call idle \reply ->
        let _ = spawn \me -> send reply (f me)
        in ()

-- waits until an actor has ended
waitFor pid =
    inActor \me ->
        let _ = monitor me pid ()
        in receive me

export
main _ =
    let
        _ = println "${inActor (\me ->
            let
                worker = spawn \own ->
                    let
                        _ = receive own
                        _ = send me "one"
                        _ = send me "two"
                    in send me "three"
                _ = monitor me worker "ended"
                _ = send worker ()
            in take me 4)}"
        _ = println "${inActor (\me ->
            let
                worker = spawn \_ -> ()
                _ = waitFor worker
                _ = monitor me worker "ended"
            in take me 1)}"
        _ = println "${inActor (\me ->
            let
                worker = spawn receive
                _ = monitor me worker "first"
                _ = monitor me worker "second"
                _ = send worker ()
            in take me 2)}"
        _ = println "${inActor (\me ->
            let
                worker = spawn \own -> error (receive own)
                _ = monitor me worker "failed"
                _ = send worker "boom"
            in take me 1)}"
        _ = println "${inActor (\me ->
            let
                worker = spawn receive
                _ = spawn \_ ->
                    let _ = monitor me worker "from outside"
                    in send worker ()
            in take me 1)}"
        -- The watcher of the first monitor is gone when the worker ends, and nothing comes of the second one before
        _ = println "${inActor (\me ->
            let
                worker = spawn receive
                gone = spawn \_ -> ()
                _ = waitFor gone
                _ = monitor gone worker "nobody gets this"
                _ = monitor me worker "too early"
            in
            match receiveTimeout me 5
                when Just msg ->
                    [msg]
                when Nothing ->
                    ["still there"])}"
        -- Here the first watcher ends after it was told to watch, but before the worker
        _ = println "${inActor (\me ->
            let
                worker = spawn receive
                brief = spawn receive
                _ = monitor brief worker "nobody gets this"
                _ = send brief "end"
                _ = waitFor brief
                _ = monitor me worker "only this one"
                _ = send worker ()
            in take me 1)}"
        -- An actor that watches itself, and two that watch each other, so that one ends because the other does
        _ = println "${inActor (\me ->
            let
                worker = spawn \own ->
                    let
                        _ = monitor own own ()
                        _ = monitor own own ()
                    in receive own
                _ = monitor me worker "ended"
                _ = send me "a message"
                _ = send worker ()
            in take me 2)}"
        _ = println "${inActor (\me ->
            let
                first = spawn receive
                second = spawn receive
                _ = monitor first second ()
                _ = monitor second first ()
                _ = monitor second second ()
                _ = monitor me first "first"
                _ = monitor me second "second"
                _ = send first ()
            in
            match take me 2
                when ["second", "first"] ->
                    ["first", "second"]
                when inOrder ->
                    inOrder)}"
    in 0
