-- A module can have traits called Eq, Ord and Show itself. Operators and strings have nothing
-- to do with those.
-- expect:
--   true false true
--   true false
--   Card 1 Card 1
--   own eq, own compare, own show

import Std:IO (println)
import Std:Prelude as P

trait Eq a where
    eq : a -> String

trait Ord a where
    compare : a -> String

trait Show a where
    show : a -> String

type Card = Card Int

type Digit = Digit Int

impl Eq Card where
    eq _ = "own eq"

impl Ord Card where
    compare _ = "own compare"

impl Show Card where
    show _ = "own show"

impl Eq Int where
    eq _ = "own eq for Int"

-- Only the last digit counts
impl P.Eq Digit where
    eq a b =
        match (a, b)
            when (Digit x, Digit y) ->
                x % 10 == y % 10

same : P.Eq a => a -> a -> Bool
same x y = x == y

export
main _ =
    let
        _ = println "${Card 1 == Card 1} ${Card 1 == Card 2} ${Card 1 < Card 2}"
        _ = println "${same (Digit 12) (Digit 2)} ${same 12 2}"
        _ = println "${Card 1} ${P.show (Card 1)}"
        _ = println "${eq (Card 1)}, ${compare (Card 1)}, ${show (Card 1)}"
    in 0
