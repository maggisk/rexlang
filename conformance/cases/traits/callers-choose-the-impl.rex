-- Which parse runs is only known where two is used, and for a Box it also depends on what
-- is in it.
-- expect:
--   [7, 7] [a 7, a 7]
--   [Box 7, Box 7] [Box Box a 7, Box Box a 7]
--   8 (7, a 7)

import Std:IO (println)

trait Parse a where
    parse : String -> a

type Box a = Box a

impl Show (Box a) where
    show b =
        match b
            when Box x ->
                "Box " ++ show x

impl Parse Int where
    parse _ = 7

impl Parse String where
    parse s = "a " ++ s

impl Parse (Box a) where
    parse s = Box (parse s)

impl Parse (a, b) where
    parse s = (parse s, parse s)

two s = [parse s, parse s]

numbers : [Int]
numbers = two "7"

texts : [String]
texts = two "7"

boxes : [Box Int]
boxes = two "7"

inner : [Box (Box String)]
inner = two "7"

first : [a] -> a -> a
first xs other =
    match xs
        when [x|_] ->
            x
        when [] ->
            other

export
main _ =
    let
        _ = println (show numbers ++ " " ++ show texts)
        _ = println (show boxes ++ " " ++ show inner)
        pair = first (two "7") (1, "")
        _ = println (show (first (two "7") 0 + 1) ++ " " ++ show pair)
    in 0
