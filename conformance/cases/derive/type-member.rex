-- Type:method works for derived impls. If a trait of this module has a method with the same
-- name, then what somebody wrote for the type comes first.
-- expect:
--   Card { id = 1 } true LT
--   [Card { id = 1 }, Card { id = 2 }]
--   Boxed Card { id = 1 }
--   a card

import Std:IO (println)
import Std:List (map)

type Card = { id : Int }

type Box a = Boxed a

type Note = Note

trait Describe a where
    compare : a -> String

impl Describe Note where
    compare _ = "a card"

export
main _ =
    let
        _ = println (Card:show (Card 1) ++ " " ++ show (Card:eq (Card 1) (Card 1)) ++ " " ++ show (Card:compare (Card 1) (Card 2)))
        _ = println ("[" ++ join (map Card:show [Card 1, Card 2]) ++ "]")
        _ = println (Box:show (Boxed (Card 1)))
        _ = println (Note:compare Note)
    in 0

join texts =
    match texts
        when [text] ->
            text
        when [text|rest] ->
            text ++ ", " ++ join rest
        when [] ->
            ""
