-- A loop passes the impl for a list on to another function in each round, at top level and in
-- a local function that has a type parameter of its own.
-- expect:
--   2000

import Std:IO (println)

lab x = show x

local xs =
    let rec go ys n = match ys
        when [] -> n
        when [y|r] -> if lab [y] == "" then 0 else go r (n + 1)
    in go xs 0

top ys n = match ys
    when [] -> n
    when [y|r] -> if lab [y] == "" then 0 else top r (n + 1)

upto n acc = if n == 0 then acc else upto (n - 1) (n :: acc)

export
main _ =
    let _ = println "${local (upto 1000 []) + top (upto 1000 []) 0}"
    in 0
