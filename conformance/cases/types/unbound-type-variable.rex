-- With a undeclared, a String could be put in a Box and read as an Int.
-- rejects:
--   type variable
--   Box

type Box = Box a

export
main _ =
    0
