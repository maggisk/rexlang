-- A local function that is also used as a value still needs no stack for its tail calls, and
-- it sees the variables of its round however it is called.
-- expect:
--   done
--   500003
--   [300100, 600100, 900100]
--   [x]
--   2 2999995
--   499999

import Std:IO (println)
import Std:List (map, foldl)

twice f = f

-- step is also used as a value
count n =
    let step m =
        if m == 0 then
            "done"
        else
            count (m - 1)
    in
    if n == 3 then
        twice step n
    else
        step n

-- two that use each other, and a variable of the function around them. One of them is also
-- used as a value by the other
pair n total =
    let rec
        one i =
            if i == 0 then
                two 0
            else
                one (i - 1)
        and two i =
            if n == 0 then
                foldl (\a b -> a + b) total (map one_ [1, 2])
            else if i == 0 then
                pair (n - 1) (total + n % 2)
            else
                one i
        and one_ i =
            if n < 0 then
                one i
            else
                i
    in
    if n == 1000 then
        foldl (\a f -> f a) 2 [one]
    else
        one 3

-- each keeps what it found in its round
keep n fs =
    let add x =
        x + n
    in
    let next f =
        if n == 0 then
            map (\g -> g 100) fs
        else
            keep (n - 1) (if n % 300000 == 0 then f :: fs else fs)
    in
    if n == 7 then
        let many = map next [add, \x -> x + 1000]
        in foldl (\_ b -> b) [] many
    else
        next add

-- through another function, which is in no loop without this
ping : Show a => Int -> a -> String
ping n x =
    let back y =
        pong n [y]
    in
    if n == 2 then
        twice back x
    else
        back x

pong : Show a => Int -> [a] -> String
pong n xs =
    match xs
        when [x|_] ->
            if n == 0 then
                show xs
            else
                ping (n - 1) x
        when [] ->
            ""

trait Walk a where
    walk : a -> Int -> Int -> String

impl Walk Int where
    walk a n acc =
        let go b =
            if n == 0 then
                "${a} ${acc}"
            else
                walk b (n - 1) (acc + b)
        in
        if n == 5 then
            twice go 2
        else
            go a

-- one in another: both are also used as values
nested n acc =
    let rec outer i =
        let inner j =
            if j == 0 then
                nested (n - 1) (acc + 1)
            else if j == 7 then
                outer 1
            else
                nested (n - 1) acc
        in
        if n == 9 then
            twice inner i
        else
            inner i
    in
    if n == 0 then
        acc
    else if n == 8 then
        twice outer 7
    else
        outer (n % 2)

export
main _ =
    let
        _ = println (count 1000000)
        _ = println "${pair 1000000 0}"
        _ = println "${keep 1000000 []}"
        _ = println (ping 1000000 "x")
        _ = println (walk 3 1000000 0)
        _ = println "${nested 1000000 0}"
    in 0
