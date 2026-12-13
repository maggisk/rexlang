-- A constant that keeps a constraint is worked out for each use, with the impls of that
-- use. One that has no constraint is worked out once, before it is used, and one that
-- nothing uses with a certain type is not worked out for that type.
-- expect:
--   table
--   start
--   [7] [a]
--   making 7
--   making a
--   7 a
--   making 7
--   7
--   <7> <a> <[7]>
--   2 2
--   [[]] []
--   done

import Std:IO (println)

trait Make a where
    make : a

impl Make Int where
    make = 7

impl Make String where
    make = "a"

impl Make [a] where
    make = [make]

-- with a signature, it can do something
loud : (Make a, Show a) => a
loud =
    let
        x = make
        _ = println ("making " ++ show x)
    in x

single : Make a => [a]
single = [make]

-- without one, it only keeps a constraint if working it out does nothing
quoted = around "<" ">"

around left right x = left ++ show x ++ right

-- this would stop the program
never : (Make a, Show a) => a
never = error "nobody asked for this"

table =
    let _ = println "table"
    in [1, 2]

length xs =
    match xs
        when [] ->
            0
        when [_|rest] ->
            1 + length rest

empty : Ord a => [a]
empty = []

numbers : [Int]
numbers = single

texts : [String]
texts = single

export
main _ =
    let
        _ = println "start"
        _ = println (show numbers ++ " " ++ show texts)
        n = loud + 0
        s = loud ++ ""
        _ = println (show n ++ " " ++ s)
        _ = println (show (loud + 0))
        _ = println (quoted 7 ++ " " ++ quoted "a" ++ " " ++ quoted [7])
        _ = println "${length table} ${length table}"
        none = if compare empty [1] == LT then empty else [1]
        _ = println (show [empty] ++ " " ++ show none)
        _ = println "done"
    in 0
