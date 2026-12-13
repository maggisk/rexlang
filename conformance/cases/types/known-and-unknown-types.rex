-- The same value can be in a place where its type is known, and in one for any type. It comes
-- back as what it was.
-- expect:
--   (-1, 0.5) (0, 2.5) (0, 0.0)
--   2 1 2 b 1.5
--   ([b, a], 6) ([1.5], 6) 6 7.5
--   4 2.5 a!! [2, 3]
--   5 6 11.0 [2.5] 7
--   Box { value = 2, next = <function> }
--   xx yy Pair 1.5 9 Pair 1 a
--   3 2.5 a?? [7, 2, 1] [[2.5, 2.5, 2.0], [2.0], []]
--   (1, a) (a, 1.5) ([1], ()) 2 3.0
--   1 2 3
--   4 5 6
--   7 8 1.5 x [1] [a] 0 21
--   3.5 (10, a)

import Std:IO (println)
import Std:List (append, foldl, length, map)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (Pid, call, receive, send, spawn)

-- # Loops

-- two functions that share a loop and have other parameters
first : Int -> Float -> String -> (Int, Float)
first n x text = if n <= 0 then (n, x) else second text [n, n] (n - 1)

second : String -> [Int] -> Int -> (Int, Float)
second text ns n =
    match ns
        when [a|_] ->
            first (n - 1) (if text == "" then 0.5 else 1.5) ""
        when [] ->
            (0, 0.0)

-- a local loop for two types that is a part of the function around it
turns b x y =
    let rec go n here there = if n == 0 then length here else go (n - 1) there here
    in if b then go 3 [x] [x, x] else go 4 [y] []

ends : Int -> a -> a -> a
ends n x y = if n == 0 then x else ends (n - 1) y x

back xs =
    let rec go acc rest =
        match rest
            when [] ->
                acc
            when [x|more] ->
                go (x :: acc) more
    in (go [] xs, go [] [1, 2, 3] |> foldl (\a b -> a + b) 0)

total zero xs =
    let rec go sum rest =
        match rest
            when [] ->
                sum
            when [x|more] ->
                go (sum + x) more
    in go zero xs

-- # Functions as values

twice f x = f (f x)

add a b = a + b

pick b = if b then add else \x y -> x * y

late : Int -> Float -> Float
late n =
    let half = if n > 1 then 0.5 else 1.0
    in \x -> x * half

-- # Records

type Box a = { value : a, next : a -> a }

type Pair a b = Pair a b

step box = { box | value = box.next box.value }

swap p =
    match p
        when Pair a b ->
            Pair b a

-- # Traits

trait Grow a where
    grow : Int -> a -> a
    start : a
    both : a -> b -> (a, b)

impl Grow Int where
    grow n x = x + n
    start = 1
    both x y = (x, y)

impl Grow Float where
    grow n x = x + 0.5
    start = 2.0
    both x y = (x, y)

impl Grow String where
    grow _ x = x ++ "?"
    start = ""
    both x y = (x, y)

impl Grow (List a) where
    grow n xs = append (map (grow n) xs) [start]
    start = []
    both x y = (x, y)

more x = grow 1 (grow 1 x)

-- # Patterns

type Shape = Dot | Line Int (Maybe Shape) | Tag (Pair String Float) Bool

find : (Shape, [Maybe Int]) -> Int
find x =
    match x
        when (Dot, [(Just 1)]) ->
            1
        when (Line n (Just Dot), _) ->
            n
        when (Line 5 _, [Nothing, (Just n)|_]) ->
            n
        when (Line n (Just (Line m Nothing)), []) ->
            n + m
        when (Tag (Pair "a" 1.5) true, _) ->
            5
        when _ ->
            6

-- # Constants

seven = add 3 4

eight : Int
eight = twice (add 1) 6

half = late 1 1.5

none = []

name = if seven == 7 then "x" else "y"

table = [(1, \x -> x + 20), (2, \x -> x)]

inTable xs =
    match xs
        when [(1, f)|_] ->
            f 1
        when _ ->
            0

-- # Actors

type Msg = Add Int | Scale Float (Pid Float) | Get (Pid (Int, String))

counter = spawn \me ->
    let rec loop n text =
        let msg = receive me
        in
        match msg
            when Add m ->
                loop (n + m) text
            when Scale x from ->
                let _ = send from (x * 0.5)
                in loop n "a"
            when Get from ->
                let _ = send from (n, text)
                in loop n text
    in loop 0 ""

export
main _ =
    let
        -- loops
        _ = println "${first 3 2.5 "t"} ${first 0 2.5 "t"} ${second "" [] 1}"
        _ = println "${turns true 3 "x"} ${turns false 1 2.5} ${turns true "a" 1} ${ends 3 "a" "b"} ${ends 2 1.5 2.5}"
        _ = println "${back ["a", "b"]} ${back [1.5]} ${total 1 [2, 3]} ${total 0.5 [3.0, 4.0]}"
        -- functions as values
        _ = println "${twice (add 1) 2} ${twice (add 0.5) 1.5} ${twice (\s -> s ++ "!") "a"} ${map (add 1) [1, 2]}"
        _ = println "${pick true 2 3} ${pick false 2 3} ${late 2 22.0} ${map (late 0) [2.5]} ${foldl (pick true) 0 [3, 4]}"
        -- records
        _ = println (step (Box { value = 1, next = add 1 }))
        texts = step (Box "x" (\s -> s ++ s))
        _ = println "${texts.value} ${texts.next "y"} ${swap (Pair 9 1.5)} ${swap (swap (Pair 1 "a"))}"
        -- traits
        _ = println "${more 1} ${more 1.5} ${more "a"} ${more [5]} ${more [[1.5]]}"
        _ = println "${both 1 "a"} ${both "a" 1.5} ${both [1] ()} ${Int:start + 1} ${Float:start + 1.0}"
        -- patterns
        _ = println "${find (Dot, [Just 1])} ${find (Line 2 (Just Dot), [])} ${find (Line 5 Nothing, [Nothing, Just 3, Nothing])}"
        _ = println "${find (Line 1 (Just (Line 3 Nothing)), [])} ${find (Tag (Pair "a" 1.5) true, [])} ${find (Tag (Pair "a" 1.0) true, [])}"
        -- constants
        _ = println "${seven} ${eight} ${half} ${name} ${1 :: none} ${"a" :: none} ${length none} ${inTable table}"
        -- actors
        _ = send counter (Add 7)
        _ = send counter (Add 3)
        _ = println "${call counter (Scale 7.0)} ${call counter Get}"
    in 0
