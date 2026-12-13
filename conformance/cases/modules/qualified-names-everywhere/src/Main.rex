-- expect:
--   3 3
--   A.Model
--   4 5
--   2

import Std:IO (println)
import Shapes as S

type Dot = Dot

impl S.Shape Dot where
    area _ = 2

total : S.Shape a => a -> S.Size -> Int
total shape size =
    match size
        when S.Size { width = w } ->
            S.area shape + w

export
main _ =
    let
        size = S.Size { width = 1, height = 2 }
        _ = println "${total Dot size} ${S.origin.width + 3}"
        _ = println (S.Size:show size)
        bigger = { size | width = 4, height = 5 }
        _ = println "${bigger.width} ${bigger.height}"
        _ = match [S.Round 2, S.Flat]
            when [(S.Round n) | _] ->
                println "${n}"
            when _ ->
                println "no"
    in 0
