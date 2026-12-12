-- expect:
--   Ann is 30

import Std:IO (println)

type alias Name = String
type alias Entry a = (Name, a)

describe : Entry Int -> String
describe entry =
    match entry
        when (name, age) ->
            "${name} is ${age}"

export
main _ =
    let _ = println (describe ("Ann", 30))
    in 0
