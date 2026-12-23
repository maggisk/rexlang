-- Functions with patterns as parameters can be general, with and without a signature.
-- expect:
--   (1, a)
--   (b, 2.5)
--   [true, false]
--   <1 & x>
--   [1, 2] and ()
--   LT
--   3
--   5.5

import Std:IO (println)

larger : Ord a => (a, a) -> a
larger (a, b) = if a < b then b else a

pair (a, b) = (b, a)

equal (a, b) (c, d) = [a == c, b == d]

type Wrapped a b = Wrapped a b

impl Show (Wrapped a b) where
    show (Wrapped a b) = "<${a} & ${b}>"

joined : (Show a, Show b) => a -> (b, c) -> String
joined a (b, _) = "${a} and ${b}"

type Length = Length Int String

impl Eq Length where
    eq (Length a _) (Length b _) = a == b

impl Ord Length where
    compare (Length a _) (Length b _) = compare a b

add (a, b) = a + b

export
main _ =
    let
        println (pair ("a", 1))
        println (pair (2.5, "b"))
        println (equal (1, "a") (1, "b"))
        println (Wrapped 1 "x")
        println (joined [1, 2] ((), \x -> x))
        println (compare (Length 1 "b") (Length 2 "a"))
        println (larger (add (1, 1), 3))
        println (larger (add (3.5, 2.0), 3.0))
    in 0
