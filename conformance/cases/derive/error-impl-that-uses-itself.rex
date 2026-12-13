-- == on two values of a type is its impl of Eq, so an impl that is == would never end.
-- rejects:
--   in impl Eq Card, 'eq' uses (==) for the values that it gets
--   leave the impl out
-- shows:
--   eq a b = a == b

type Card = { id : Int }

impl Eq Card where
    eq a b = a == b

export
main _ = 0
