-- The impl for Shared makes an actor before it returns the function. counter = next is the
-- same, also if it stands before the impl: f is one function, and its uses share one actor.
-- expect:
--   started with 0
--   0 1 2

import Std:IO (println)
import Std:Process (spawn, send, receive, call)

-- an impl that makes an actor first: each f shares one counter
trait Counter a where
    next : a -> () -> Int

impl Counter Int where
    next n _ = n

counter : Counter a => a -> () -> Int
counter = next

type Shared = Shared

impl Counter Shared where
    next _ =
        let _ = println "started with ${counter 0 ()}"
        in
        let rec loop n me = match receive me
            when reply ->
                let _ = send reply n
                in loop (n + 1) me
        in
        let pid = spawn (loop 0)
        in \_ -> call pid (\reply -> reply)

export
main _ =
    let f = counter Shared
    in
    let _ = println "${f ()} ${f ()} ${f ()}"
    in 0
