-- A type variable of a local signature is the one of the signature around it with the same name.
-- expect:
--   [(x, 1), (x, 2)]
--   ((1.5, 2), (1.5, b))
--   (1, a, true)
--   1 is 1, x is x
--   Box 1 & 1 & b Box c & c & b
--   [(1, 1), (2, 2)]
--   [1, 1] [a, a]

import Std:IO (println)
import Std:List (map)

pairs : a -> [b] -> [(a, b)]
pairs x ys =
    let
        with : b -> (a, b)
        with y = (x, y)
    in map with ys

-- b is a type variable of its own, a is not
both : a -> ((a, Int), (a, String))
both x =
    let
        with : b -> (a, b)
        with y = (x, y)
    in (with 2, with "b")

levels : a -> b -> (a, b, Bool)
levels x y =
    let
        one z =
            let
                all : c -> (a, b, c)
                all w =
                    let
                        three : (a, b, c)
                        three = (x, y, w)
                    in three
            in all z
    in one true

-- What a can do stands in the signature that has it first
describe : Show a => a -> String
describe x =
    let
        text : a -> String
        text y = "${y} is ${x}"
        again : (Show a, Eq b) => b -> a -> String
        again z y = if z == z then text y else ""
    in again 1 x

type Box a = Box a

impl Show (Box a) where
    show (Box x) =
        let
            one : a -> String
            one y = "${y} & ${show x}"
            other : Show b => b -> String
            other y = show y
        in "Box ${one x} & ${other "b"}"

twice : [a] -> [(a, a)]
twice = map \x ->
    let
        pair : (a, a)
        pair = (x, x)
    in pair

trait Fill t where
    fill : t -> a -> [a]

type Two = Two

-- The type of fill stands in the trait, so its a is not the one here
impl Fill Two where
    fill _ x =
        let
            two : a -> [a]
            two y = [y, y]
            _ = two 1
        in two x

export
main _ =
    let
        println "${pairs "x" [1, 2]}"
        println "${both 1.5}"
        println "${levels 1 "a"}"
        println "${describe 1}, ${describe "x"}"
        println "${Box 1} ${Box "c"}"
        println "${twice [1, 2]}"
        println "${fill Two 1} ${fill Two "a"}"
    in 0
