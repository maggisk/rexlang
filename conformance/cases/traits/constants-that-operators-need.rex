-- An operator can lead to a constant through an impl, and so can a string.
-- expect:
--   true <3> [<3>] true

import Std:IO (println)

same = Near 1 == Near 3

text = "${Near 3} ${[Near 3]}"

-- through a derived impl
order = Pair (Near 1) < Pair (Near 9)

type Pair = Pair Near

type Near = Near Int

impl Eq Near where
    eq a b = distance a b < tolerance

impl Ord Near where
    compare a b =
        if distance a b < tolerance then
            EQ
        else
            LT

impl Show Near where
    show near =
        match near
            when Near n ->
                open ++ show n ++ ">"

open = "<"

tolerance = size [1, 2, 3, 4]

size xs =
    match xs
        when [] ->
            0
        when [_|rest] ->
            1 + size rest

distance a b =
    match (a, b)
        when (Near x, Near y) ->
            if x > y then
                x - y
            else
                y - x

export
main _ =
    let _ = println "${same} ${text} ${order}"
    in 0
