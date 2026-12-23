-- f (a, b) is a call, and f (a, b) = e a definition. (a, b) = e takes a value apart.
-- expect:
--   call 1 2
--   call 3 4
--   local 5 6
--   7
--   8
--   (9, 10)
--   9
--   unit
--   unit
--   t
--   true

import Std:IO (println)

type Card = { title : String, done : Bool }

show2 (a, b) =
    println "call ${a} ${b}"

same (x) = x

both ((a, b)) = a

unit () = "unit"

title (Card {
    title = t,
    done = _
}) =
    t

export
main _ =
    let
        show2 (1, 2)
        show2
            (3, 4)
        show3 (a, b) = println "local ${a} ${b}"
        show3 (5, 6)
        (a, b) = (7, 8)
        println a
        println b
        println (same (9, 10))
        println (both (9, 10))
        println (unit ())
        unit2 () = unit ()
        println (unit2 ())
        done (Card {
            done = d
        }) = d
        card = Card { title = "t", done = true }
        println (title card)
        println (done card)
    in 0
