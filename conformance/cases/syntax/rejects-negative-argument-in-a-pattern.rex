-- rejects:
--   a negative number needs parentheses here: Just (-1)
-- shows:
--   when Just -1 ->

import Std:Maybe (Just)

f x =
    match x
        when Just -1 ->
            1
        when _ ->
            0

main _ = 0
