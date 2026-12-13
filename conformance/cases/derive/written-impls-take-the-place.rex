-- A written impl counts wherever the type is: alone, in other types and through other impls. A
-- written one can also use a derived one.
-- expect:
--   #1 [#1] Just #1 Deck { top = #1, rest = [#2] }
--   true false LT EQ
--   true EQ
--   <Deck { top = #1, rest = [] }>
--   Config { f = any }
--   true

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)

type Card = { id : Int, title : String }

impl Show Card where
    show card = "#" ++ show card.id

-- Only the number counts, and backwards
impl Eq Card where
    eq a b = eq a.id b.id

impl Ord Card where
    compare a b = compare b.id a.id

type Deck = { top : Card, rest : [Card] }

type Box = Box Deck

impl Show Box where
    show box =
        match box
            when Box deck ->
                "<" ++ show deck ++ ">"

-- With an impl for the type of a field, a type with a function in it can be compared
type Any = Any (Int -> Int)

impl Show Any where
    show _ = "any"

impl Eq Any where
    eq _ _ = true

type Config = { f : Any }

export
main _ =
    let
        one = Card 1 "a"
        same = Card 1 "b"
        two = Card 2 "a"
        _ = println (show one ++ " " ++ show [one] ++ " " ++ show (Just one) ++ " " ++ show (Deck one [two]))
        _ = println (show (eq (Deck one []) (Deck same [])) ++ " " ++ show (eq (Just one) (Just two)) ++ " " ++ show (compare (Deck two []) (Deck one [])) ++ " " ++ show (compare [one] [same]))
        _ = println (show (eq (Box (Deck one [])) (Box (Deck same []))) ++ " " ++ show (compare (Box (Deck one [])) (Box (Deck same []))))
        _ = println (show (Box (Deck one [])))
        _ = println (show (Config { f = Any (\x -> x) }))
        _ = println (show (eq (Config { f = Any (\x -> x) }) (Config { f = Any (\x -> x + 1) })))
    in 0
