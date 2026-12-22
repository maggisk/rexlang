-- The body of a trailing lambda ends where the indentation drops, however many of
-- them are inside each other, and what follows belongs to what is around them.
-- expect:
--   two, in an arm: Ok 13
--   the arm after it: Ok 2
--   three, in an arm: Ok 16
--   the arm after it: Ok 3
--   in then: Ok 13
--   in else: Ok -1
--   in the condition of else if: Ok 0
--   in let: 13 and 7
--   in a list: [Ok 13, Ok 4, Ok 10]
--   in parentheses: Ok 26
--   with a match inside: Ok one
--   with a match inside: Ok other
--   with a match inside: Err not 1 or 2
--   with an if inside: Ok small
--   with an if inside: Ok big
--   on one line: Ok 13
--   in parentheses on one line: [13, 14]
--   an argument in parentheses comes first: Ok 14
--   actors: 42
--   body on the next line: 3, 14, [2, 3]
--   in an arm: 3, 14, [2, 3], 13
--   the arm after it: 0, 0, [], 0
--   in then: 3, 14, [2, 3], 13
--   in else: 2, 13, [1, 1], 3

import Std:IO (println)
import Std:List (map)
import Std:Math (max, min)
import Std:Process (Pid, call, receive, send, spawn)
import Std:Result (Ok, Err, Result, andThen, withDefault)

step : Int -> Result Int String
step n =
    Ok n

two : Int -> Result Int String
two n =
    match n
        when 1 ->
            step 1 |> andThen \v ->
                step 12 |> andThen \w ->
                    step (v + w)
        when _ ->
            step 2

three : Int -> Result Int String
three n =
    match n
        when 1 ->
            step 1 |> andThen \v ->
                step 12 |> andThen \w ->
                    step 3 |> andThen \x ->
                        step (v + w + x)
        when _ ->
            step 3

branches : Int -> Result Int String
branches n =
    if n == 1 then
        step 1 |> andThen \v ->
            step 12 |> andThen \w ->
                step (v + w)
    else if n == 2 then
        step 2 |> andThen \v ->
            step 2 |> andThen \w ->
                step (v - w)
    else
        step 1 |> andThen \v ->
            step 2 |> andThen \w ->
                step (v - w)

inLet : Int -> String
inLet n =
    let
        a = step n |> andThen \v ->
            step 12 |> andThen \w ->
                step (v + w)
        b = 7
    in "${withDefault 0 a} and ${b}"

inList : [Result Int String]
inList =
    [
        step 1 |> andThen \v ->
            step 12 |> andThen \w ->
                step (v + w),
        step 4,
        step 4 |> andThen \v ->
            step 6 |> andThen \w ->
                step (v + w)
    ]

double : Result Int String -> Result Int String
double r =
    r |> andThen (\n -> Ok (n * 2))

inParentheses : Int -> Result Int String
inParentheses n =
    match n
        when 1 ->
            double (
                step 1 |> andThen \v ->
                    step 12 |> andThen \w ->
                        step (v + w)
            )
        when _ ->
            step 0

withMatch : Int -> Result String String
withMatch n =
    match n > 0
        when true ->
            step n |> andThen \v ->
                step v |> andThen \w ->
                    match w
                        when 1 ->
                            Ok "one"
                        when 2 ->
                            step w |> andThen \_ ->
                                Ok "other"
                        when _ ->
                            Err "not 1 or 2"
        when false ->
            Err "not positive"

withIf : Int -> Result String String
withIf n =
    match n > 0
        when true ->
            step n |> andThen \v ->
                step v |> andThen \w ->
                    if w < 10 then
                        Ok "small"
                    else
                        Ok "big"
        when false ->
            Err "not positive"

oneLine : Int -> Result Int String
oneLine n =
    match n
        when 1 ->
            step 1 |> andThen \v -> step 12 |> andThen \w -> step (v + w)
        when _ ->
            step 2

oneLineInParentheses : Int -> [Int]
oneLineInParentheses n =
    match n
        when 1 ->
            [1, 2] |> map (\v -> v |> (\w -> v + 12))
        when _ ->
            []

mixed : Int -> Result Int String
mixed n =
    match n
        when 1 ->
            andThen (\x -> step (x + 1)) (step 1) |> andThen \v ->
                andThen (\x -> step (x + 2)) (step 10) |> andThen \w ->
                    step (v + w)
        when _ ->
            step 2

doubler : Int -> Pid (Pid Int, Int)
doubler n =
    match n
        when 1 ->
            spawn \me ->
                let (asker, x) = receive me
                in answerWith asker \you ->
                    send (receive you) (x * 2)
        when _ ->
            spawn \me ->
                let (asker, x) = receive me
                in answerWith asker \you ->
                    send (receive you) x

answerWith : Pid b -> (Pid (Pid b) -> c) -> ()
answerWith asker f =
    send asker (call (spawn f) (\me -> me))

-- A lambda that starts on the line of an outer one can have its body on the next line. That is left of the
-- body of the outer one.

both : (Int -> Int -> a) -> a
both f =
    f 1 2

on : a -> (a -> b) -> b
on x f =
    f x

same : a -> a
same x =
    x

add : Int -> Int -> Int
add x y =
    x + y

directly : Int
directly =
    both \x -> \y ->
        add x y

inCall : Int
inCall =
    on 3 \x -> add 6 (same (\y ->
        add x y) (add 2 3))

curried : [Int]
curried =
    let fs = [1, 3] |> map \x -> \y ->
        max x y
    in fs |> map (\f -> f 2)

directlyIn : Int -> Int
directlyIn n =
    match n
        when 1 ->
            both \x -> \y ->
                add x y
        when _ ->
            0

inCallIn : Int -> Int
inCallIn n =
    match n
        when 1 ->
            on 3 \x -> add 6 (same (\y ->
                add x y) (add 2 3))
        when _ ->
            0

curriedIn : Int -> [Int -> Int]
curriedIn n =
    match n
        when 1 ->
            [1, 3] |> map \x -> \y ->
                max x y
        when _ ->
            []

pipedIn : Int -> Result Int String
pipedIn n =
    match n
        when 1 ->
            step 1 |> andThen \v -> step 12 |> andThen \w ->
                step (add v w)
        when _ ->
            step 0

directlyIf : Bool -> Int
directlyIf b =
    if b then
        both \x -> \y ->
            add x y
    else
        both \x -> \y ->
            max x y

inCallIf : Bool -> Int
inCallIf b =
    if b then
        on 3 \x -> add 6 (same (\y ->
            add x y) (add 2 3))
    else
        on 2 \x -> add 6 (same (\y ->
            add x y) (add 2 3))

curriedIf : Bool -> [Int -> Int]
curriedIf b =
    if b then
        [1, 3] |> map \x -> \y ->
            max x y
    else
        [1, 1] |> map \x -> \y ->
            min x y

pipedIf : Bool -> Result Int String
pipedIf b =
    if b then
        step 1 |> andThen \v -> step 12 |> andThen \w ->
            step (add v w)
    else
        step 1 |> andThen \v -> step 2 |> andThen \w ->
            step (add v w)

atTwo : [Int -> Int] -> [Int]
atTwo fs =
    map (\f -> f 2) fs

export
main : List String -> Int
main _ =
    let
        _ = println "two, in an arm: ${two 1}"
        _ = println "the arm after it: ${two 2}"
        _ = println "three, in an arm: ${three 1}"
        _ = println "the arm after it: ${three 2}"
        _ = println "in then: ${branches 1}"
        _ = println "in else: ${branches 3}"
        _ = println "in the condition of else if: ${branches 2}"
        _ = println "in let: ${inLet 1}"
        _ = println "in a list: ${inList}"
        _ = println "in parentheses: ${inParentheses 1}"
        _ = println "with a match inside: ${withMatch 1}"
        _ = println "with a match inside: ${withMatch 2}"
        _ = println "with a match inside: ${withMatch 3}"
        _ = println "with an if inside: ${withIf 1}"
        _ = println "with an if inside: ${withIf 10}"
        _ = println "on one line: ${oneLine 1}"
        _ = println "in parentheses on one line: ${oneLineInParentheses 1}"
        _ = println "an argument in parentheses comes first: ${mixed 1}"
        _ = println "actors: ${call (doubler 1) (\asker -> (asker, 21))}"
        _ = println "body on the next line: ${directly}, ${inCall}, ${curried}"
        _ = println "in an arm: ${directlyIn 1}, ${inCallIn 1}, ${atTwo (curriedIn 1)}, ${withDefault 0 (pipedIn 1)}"
        _ = println "the arm after it: ${directlyIn 2}, ${inCallIn 2}, ${atTwo (curriedIn 2)}, ${withDefault 1 (pipedIn 2)}"
        _ = println "in then: ${directlyIf true}, ${inCallIf true}, ${atTwo (curriedIf true)}, ${withDefault 0 (pipedIf true)}"
        _ = println "in else: ${directlyIf false}, ${inCallIf false}, ${atTwo (curriedIf false)}, ${withDefault 0 (pipedIf false)}"
    in 0
