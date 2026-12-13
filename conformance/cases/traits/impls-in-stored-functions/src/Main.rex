-- A function in a record, a list or a variable keeps the impls that it was made with, also
-- in a module that does not know them.
-- expect:
--   blue other
--   [blue, red]! other
--   1 same
--   (red, [red]) (1, [1])
--   3 blue
--   1 [2] three

import Std:IO (println)
import Std:Maybe (Just, Nothing)
import Shapes (Item, item, itemOf, describe, later, counter)

type Color = Red | Blue

impl Show Color where
    show c =
        match c
            when Red ->
                "red"
            when Blue ->
                "blue"

-- nobody is equal, so that this is not mistaken for the built-in comparison
impl Eq Color where
    eq _ _ = false

run : (() -> String) -> String
run f = f ()

applyAll fs =
    match fs
        when [] ->
            ""
        when [f] ->
            f ()
        when [f|rest] ->
            f () ++ " " ++ applyAll rest

export
main _ =
    let
        _ = println (describe (item Blue))
        _ = println (describe (itemOf [Blue, Red]))
        _ = println (describe (item 1))
        _ = println (run (later Red) ++ " " ++ run (later 1))
        _ =
            match counter 3
                when Just f ->
                    println (f Blue)
                when Nothing ->
                    println "nothing"
        _ = println (applyAll [\_ -> show 1, \_ -> show [2], \_ -> show "three"])
    in 0
