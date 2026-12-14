-- Actors that end at about the moment in which others send, call, watch and wait with a timeout. Each line has the number of
-- times in which something was lost, came twice or came in the wrong order.
-- expect:
--   askers 0
--   watchers 0
--   last words 0
--   timeouts 0

import Std:IO (println)
import Std:List (map, range, filter, length, sum)
import Std:Parallel (pmap)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall, monitor)
import Std:Result (Ok, Err)
import Std:Maybe (Just, Nothing)

type Msg = Ask (Pid Int) | Down Int | Note Int | Stop

work : Int -> Int -> Int
work n total = if n == 0 then total else work (n - 1) (total + n % 3)

-- answers n questions, then ends with some unread
brief : Int -> Pid Msg
brief n = spawn \me ->
    let rec loop left =
        if left == 0 then
            ()
        else
            match receive me
                when Ask reply ->
                    let _ = send reply left
                    in loop (left - 1)
                when _ ->
                    loop left
    in loop n

answered r =
    match r
        when Ok _ ->
            1
        when Err _ ->
            0

-- 6 askers for 4 answers: exactly 4 get one
askers : Int -> Int
askers i =
    let
        target = brief 4
        counts = pmap (\k -> let _ = work (i * k % 200) 0 in answered (tryCall target Ask)) (range 0 6)
    in if sum counts == 4 then 0 else 1

-- everybody who watches hears of the end exactly once, after the last words
watchers : Int -> Int
watchers i =
    let
        target = spawn \me ->
            let rec loop others =
                match receive me
                    when Stop ->
                        map (\o -> send o (Note 1)) others
                    when Ask _ ->
                        loop others
                    when _ ->
                        loop others
            in loop []
        bad = pmap (\k ->
            call (spawn \own ->
                let
                    first = receive own
                    _ = work (i * k % 300) 0
                    _ = monitor own target (Down k)
                    _ = if k == 2 then send target Stop else ()
                    got = receive own
                    more = receiveTimeout own 0
                in
                match (first, got, more)
                    when (Ask reply, Down n, Nothing) ->
                        send reply (if n == k then 0 else 1)
                    when (Ask reply, _, _) ->
                        send reply 1
                    when _ ->
                        ()) Ask) (range 0 5)
    in sum bad

-- what is sent before the end of the target, and with the end after it
lastWords : Int -> Int
lastWords i =
    call (spawn \own ->
        let
            first = receive own
            target = spawn \_ ->
                let
                    _ = work (i % 100) 0
                    _ = send own (Note 1)
                in send own (Note 2)
            _ = work (i % 130) 0
            _ = monitor own target (Down 3)
            a = receive own
            b = receive own
            c = receive own
        in
        match (first, a, b)
            when (Ask reply, Note 1, Note 2) ->
                send reply (isDown c)
            when (Ask reply, _, _) ->
                send reply 1
            when _ ->
                ()) Ask

-- a message at about the time at which the waiting ends: it comes once, sooner or later
timeouts : Int -> Int
timeouts i =
    call (spawn \own ->
        let
            first = receive own
            _ = spawn \o ->
                let
                    _ = receiveTimeout o 1
                    _ = work (i % 2000) 0
                in send own (Note 1)
            a = receiveTimeout own 1
            b = match a
                when Just _ ->
                    receiveTimeout own 2
                when Nothing ->
                    receiveTimeout own 3000
        in
        match first
            when Ask reply ->
                send reply (one a b)
            when _ ->
                ()) Ask

isDown c =
    match c
        when Down 3 ->
            0
        when _ ->
            1

one a b =
    match (a, b)
        when (Just _, Nothing) ->
            0
        when (Nothing, Just _) ->
            0
        when _ ->
            1

times : Int -> (Int -> Int) -> Int
times n f = sum (pmap (\k -> sum (map (\i -> f (i * 7 + k)) (range 0 (n / 8)))) (range 0 8))

export
main _ =
    let
        _ = println "askers ${times 4000 askers}"
        _ = println "watchers ${times 4000 watchers}"
        _ = println "last words ${times 16000 lastWords}"
        _ = println "timeouts ${times 4000 timeouts}"
    in 0
