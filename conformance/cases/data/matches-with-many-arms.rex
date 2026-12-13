-- The first arm that fits counts. Several arms can ask for the same constructor, number or text, and
-- if none of them fits because of what is inside, an arm for any value comes after them.
-- expect:
--   dot one 2 other box 1 other wide 7 other text other
--   dot! one! 2! other! box 1! other! wide 7! other! text! other!
--   10 20 other 30 other
--   a b c other other
--   true false maybe maybe
--   0 1 2 3 4 5 6 7
--   6 3
--   red green blue other red
--   [1, 2, 3, 4, 5]
-- warns:
--   unreachable

import Std:IO (println)
import Std:List (length, map)
import Std:Maybe (Maybe, Just, Nothing)

type Shape = Dot | Line Int (Maybe Int) | Box Shape | Wide Int Int Int Int Int | Text String | Last

shapes =
    [ Dot
    , Line 1 Nothing
    , Line 0 (Just 2)
    , Line 0 Nothing
    , Box (Line 1 (Just 5))
    , Box Dot
    , Wide 1 2 3 4 7
    , Wide 2 2 3 4 7
    , Text "t"
    , Last
    ]

name shape =
    match shape
        when Line 1 _ ->
            "one"
        when Dot ->
            "dot"
        when Line _ (Just n) ->
            "${n}"
        when Box (Line n (Just 5)) ->
            "box ${n}"
        when Wide 1 _ _ _ last ->
            "wide ${last}"
        when Text "t" ->
            "text"
        when _ ->
            "other"

-- the same where the result is needed for something
loud shape =
    let text =
        match shape
            when Line 1 _ ->
                "one"
            when Dot ->
                "dot"
            when Line _ (Just n) ->
                "${n}"
            when Box (Line n (Just 5)) ->
                "box ${n}"
            when Wide 1 _ _ _ last ->
                "wide ${last}"
            when Text "t" ->
                "text"
            when other ->
                "other"
    in text ++ "!"

number pair =
    match pair
        when (1, _) ->
            "10"
        when (2, true) ->
            "20"
        when (3, b) ->
            "30"
        when _ ->
            "other"

word w =
    match w
        when "a" ->
            "a"
        when "b" ->
            "b"
        when "c" ->
            "c"
        when "a" ->
            "never"
        when _ ->
            "other"

-- a type with arms for all constructors, where the last one of each fits
both : Maybe Bool -> Maybe Bool -> String
both a b =
    match (a, b)
        when (Just true, Just x) ->
            if x then "true" else "false"
        when (Nothing, _) ->
            "maybe"
        when (Just _, Nothing) ->
            "maybe"
        when (Just false, _) ->
            "false"

type Token = A Int | B Bool | C (Maybe Int) | D

-- all constructors have arms, and none is for any value
order token =
    match token
        when A 0 ->
            0
        when B true ->
            2
        when C (Just 5) ->
            4
        when A _ ->
            1
        when B false ->
            3
        when C Nothing ->
            5
        when C _ ->
            6
        when D ->
            7

-- in a loop, some arms go on and others do not
count tokens sum =
    match tokens
        when [] ->
            sum
        when [t|rest] ->
            match t
                when A 9 ->
                    sum
                when A n ->
                    count rest (sum + n)
                when B true ->
                    count rest (sum + 2)
                when C (Just n) ->
                    count rest (sum + n)
                when _ ->
                    count rest sum

type Color = Red | Green | Blue | White | Black

color c =
    match c
        when Red ->
            "red"
        when Green ->
            "green"
        when Blue ->
            "blue"
        when Red ->
            "never"
        when _ ->
            "other"

join texts =
    match texts
        when [] ->
            ""
        when [t] ->
            t
        when [t|rest] ->
            t ++ " " ++ join rest

effects n =
    let _ =
        match n
            when 1 ->
                println "never 1"
            when 2 ->
                println "never 2"
            when 3 ->
                println "never 3"
            when _ ->
                ""
    in n

export
main _ =
    let
        _ = println (join (map name shapes))
        _ = println (join (map loud shapes))
        _ = println (join (map number [(1, false), (2, true), (2, false), (3, false), (4, true)]))
        _ = println (join (map word ["a", "b", "c", "d", ""]))
        _ = println (join [both (Just true) (Just true), both (Just false) (Just true), both Nothing (Just true), both (Just true) Nothing])
        _ = println (join (map (\t -> "${order t}") [A 0, A 1, B true, B false, C (Just 5), C Nothing, C (Just 1), D]))
        _ = println "${count [A 1, B true, B false, C (Just 3), C Nothing, D] 0} ${count [A 3, A 9, A 1] 0}"
        _ = println (join (map color [Red, Green, Blue, Black, Red]))
        _ = println "${map effects [4, 5, 6, 7, 8] |> map (\n -> n - 3)}"
    in 0
