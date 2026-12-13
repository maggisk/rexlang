-- expect:
--   5 6 7 8
--   1 2 3 4

import Std:IO (println)

type Point = { x : Int, y : Int }

type Line = { from : Point, to : Point }

type Drawing = { line : Line, count : Int }

text : Drawing -> String
text d = "${d.line.from.x} ${d.line.from.y} ${d.line.to.x} ${d.count}"

export
main _ =
    let
        line = Line { from = Point { x = 1, y = 2 }, to = Point { x = 3, y = 0 } }
        before = Drawing { line = line, count = 4 }
        after = { before | line.from.x = 5, line.from.y = 6, line.to.x = 7, count = 8 }
        _ = println (text after)
        _ = println (text before)
    in 0
