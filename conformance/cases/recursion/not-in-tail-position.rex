-- expect:
--   75025 2001000

import Std:IO (println)

fib n =
    if n < 2 then
        n
    else
        fib (n - 1) + fib (n - 2)

sum n =
    if n == 0 then
        0
    else
        n + sum (n - 1)

export
main _ =
    let _ = println "${fib 25} ${sum 2000}"
    in 0
