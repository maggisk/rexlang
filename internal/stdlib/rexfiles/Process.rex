import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

-- Actors. docs/actors-spec.md has the rules.


-- | The address of an actor that takes messages of type a.
export external type Pid a


-- | Start an actor: a function that runs on its own. It gets its own address.
export external spawn : (Pid a -> b) -> Pid a


-- | Put a message into the mailbox of an actor. This never waits. If the actor has ended, nothing happens.
export external send : Pid a -> a -> ()


-- | Take the oldest message out of your own mailbox, or wait for one.
export external receive : Pid a -> a


-- | The same, but wait no longer than a number of milliseconds. With 0 it does not wait at all.
export external receiveTimeout : Pid a -> Int -> Maybe a


-- | Send an actor a message that says where the answer goes, and wait for it.
--
--     call counter Get
--
-- If the actor has ended, or ends without an answer, the caller fails.
export external call : Pid b -> (Pid a -> b) -> a


export type CallError = ActorDied


-- | Like call, but the result says whether there was an answer.
export external tryCall : Pid b -> (Pid a -> b) -> Result a CallError


-- | Once the second actor has ended, send a message to the first one. If it has ended already, do it now.
export external monitor : Pid a -> Pid b -> a -> ()

test "spawn and call" =
    let pid = spawn \me ->
            let (replyPid, value) = receive me
            in send replyPid (value * 2)
    in let result = call pid (\replyPid -> (replyPid, 21))
    in assert (result == 42)

test "send and receive" =
    let pid = spawn \me ->
            let rec loop total =
                    let (replyPid, n) = receive me
                    in if n == 0 then
                        send replyPid total
                    else
                        loop (total + n)
            in loop 0
    in let _ = send pid (spawn (\_ -> ()), 10)
    in let _ = send pid (spawn (\_ -> ()), 20)
    in let result = call pid (\replyPid -> (replyPid, 0))
    in assert (result == 30)

test "tryCall" =
    let pid = spawn \me -> send (receive me) 1
    in
    let _ = assert (tryCall pid (\reply -> reply) == Ok 1)
    in assert (tryCall pid (\reply -> reply) == Err ActorDied)

test "monitor" =
    let watcher = spawn \me ->
            let
                worker = spawn \_ -> ()
                _ = monitor me worker Nothing
                first = receive me
                second = receive me
            in
            match (first, second)
                when (Nothing, Just reply) ->
                    send reply "ended"
                when (Just reply, Nothing) ->
                    send reply "ended"
                when _ ->
                    ()
    in assert (call watcher Just == "ended")

test "receiveTimeout" =
    let pid = spawn \me ->
            let
                reply = receive me
                nothing = receiveTimeout me 1
            in send reply (nothing |> isNothing)
    in assert (call pid (\reply -> reply))

isNothing m =
    match m
        when Nothing ->
            true
        when Just _ ->
            false
