-- rejects:
--   'describe'
--   Shape
--   Animal

trait Shape a where
    describe : a -> String

trait Animal a where
    describe : a -> String

export
main _ =
    0
