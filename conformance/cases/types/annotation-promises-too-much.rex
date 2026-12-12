-- A signature may not promise more than the body delivers. With f : a -> b
-- accepted, any value could be read as any type.
-- rejects:
--   annotation
--   'f'

f : a -> b
f x = x

export
main _ =
    0
