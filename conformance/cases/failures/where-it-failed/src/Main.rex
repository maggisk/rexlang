-- A failure says where in the source it happened. The file is only missing if it is the one that the
-- program starts with. Failures in the standard library say nothing: that place helps nobody.
-- expect:
--   caught
--   the end
-- logs:
--   in an actor: error: division by zero (line 4 of src/Parts.rex)
--   in an actor: error: division by zero (line 9 of src/Parts.rex)
--   in an actor: error: modulo by zero (line 44)
--   in an actor: error: as a value (line 46)
--   in an actor: error: in a pipe (line 50)
--   in an actor: error: foldl1: empty list

import Std:IO (println)
import Std:List (map, foldl1)
import Std:Process (spawn, receive, send, tryCall)
import Std:Result (Ok, Err, DivisionByZero, try)
import Parts (half, ratio)

-- runs something in an actor, and waits until that has ended
ends : (Int -> Int) -> ()
ends work =
    let
        actor = spawn \me ->
            let n = work 0
            in send (receive me) n
        _ = tryCall actor (\reply -> reply)
    in ()

export
main _ =
    let
        println (match try (\_ -> half 0)
            when Err DivisionByZero ->
                "caught"
            when _ ->
                "not caught")
        ends half
        ends (ratio 1)
        ends \n ->
            let
                a = 7

            in a % n
        ends \_ ->
            let texts = map error ["as a value"]
            in texts |> foldl1 (\a _ -> a)
        ends \_ ->
            "in a pipe"
                |> error
        ends \_ ->
            foldl1 (\a _ -> a) []
        println "the end"
    in 0
