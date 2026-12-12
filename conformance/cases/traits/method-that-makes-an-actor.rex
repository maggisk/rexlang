-- Whatever the impl of make does, c is one actor.
-- rejects:
--   Pid Int
--   Pid String

import Std:Process (Pid)

trait Maker a where
    make : a -> Pid b

two : Maker a => a -> (Pid String, Pid Int)
two m =
    let c = make m
    in (c, c)

export
main _ =
    0
