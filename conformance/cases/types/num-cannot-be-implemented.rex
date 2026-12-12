-- rejects:
--   Num

type Money = Money Int

impl Num Money where
    add a b = a

export
main _ =
    0
