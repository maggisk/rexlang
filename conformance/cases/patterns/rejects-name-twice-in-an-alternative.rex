-- A name can only be twice in different alternatives.
-- rejects:
--   the pattern uses the name 'x' twice
-- marks:
--   x
type P = P Int Int | Q Int

f p =
    match p
        when Q x | P x x ->
            x

main _ = 0
