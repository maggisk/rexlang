-- Loops that run for long use no more memory or stack than short ones: sending to itself, two actors that answer
-- each other, and states that are functions.
-- expect:
--   1000000
--   200000
--   100000
-- timeout: 20s

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Count Int | Ask (Pid Int)

countsAlone = spawn \me ->
    match receive me
        when Ask reply ->
            let
                _ = send me (Count 0)
                rounds = own me 1000000
            in send reply rounds
        when Count _ ->
            ()

own me most =
    match receive me
        when Count n ->
            if n == most then
                n
            else
                let _ = send me (Count (n + 1))
                in own me most
        when Ask _ ->
            own me most

type Ball = Ball Int (Pid Ball) | Start (Pid Int) (Pid Ball)

player : Pid Int -> Pid Ball -> ()
player done me =
    match receive me
        when Ball n from ->
            if n == 200000 then
                send done n
            else
                let _ = send from (Ball (n + 1) me)
                in player done me
        when Start _ _ ->
            ()

type State = State (Pid Int -> Int -> State) | Done Int

red : Pid Int -> Int -> State
red me n = if receive me == 0 then Done n else State green

green : Pid Int -> Int -> State
green me n =
    let _ = receive me
    in if n >= 100000 then Done n else State red

run : Pid Int -> Int -> State -> Int
run me n state =
    match state
        when Done result ->
            result
        when State next ->
            let _ = send me (n + 1)
            in run me (n + 1) (next me n)

idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

export
main _ =
    let
        _ = println "${call countsAlone Ask}"
        rounds = call idle \reply ->
            let
                a = spawn (player reply)
                b = spawn (player reply)
            in send a (Ball 0 b)
        _ = println "${rounds}"
        states = call idle \reply ->
            let _ = spawn \me -> send reply (run me 0 (State green))
            in ()
        _ = println "${states}"
    in 0
