-- A pattern can reuse the name of the value it takes apart.
-- expect:
--   3
--   1
--   [2, 3] 1

import Std:IO (println)
import Std:Maybe (Just, Nothing)

type P = P Int Int

addP p =
    match p
        when P p q ->
            p + q

unwrap x =
    match x
        when Just x ->
            x
        when Nothing ->
            0

headAndList t =
    match t
        when [h|t] ->
            "${t} ${h}"
        when [] ->
            ""

export
main _ =
    let
        _ = println "${addP (P 1 2)}"
        _ = println "${unwrap (Just 1)}"
        _ = println (headAndList [1, 2, 3])
    in 0
