-- A method can need traits of its other types. An impl that needs something itself gets both,
-- and they are never mixed up.
-- expect:
--   1 a true
--   [(x: 1), (y: 1)]
--   [(x: a 2), (y: a 2)] same
--   none a
--   a 1 EQ

import Std:IO (println)

trait Join a where
    join : (Show b, Ord c) => a -> b -> c -> String
    keep : Ord b => a -> b -> b

impl Join Int where
    join n b c = show n ++ " " ++ show b ++ " " ++ show (compare c c == EQ)
    keep _ b = b

impl Join (List a) where
    join xs b c =
        match xs
            when [] ->
                "none " ++ show b
            when _ ->
                "[" ++ items xs b c ++ "]"
    keep _ b = if compare b b == EQ then b else keep 1 b

items xs b c =
    match xs
        when [] ->
            ""
        when [x] ->
            "(" ++ join x b c ++ ")"
        when [x|rest] ->
            "(" ++ join x b c ++ "), " ++ items rest b c

type Name = Name String

impl Join Name where
    join name b _ =
        match name
            when Name text ->
                text ++ ": " ++ show b
    keep _ b = b

-- passed on as a value, and from a constraint
through : (Join a, Show b) => a -> b -> String
through a b =
    let f = join a
    in f b 1

swapped : (Ord b, Join a) => b -> a -> b
swapped b a = keep a b

export
main _ =
    let
        _ = println (join 1 "a" 2)
        names = [Name "x", Name "y"]
        _ = println (join names 1 "c")
        _ = println (through names "a 2" ++ " " ++ (if swapped 3 names == 3 then "same" else "other"))
        _ = println (through [Name ""] "a" |> second (through (tail [Name ""]) "a"))
        _ = println (swapped "a" [1] ++ " " ++ show (swapped 1 [[2]]) ++ " " ++ (if swapped (compare 1 1 == EQ) 1 then "EQ" else "NE"))
    in 0

second x _ = x

tail xs =
    match xs
        when [_|rest] ->
            rest
        when [] ->
            []
