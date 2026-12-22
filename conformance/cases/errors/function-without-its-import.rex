-- For a function that the standard library has, the error shows the import to write.
-- rejects:
--   unbound variable: map. There is one in 6 modules of the standard library
--   import Std:List (map)
--   import Std:Maybe (map)
--   import Std:Result (map)
-- shows:
--   map double

double x = x * 2

export
main _ =
    let _ = map double [1, 2, 3]
    in 0
