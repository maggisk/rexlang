-- Alternatives in patterns, with and without variables, in every place that takes a pattern.
-- expect:
--   30 28 31
--   warm warm cold
--   (2.0, a) (3.0, b)
--   waiting done
--   left 1, right 2, left 3, none
--   1 2 0
--   [1, 2] 3
--   7 8
--   5 6
--   same same other
--   vowel other vowel
--   10
--   4 of 5
--   Just 3 Nothing
--   small small big
--   12
import Std:IO (println)
import Std:List (map, foldl)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

type Colour = Red | Green | Blue

type Shape = Circle Float | Square Float | Named String Shape | Dot

type State = Open | Waiting | Done

type Task = { title : String, state : State }

type Either a b = Left a | Right b

daysIn month =
    match month
        when 4 | 6 | 9 | 11 ->
            30
        when 2 ->
            28
        when _ ->
            31

-- in the next lines too
feels colour =
    match colour
        when Red
            | Green ->
            "warm"
        when Blue ->
            "cold"

size named =
    match named
        when (Circle r | Square r | Named _ (Circle r | Square r), name) ->
            (r, name)
        when (_, name) ->
            (0.0, name)

about task =
    match task
        when Task { state = Open | Waiting } ->
            "waiting"
        when Task { state = Done } ->
            "done"

-- The first alternative that matches gives the variable
first : (Maybe Int, Maybe Int) -> String
first pair =
    match pair
        when (Just x, _) | (Nothing, Just x) ->
            match pair
                when (Just _, _) ->
                    "left ${x}"
                when _ ->
                    "right ${x}"
        when _ ->
            "none"

-- In a list, an alternative has parentheses
start xs =
    match xs
        when [(Red | Green)] ->
            1
        when [(Red | Green), _ | _] ->
            2
        when _ ->
            0

number : Either Int Int -> Int
number (Left n | Right n) =
    n

-- One type parameter, and values that stay as they are
same : Eq a => Either a a -> a -> String
same either other =
    match either
        when Left x | Right x ->
            if x == other then
                "same"
            else
                "other"

letter text =
    match text
        when "a" | "e" | "i" ->
            "vowel"
        when _ ->
            "other"

-- A loop
total : [Either Int Int] -> Int -> Int
total list acc =
    match list
        when [] ->
            acc
        when [(Left n | Right n) | rest] ->
            total rest (acc + n)

-- Not at the end of the function
count : Result Int (Int, Int) -> String
count result =
    let
        n =
            match result
                when Ok n | Err (n, _) ->
                    n
        all = 5
    in "${n} of ${all}"

either : Maybe (Either Int Int) -> Maybe Int
either value =
    let
        (Left n | Right n) <- value
    in Just n

range n =
    match n
        when -1 | 0 | 1 ->
            "small"
        when _ ->
            "big"

let (Left top | Right top) = f 11

f : Int -> Either Int Int
f n =
    Right (n + 1)

main _ =
    let
        println "${daysIn 6} ${daysIn 2} ${daysIn 12}"
        println "${feels Red} ${feels Green} ${feels Blue}"
        println "${show (size (Square 2.0, "a"))} ${show (size (Named "x" (Circle 3.0), "b"))}"
        println "${about (Task { title = "a", state = Waiting })} ${about (Task { title = "a", state = Done })}"
        println "${first (Just 1, Nothing)}, ${first (Nothing, Just 2)}, ${first (Just 3, Just 4)}, ${first (Nothing, Nothing)}"
        println "${start [Green]} ${start [Red, Blue]} ${start [Blue]}"
        println "${map number [Left 1, Right 2]} ${foldl (\sum (Left n | Right n) -> sum + n) 0 [Left 1, Right 2]}"
        println "${number (Left 7)} ${number (Right 8)}"
        (Left a | Right a) = f 4
        (Left b | Right b) = Left 6
        println "${a} ${b}"
        println "${same (Left 1) 1} ${same (Right "a") "a"} ${same (Left 1.5) 2.0}"
        println "${letter "a"} ${letter "b"} ${letter "i"}"
        println (total [Left 1, Right 2, Left 3, Right 4] 0)
        println (count (Err (4, 1)))
        println "${show (either (Just (Right 3)))} ${show (either Nothing)}"
        println "${range (-1)} ${range 1} ${range 2}"
        println top
    in 0
