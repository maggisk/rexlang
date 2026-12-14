-- Only an actor itself can read its mailbox. A pid says what is in there, so the mailbox of whoever runs
-- this could have values of another type.
-- expect:
--   Err ActorDied
--   Err ActorDied
--   Err ActorDied
--   Err ActorDied
--   start
-- fails:
--   in an actor: error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
--   in an actor: error: receiveTimeout got the pid of another actor. Only an actor itself can take messages out of its mailbox
--   in an actor: error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
--   in an actor: error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox
--   error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall)

numbers : Pid Int
numbers = spawn \me ->
    let rec loop n = loop (n + receive me)
    in loop 0

-- an actor that does something, and then would answer
doing f = spawn \me ->
    let
        reply = receive me
        _ = f me
    in send reply ()

-- gives others a function that reads its mailbox
type Lend = Lend (Pid (() -> Lend))

lender = spawn \me ->
    match receive me
        when Lend reply ->
            let _ = send reply (\_ -> receive me)
            in receive me

export
main _ =
    let
        _ = println "${tryCall (doing (\_ -> receive numbers)) (\reply -> reply)}"
        _ = println "${tryCall (doing (\_ -> receiveTimeout numbers 0)) (\reply -> reply)}"
        borrowed = call lender Lend
        _ = println "${tryCall (doing (\_ -> borrowed ())) (\reply -> reply)}"
        -- nor can who calls read what the answer goes to
        _ = println "${tryCall (doing (\_ -> call numbers (\reply -> receive reply))) (\reply -> reply)}"
        _ = println "start"
        _ = println "${receive numbers + 1}"
    in 0
