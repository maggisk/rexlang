-- first needs second, through an impl. The impl of Dog uses first, but only in a method that
-- second does not call. So there is an order in which both can be worked out.
-- expect:
--   Card: <dog> Card: <dog>

import Std:IO (println)

trait Shape a where
    name : a -> String
    about : a -> String

type Card = Card

type Dog = Dog

first = name Card

impl Shape Dog where
    name _ = "dog"
    about _ = first

label x = "<" ++ name x ++ ">"

second = label Dog

impl Shape Card where
    name _ = "Card: " ++ second
    about _ = ""

export
main _ =
    let _ = println (first ++ " " ++ about Dog)
    in 0
