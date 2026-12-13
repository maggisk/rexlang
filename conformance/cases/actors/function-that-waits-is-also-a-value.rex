-- finish waits for a message and then goes back to server. Most calls of it are tail calls,
-- but one passes it on.
-- expect:
--   a 1
--   b 3
--   c 5
--   d 33
--   33
--   0

import Std:IO (println)
import Std:List (map, foldl)
import Std:Process (spawn, send, receive, call)

type Msg = Add Int (Int -> ()) | Get (Int -> ()) | Many [Int]

same f = f

server me total =
    let finish extra =
        let more = receive me
        in
        match more
            when Add n reply ->
                let _ = reply (n + extra)
                in server me (total + n + extra)
            when Get reply ->
                let _ = reply total
                in server me total
            when Many _ ->
                server me extra
    in
    match receive me
        when Add n reply ->
            let _ = reply n
            in if n == 5 then same finish 1000 else finish n
        when Get reply ->
            let _ = reply total
            in finish 0
        when Many ns ->
            server me (foldl (\a b -> a + b) total ns)

export
main _ =
    let
        pid = spawn (\me -> server me 0)
        show_ name n =
            println "${name} ${n}"
        _ = send pid (Add 1 (\n -> let _ = show_ "a" n in ()))
        _ = send pid (Add 2 (\n -> let _ = show_ "b" n in ()))
        _ = send pid (Many [10, 20])
        _ = send pid (Add 5 (\n -> let _ = show_ "c" n in ()))
        _ = send pid (Get (\n -> let _ = show_ "d" n in ()))
        _ = println "${call pid (\reply -> Get (\n -> send reply n))}"
        _ = send pid (Many [1])
        _ = println "${call pid (\reply -> Get (\n -> send reply n))}"
    in 0
