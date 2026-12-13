-- Local functions in each other, of which each is called at the end and also used as a value,
-- and the innermost one leads back to the start.
-- expect:
--   1728 880 1872

import Std:IO (println)

same f = f

-- d is in c, c in b and b in a. Each is called at the end of what is around it, or passed on
-- in some rounds. d goes on with next, which is in a, and that starts again
start n total =
    let a i =
        let next k =
            if k <= 0 then
                total
            else
                start (k - 1) (total + i)
        in
        let b j =
            let c k =
                let d l =
                    if l <= 0 then
                        total * 2
                    else
                        next (l - 1)
                in
                if k % 2 == 0 then
                    same d (k - 1)
                else
                    d (k - 1)
            in
            if j % 3 == 0 then
                same c (j - 1)
            else
                c (j - 1)
        in
        if i % 5 == 0 then
            same b (i - 1)
        else
            b (i - 1)
    in
    if n % 7 == 0 then
        same a (n - 1)
    else
        a (n - 1)

export
main _ =
    let _ = println "${start 100 0} ${start 101 0} ${start 104 1}"
    in 0
