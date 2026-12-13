-- Fields can have any names: words that mean something in Go or JavaScript, and names that
-- only differ in letters of which the uppercase letter is the same.
-- expect:
--   Card { id = 1, ıd = 2, iD = 3, type_ = a, func = 4, range = 5, class = 6, x0 = 7, x_0 = 8 }
--   1 2 3 a 4 5 6 7 8
--   Card { id = 1, ıd = 20, iD = 3, type_ = b, func = 4, range = 5, class = 60, x0 = 7, x_0 = 8 }
--   true false true

import Std:IO (println)

type Card = { id : Int, ıd : Int, iD : Int, type_ : String, func : Int, range : Int, class : Int, x0 : Int, x_0 : Int }

all card =
    match card
        when Card { ıd = a, id = b, x_0 = c } ->
            "${b} ${a} ${card.iD} ${card.type_} ${card.func} ${card.range} ${card.class} ${card.x0} ${c}"

export
main _ =
    let
        card = Card { id = 1, ıd = 2, iD = 3, type_ = "a", func = 4, range = 5, class = 6, x0 = 7, x_0 = 8 }
        other = { card | ıd = 20, type_ = "b", class = 60 }
        _ = println card
        _ = println (all card)
        _ = println other
        _ = println "${card == card} ${card == other} ${card < other}"
    in 0
