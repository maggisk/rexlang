-- platform only declares something before a name and a colon at the top level.
-- expect:
--   1 2 3
--   4 5

import Std:IO (println)

type Machine = { platform : Int, name : Int }

platform : Int
platform = 1

export platform
double : Int -> Int
double platform = platform * 2

pair (platform, name) =
    let
        both = platform + name
        platform = both
    in platform

export
main _ =
    let
        println "${platform} ${double platform} ${pair (1, 2)}"
        machine = Machine { platform = 4, name = 5 }
        println "${machine.platform} ${machine.name}"
    in 0
