-- Go rejects variables and labels that nothing uses. A Rex program can have values that are only
-- passed on to something that ignores them, and code that never runs.
-- expect:
--   0
--   10
--   55 3
--   1 2 3
--   7 8 9
--   4 5
--   [1, 2] 6
--   no
--   (1, b, [1.5]) 6
-- warns:
--   unreachable

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

type Nobody = {}

type Shape = Dot | Line Int | Box Shape Int

-- a loop ignores a parameter, for which each round works something out
ignoring _ n =
    if n == 0 then
        0
    else
        let twice = n * 2
        in ignoring twice (n - 1)

-- what is matched makes no difference
whatever n =
    let pair = (n * 3, n + 1)
    in
    match pair
        when _ ->
            n

-- go is only used in an arm that nothing reaches
neverThere n =
    let rec go i sum =
        if i == 0 then
            sum
        else
            go (i - 1) (sum + i)
    in
    match n > 5
        when true ->
            55
        when _ ->
            n
        when false ->
            go n 0

-- variables of patterns
parts shape other =
    match (shape, other)
        when (Line a, Just (b, c)) ->
            1
        when (Box (Line x) y, rest) ->
            2
        when all ->
            3

-- functions that only end in an error
fails : Int -> Int
fails n = error "no ${n}"

failsFor : Int -> a
failsFor n =
    let half = n / 2
    in error "no ${half}"

ends kind n =
    match kind
        when "a" ->
            n
        when "b" ->
            fails n
        when "c" ->
            let m = failsFor n
            in m + 1
        when _ ->
            if failsFor n then 1 else 2

-- a value that could be of any type, if there was one
both really =
    if really then
        let x = error "no"
        in (x + 1, x ++ "a", [x])
    else
        (1, "b", [1.5])

-- and one that a loop goes on with
spin n m =
    if n == 0 then
        m
    else if m < 0 then
        let
            x = error "no"
            text = x ++ "a"
        in spin (n - 1) x
    else
        spin (n - 1) (m + 2)

nobody : Nobody -> Int
nobody someone = match someone when _ -> 1

list f x =
    let
        unused y = f y
        z = f x
    in
    match [x, z]
        when [a, b|rest] ->
            let
                sum = a + b
                _ = sum * 2
            in [a, b]
        when other ->
            other

either r =
    match r
        when Ok _ ->
            "yes"
        when Err e ->
            "no"

export
main _ =
    let
        _ = println (ignoring 1 5)
        _ = println (whatever 10)
        _ = println "${neverThere 10} ${neverThere 3}"
        _ = println "${parts (Line 1) (Just (1, "a"))} ${parts (Box (Line 1) 2) Nothing} ${parts Dot Nothing}"
        _ = println "${ends "a" 7} ${ends "a" 8} ${ends "a" 9}"
        _ = println "${ends "a" 4} ${if false then nobody (failsFor 1) else 5}"
        _ = println "${list (\x -> x + 1) 1} ${6}"
        _ = println (either (if false then Ok 1 else Err Nothing))
        _ = println "${both false} ${spin 3 0}"
    in 0
