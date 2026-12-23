-- expect:
--   working
--   10 [] [1] [x]
--   1 x [2] true
--   one two
--   3 Green
--   6

import Std:IO (println)
import Std:Map as M

type Color = Red | Green

type alias Name = String

-- A function, a constant, and lines that do something around them
plain x =
    let
        println "working"
        double : Int -> Int
        double n = n * 2

        -- A comment can stand between the two
        names : [String]
        -- like this one
        names = []
        none : [a]
        none = []
    in println "${double x} ${names} ${1 :: none} ${"x" :: none}"

-- One definition with several types
several _ =
    let
        same : a -> a
        same y = y
        text : Show a => a -> String
        text = show
    in "${same 1} ${same "x"} ${text [2]} ${text true}"

type Shape = { size : Int }

type Room = { size : Int, name : String }

-- What the signature says decides which record it is
sizeOf shape =
    let
        size : Shape -> Int
        size s = s.size
        name : Name
        name = " two"
    in "${if size shape == 1 then "one" else ""}${name}"

imported _ =
    let
        sizes : M.Map Color Int
        sizes = M.fromList [(Red, 1), (Green, 2)]
        largest : (Show a, Ord a) => M.Map a Int -> String
        largest m = M.foldl (\k _ _ -> show k) "" m
    in "${M.foldl (\_ v acc -> v + acc) 0 sizes} ${largest sizes}"

inside f =
    let
        total =
            let
                all : Int
                all = f 1 + f 2
            in all
    in total

export
main _ =
    let
        plain 5
        println (several ())
        println (sizeOf (Shape { size = 1 }))
        println (imported ())
        println "${inside \x -> x * 2}"
    in 0
