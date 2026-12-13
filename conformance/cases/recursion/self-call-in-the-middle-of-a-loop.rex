-- A loop can also call itself where the result is not its own, such as under an if in a let.
-- expect:
--   169

import Std:IO (println)

type T = L | N T Int T

-- a loop that also calls itself where its result is not the end
walk t acc = match t
    when L -> acc
    when N l x r ->
        let a = if x > 1 then walk l 0 else 0 - 1
        in
        let b = match l
            when L -> 0
            when N q _ _ -> walk q 1
        in walk r (acc + a * 10 + b + x)

export
main _ =
    let _ = println "${walk (N (N (N L 2 L) 3 L) 4 (N L 5 (N (N L 1 L) 6 L))) 0}"
    in 0
