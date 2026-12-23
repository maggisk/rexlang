-- Names that do not exist are all reported at once, also two in one definition.
-- rejects:
--   unbound variable: lenght
--   unknown type 'Strin'. Did you mean 'String'?
-- marks:
--   Strin
--   lenght
--   nothing

name : Strin
name = "a"

size x =
    lenght x + nothing

main _ =
    0
