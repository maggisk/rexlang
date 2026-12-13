-- rejects:
--   the constant limit is defined through itself: limit -> eq of impl Eq Near -> limit

type Near = Near Int

limit = if Near 1 == Near 2 then 1 else 2

impl Eq Near where
    eq _ _ = limit == 1

export
main _ = 0
