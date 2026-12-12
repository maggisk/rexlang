-- expect:
--   square 4

import Std:IO (println)

trait Shape a where
    area : a -> Int
    name : a -> String

type Square = Square Int

impl Shape Square where
    area s =
        match s
            when Square side ->
                side * side
    name _ = "square"

describe : Shape a => a -> String
describe s = name s ++ " ${area s}"

export
main _ =
    let _ = println (describe (Square 2))
    in 0
