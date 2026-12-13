-- One actor cannot hold a String for one sender and an Int for another.
-- rejects:
--   String

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Cell a = Set a | Get (Pid a)

run me =
    let rec loop state =
        match receive me
            when Set value ->
                loop [value]
            when Get from ->
                match state
                    when [value] ->
                        let _ = send from value
                        in loop state
                    when _ ->
                        loop state
    in loop []

cell = spawn run

export
main _ =
    let
        _ = send cell (Set "s")
        _ = println "${1 + call cell (\from -> Get from)}"
    in 0
