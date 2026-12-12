-- total needs its value to call scale, which needs total.
-- rejects:
--   total -> scale -> total

scale n = total + n

total = scale 1

export
main _ =
    total
