-- Two records have a name field. The annotation says which one u is.
-- expect:
--   hi Ann

import Std:IO (println)

type User = { name : String, age : Int }
type Pet = { name : String, kind : String }

greet : User -> String
greet u = "hi " ++ u.name

export
main _ =
    let _ = println (greet (User { name = "Ann", age = 1 }))
    in 0
