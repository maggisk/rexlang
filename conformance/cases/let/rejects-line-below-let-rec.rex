-- A line below let rec would be a part of the last definition.
-- rejects:
--   after 'let rec', there can only be definitions with 'and' between them. This line goes into a let of its own, after 'in'
-- shows:
--   println "never"

import Std:IO (println)

export
main _ =
    let
        rec go n = n
        println "never"
    in go 0
