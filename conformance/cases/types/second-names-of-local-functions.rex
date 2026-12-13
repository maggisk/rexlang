-- A name for a local function, or for one that lacks arguments, is as general as that is: it can be
-- used with several types, also if the function needs an impl, and also if there is only one use.
-- expect:
--   1.5 | 2
--   true false true
--   [1, 2, 3] [a, b]
--   (3, 6)
--   1:2
--   (1, 1) (b, b) 4-4-
--   (1.0, 10.0)

import Std:IO (println)
import Std:List (foldl)

type Pair a b = { first : a, second : b }

trait Wrap a where
    wrap : (Show b, Ord b) => a -> b -> b -> String

impl Wrap Int where
    wrap n x y =
        let
            less a b = a < b
            isLess = less
            shown sep a = "${n}${sep}${a}"
            coloned = shown ":"
        in if isLess x y then coloned x else coloned y

once x =
    let
        cell sep a = "${a}${sep}"
        left = cell " | "
    in left x

several _ =
    let
        less a b = a < b
        isLess = less
        isLessToo = isLess
    in "${isLess 1 2} ${isLess 2.5 1.0} ${isLessToo "a" "b"}"

insert smaller ys x =
    match ys
        when [y|rest] ->
            if smaller y x then
                y :: insert smaller rest x
            else
                x :: ys
        when [] ->
            [x]

sorted xs =
    let
        before a b = compare a b == LT
        smaller = before
        into = insert smaller
    in foldl into [] xs

inside x =
    let
        outer a =
            let
                add b c = b + c
                plus = add
                more = add a
            in plus (more a) a
        triple = outer
    in (triple x, triple (x + 1))

both x =
    let
        twice a = (a, a)
        show2 sep a = "${a}${sep}${a}${sep}"
        functions = (twice, show2 "-")
        record = Pair twice show2
    in
    match functions
        when (f, g) ->
            "${record.first x} ${f "b"} ${g 4}"

loops n x =
    let rec go i a = if i == 0 then a else go (i - 1) (a + a)
    in
    let
        start = go
        four = go 2
    in (start n x, four 2.5)

export
main _ =
    let
        _ = println "${once 1.5}2"
        _ = println (several ())
        _ = println "${sorted [3, 1, 2]} ${sorted ["b", "a"]}"
        _ = println "${inside 1}"
        _ = println (wrap 1 2 3)
        _ = println (both 1)
        _ = println "${loops 1 0.5}"
    in 0
