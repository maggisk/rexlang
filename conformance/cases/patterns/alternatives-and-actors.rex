-- The body of an arm with alternatives can wait for a message.
-- expect:
--   6
--   ended
import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Message = Add Int (Pid Int) | Twice (Pid Int) Int | Stop (Pid Int) | Quit (Pid Int)

counter total me =
    match receive me
        when Add n from | Twice from n ->
            let
                more = receive me |> value
                sum = total + n + more
                send from sum
            in counter sum me
        when Stop from | Quit from ->
            send from total

value message =
    match message
        when Add n _ | Twice _ n ->
            n
        when Stop _ | Quit _ ->
            0

main _ =
    let
        actor = spawn (counter 0)
        n = call actor (\me -> let send actor (Add 1 me) in Twice me 5)
        println n
        end = call actor Quit
        println (if end == n then "ended" else "wrong")
    in 0
