-- rejects:
--   a record needs parentheses here: Just (Task { done = true })
-- shows:
--   when Just Task { done = true } ->

import Std:Maybe (Just)

type Task = { done : Bool }

f x =
    match x
        when Just Task { done = true } ->
            1
        when _ ->
            0

main _ = 0
