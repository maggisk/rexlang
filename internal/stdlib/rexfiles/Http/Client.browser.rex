-- Http.Client in a browser: fetch(), in Client.mjs

import Std:Process (Pid, call, receive, send, spawn)


-- | Ask, and call the function with the answer later.
external start : String -> String -> [(String, String)] -> String -> Int -> (Result Answer String -> ()) -> ()

type alias Answer = (Int, [(String, String)], String)

type Step = Ask (Pid (Result Answer String)) | Answered (Result Answer String)


-- JavaScript cannot wait, but an actor can
exchange method url headers body timeout =
    let asker = spawn \me ->
            match receive me
                when Ask reply ->
                    let start method url headers body timeout (\answer -> send me (Answered answer))
                    in
                    match receive me
                        when Answered answer ->
                            send reply answer
                        when Ask _ ->
                            ()
                when Answered _ ->
                    ()
    in call asker Ask
