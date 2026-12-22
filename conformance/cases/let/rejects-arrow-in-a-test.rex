-- In a test there is nothing that an Err could end, unless the let has an in.
-- rejects:
--   '<-' cannot be used in a test without a let that has an 'in': there is nothing that an Err or Nothing could end. Use 'match' to say what happens then. (To compare with a negative number, write x < -1)
-- shows:
--   let x <- Just 1

import Std:Maybe (Just)

main _ = 0

test "arrow" =
    let x <- Just 1
    assert x == 1
