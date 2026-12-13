-- A call at the end of a function costs no stack, whatever kind of function it is and
-- whatever is around the call.
-- expect:
--   match 1000000
--   let 1000000
--   and or true false
--   pipe 1000000
--   impl true false
--   traits 1000001
--   local 1000000
--   both 1000000
--   local both 1000000
--   three 1000000 done
--   result 1000000

import Std:IO (println)
import Std:Math (fromInt)

viaMatch n acc =
    match (n, acc)
        when (0, _) ->
            acc
        when (m, _) ->
            if m % 2 == 0 then
                viaMatch (m - 1) (acc + 1)
            else
                match acc
                    when k ->
                        viaMatch (m - 1) (k + 1)

viaLet n acc =
    if n == 0 then
        acc
    else
        let
            m = n - 1
            next = acc + 1
        in
        let result = viaLet m next
        in result

allBelow limit n = n == 0 || n < limit && allBelow limit (n - 1)

anyAbove limit n = n > 0 && (n > limit || anyAbove limit (n - 1))

viaPipe acc n = if n == 0 then acc else n - 1 |> viaPipe (acc + 1)

type Chain = End | Link Int Chain

-- the impl calls itself, without knowing that it does: it is just the impl for Chain
impl Eq Chain where
    eq a b =
        match (a, b)
            when (End, End) ->
                true
            when (Link x rest, Link y more) ->
                x == y && eq rest more
            when _ ->
                false

chain n acc = if n == 0 then acc else chain (n - 1) (Link n acc)

-- the dictionaries are the same in each round
addUp : (Num a, Ord a) => Int -> a -> a -> a
addUp n step acc =
    if n == 0 then
        acc
    else if compare step acc == GT then
        addUp n step step
    else
        addUp (n - 1) step (acc + step)

viaLocal total =
    let rec loop n acc = if n == total then acc else loop (n + 1) (acc + 1)
    in loop 0 0

ping n acc = if n == 0 then acc else pong (n - 1) (acc + 1)

pong n acc = if n == 0 then acc else ping (n - 1) (acc + 1)

viaLocalBoth total =
    let
        one = 1
        rec_ = 0
    in
    let rec
        here n acc = if n == rec_ then acc else there acc (n - one)
        and there acc n = here n (acc + 1)
    in here total 0

-- three functions that get different things
start n = if n < 0 then "never" else middle "done" (n * 1) 0

middle text n count =
    if n == 0 then
        showInt count ++ " " ++ text
    else
        finish (n, count) text

finish pair text =
    let (n, count) = pair
    in if n == 3 then middle text 2 (count + 1) else if n < 0 then start n else middle text (n - 1) (count + 1)

-- what a round gets can be a function
viaResult f n = if n == 0 then f () else viaResult (\_ -> n - n + 1000000) (n - 1)

export
main _ =
    let
        million = 1000000
        _ = println "match ${viaMatch million 0}"
        _ = println "let ${viaLet million 0}"
        _ = println "and or ${allBelow 2000000 million} ${anyAbove million million}"
        _ = println "pipe ${viaPipe 0 million}"
        long = chain 300000 End
        _ = println "impl ${eq long (chain 300000 End)} ${eq long (chain 300000 (Link 1 End))}"
        _ = println "traits ${addUp million 1 0}"
        _ = println "local ${viaLocal million}"
        _ = println "both ${ping million 0}"
        _ = println "local both ${viaLocalBoth million}"
        _ = println "three ${start million}"
        _ = println "result ${viaResult (\_ -> 0) million}"
    in 0
