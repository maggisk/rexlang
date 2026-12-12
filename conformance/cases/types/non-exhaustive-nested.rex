-- rejects:
--   non-exhaustive

import Std:Maybe (Just, Nothing)

f pair =
    match pair
        when (Just _, _) ->
            1
        when (_, Just _) ->
            2

export
main _ =
    f (Nothing, Nothing)
