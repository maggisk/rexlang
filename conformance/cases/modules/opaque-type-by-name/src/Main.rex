-- The name of an opaque type can be used, though its constructor cannot.
-- expect:
--   a@b.c

import Std:IO (println)
import Email (Email, make)

type User = { name : String, email : Email }

address : User -> Email
address user = user.email

export
main _ =
    let _ = println (show (address (User { name = "Ann", email = make "a@b.c" })))
    in 0
