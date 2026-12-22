-- A definition whose parameters go on in the next line looks like a call with a definition below it.
-- rejects:
--   All lines of a let start in the same column. If this is one definition, all its parameters have to be in the line of its name
-- shows:
--   b = a + b

g x =
    let
        add a
            b = a + b
    in add x 2

export
main _ = g 1
