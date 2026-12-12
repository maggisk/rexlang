-- Values are compared by their last digit here.
-- expect:
--   true true false
--   true true
--   GT false true

import Std:IO (println)

type Digit = Digit Int

impl Eq Digit where
    eq a b =
        match (a, b)
            when (Digit x, Digit y) ->
                x % 10 == y % 10

impl Ord Digit where
    compare a b =
        match (a, b)
            when (Digit x, Digit y) ->
                compare (x % 10) (y % 10)

export
main _ =
    let
        _ = println "${eq (Digit 13) (Digit 3)} ${Digit 13 == Digit 3} ${Digit 13 != Digit 3}"
        _ = println "${[Digit 13] == [Digit 3]} ${(1, Digit 13) == (1, Digit 3)}"
        _ = println "${compare (Digit 19) (Digit 21)} ${Digit 19 < Digit 21} ${Digit 19 > Digit 21}"
    in 0
