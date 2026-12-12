-- rejects:
--   'area'
--   the trait Shape

trait Shape a where
    area : a -> Int

area x = 0

export
main _ =
    area "a"
