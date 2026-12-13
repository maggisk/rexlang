-- An impl can call itself with its values in another order, to handle some cases only once.
-- expect:
--   true true false false true
--   LT GT EQ

import Std:IO (println)

type Size = Any | Exactly Int

-- Any fits everything
impl Eq Size where
    eq a b =
        match (a, b)
            when (Any, _) ->
                true
            when (_, Any) ->
                b == a
            when (Exactly x, Exactly y) ->
                x == y

type Level = Low | High

impl Ord Level where
    compare a b =
        match (a, b)
            when (Low, High) ->
                LT
            when (High, Low) ->
                if b < a then
                    GT
                else
                    EQ
            when _ ->
                EQ

export
main _ =
    let
        _ = println "${Any == Exactly 1} ${Exactly 1 == Any} ${Exactly 1 == Exactly 2} ${Exactly 1 != Any} ${Exactly 1 == Exactly 1}"
        _ = println "${compare Low High} ${compare High Low} ${compare Low Low}"
    in 0
