-- Impls of one module use those of others, derived and written ones in turn. A module that has
-- no use for the impl of its type does not need one for that.
-- expect:
--   Order { by = User { name = ann, email = a@..., role = Admin }, items = [Item 2 x] }
--   true false GT
--   Member User { name = ann, email = a@..., role = Admin }
--   LT LT

import Std:IO (println)
import Orders (Order, first, Member)
import Users (Admin, Guest)
import Users as U

export
main _ =
    let
        order = first ()
        _ = println (show order)
        _ = println (show (eq order (first ())) ++ " " ++ show (eq order { order | items = [] }) ++ " " ++ show (compare order { order | items = [] }))
        _ = println (show (Member order.by))
        _ = println (show (compare Admin Guest) ++ " " ++ show (compare order.by { order.by | role = U.Guest }))
    in 0
