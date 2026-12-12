-- The error says which types are numbers.
-- rejects:
--   Num
--   Int
--   Float

type Money = Money Int

impl Num Money where
    add a b = a

export
main _ =
    0
