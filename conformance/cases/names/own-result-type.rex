-- Std:IO also works with a Result, but a program that only prints can have a
-- type of that name, with other constructors.
-- expect:
--   ok 2
--   pending

import Std:IO (println)

type Result a b = Ok a | Err b | Pending

impl Show (Result a b) where
    show r =
        match r
            when Ok x ->
                "ok " ++ show x
            when Err x ->
                "err " ++ show x
            when Pending ->
                "pending"

next : Result Int String -> Result Int String
next r =
    match r
        when Ok n ->
            Ok (n + 1)
        when other ->
            other

export
main _ =
    let
        _ = println (show (next (Ok 1)))
        _ = println (show (next Pending))
    in 0
