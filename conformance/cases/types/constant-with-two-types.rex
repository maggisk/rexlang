-- It is worked out once, so it has one type. The message names it, although the error
-- is at a use.
-- rejects:
--   argument 1 of 'greet' must be Int, but this is String
--   'greet' has one type for all uses, because the type needs Show
--       greet : Show a => a -> String
-- shows:
--   greet "two"

import Std:IO (println, readLine)

greet =
    let name = readLine "name? "
    in \x -> println (name ++ show x)

export
main _ =
    let
        _ = greet 1
        _ = greet "two"
    in 0
