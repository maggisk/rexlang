-- The error stands at the line with the field.
-- rejects:
--   (Int, Int) is not a record type, so it has no field 'first'
-- shows:
--   ).first

swap =
    (
        (1, 2)
    ).first

main _ = 0
