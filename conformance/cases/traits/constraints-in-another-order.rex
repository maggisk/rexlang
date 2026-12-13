-- Functions that call each other can need the same traits of the same types, but list them
-- in another order. Each passes on what the other one expects.
-- expect:
--   1 1 b
--   [(7, 1!)] [(a s, 1!)] [(Box 7, true)]
--   7 a s Box a s
--   (Box Box 7, 2)

import Std:IO (println)

trait Parse a where
    parse : String -> a

type Box a = Box a

impl Parse Int where
    parse _ = 7

impl Parse String where
    parse s = "a " ++ s

impl Parse (Box a) where
    parse s = Box (parse s)

impl Show (Box a) where
    show b =
        match b
            when Box x ->
                "Box " ++ show x

-- ping shows its first value and orders the second, pong the other way round
ping n x y =
    if n == 0 then
        show x
    else
        pong (n - 1) y x

pong n a b =
    if n == 0 then
        if compare a a == EQ then show b else "never"
    else
        ping (n - 1) b a

-- a signature can have them in any order
left : (Parse a, Show b) => Int -> String -> b -> [(a, String)]
left n s b =
    if n == 0 then
        [(parse s, show b)]
    else
        right (n - 1) b s

right : (Show b, Parse a) => Int -> b -> String -> [(a, String)]
right n b s =
    if n == 0 then
        [(parse s, show b ++ "!")]
    else
        left (n - 1) s b

-- without one, the order follows the type: up has that of x first, and down that of y
up n x s =
    if n == 0 then
        parse s
    else
        down (n - 1) (parse s) x s

down n y x s =
    if n == 0 then
        if show x == "1" then y else parse s
    else
        up (n - 1) x s

-- these use each other at other types than their own
deep : Parse a => Int -> String -> (a, Int)
deep n s =
    if n == 0 then
        (parse s, 0)
    else
        open (deeper (n - 1) s)

deeper : Parse a => Int -> String -> (Box a, Int)
deeper n s =
    let (x, m) = deep n s
    in (Box x, m + 1)

open p =
    let (Box x, m) = p
    in (x, m)

numbers : [(Int, String)]
numbers = left 1 "s" 1

texts : [(String, String)]
texts = right 2 1 "s"

boxes : [(Box Int, String)]
boxes = left 2 "s" true

text : String
text = up 2 2 "s"

box : Box String
box = up 1 2 "s"

result : (Box (Box Int), Int)
result = deep 2 ""

export
main _ =
    let
        _ = println (ping 2 1 "b" ++ " " ++ ping 1 1 "b" ++ " " ++ pong 2 1 "b")
        _ = println (show numbers ++ " " ++ show texts ++ " " ++ show boxes)
        _ = println (show (up 1 1 "s" + 0) ++ " " ++ text ++ " " ++ show box)
        _ = println (show result)
    in 0
