-- An alternative that never matches has a warning of its own, and an arm with only such ones has one for all of it.
-- warns:
--   :14: unreachable alternative Red: what comes before it already matches every value that it matches
--   :16: unreachable pattern
--   :18: unreachable alternative Green
-- expect:
--   1
import Std:IO (println)

type Colour = Red | Green | Blue

f pair =
    match pair
        when (Red | Green | Red, 1) ->
            1
        when (Red, 1) | (Green, 1) ->
            2
        when (Green, 1) | (Blue | Green, 1) ->
            3
        when _ ->
            4

main _ =
    let println (f (Red, 1))
    in 0
