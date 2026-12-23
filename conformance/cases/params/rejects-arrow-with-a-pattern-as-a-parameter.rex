-- f (x)<-1 at the start of a line is no comparison, and no definition either.
-- rejects:
--   'f <- ...' takes the value out of a Result or a Maybe, so it has no parameters. For a function, write '=' in place of '<-'
-- shows:
--   f (x)<-1

g f x =
    let
        f (x)<-1
    in 1

export
main _ = 0
