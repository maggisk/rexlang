import Std:Process (Pid, spawn, receive, send)

export type Msg a = Set a | Get (Pid a)

run me =
    let rec loop state =
        match receive me
            when Set value ->
                loop [value]
            when Get from ->
                match state
                    when [value|_] ->
                        let _ = send from value
                        in loop state
                    when [] ->
                        loop state
    in loop []

worker = spawn run

export
store = worker
