-- <- is not for a type of the module that is also called Result.
-- rejects:
--   the right side of '<-' has to be a Result or a Maybe, but this is Result Int a, which is another type with that name. '<-' only knows the Result of Std:Result, so use 'match' here
-- shows:
--   x <- Ok 1

type Result a e = Ok a | Err e

load _ =
    let x <- Ok 1
    in Ok x

main _ = 0
