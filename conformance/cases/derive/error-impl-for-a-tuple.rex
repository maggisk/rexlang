-- rejects:
--   (a, b) already has an impl of Ord, as all built-in types do

impl Ord (a, b) where
    compare _ _ = EQ

export
main _ = 0
