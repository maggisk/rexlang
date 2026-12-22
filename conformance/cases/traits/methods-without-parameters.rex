-- A method can be written without parameters and mention itself, if that works nothing out: a function that is only mentioned, and an impl that
-- uses what it gets for its type argument in a function only.
-- expect:
--   (1 (2 3))
--   <1 <2 3>>
--   true false
--   LT GT
--   T Some T Some T Some T None
--   W 1 P 1 100 Q
--   W 100 Q P W 1 P 1 100 Q W 1 P 1 100 Q

import Std:IO (println)

type T = L Int | N T T

wrap f t =
    match t
        when L n ->
            "${n}"
        when N a b ->
            "(" ++ f a ++ " " ++ f b ++ ")"

impl Show T where
    show = wrap show

trait Pretty a where
    pretty : a -> String

around open close f t =
    match t
        when L n ->
            "${n}"
        when N a b ->
            open ++ f a ++ " " ++ f b ++ close

impl Pretty T where
    pretty = around "<" ">" pretty

-- Eq and Ord, each through a function that gets it
type S = Z | S S

sameBy f a b =
    match (a, b)
        when (Z, Z) ->
            true
        when (S x, S y) ->
            f x y
        when _ ->
            false

orderBy f a b =
    match (a, b)
        when (Z, Z) ->
            EQ
        when (Z, _) ->
            LT
        when (_, Z) ->
            GT
        when (S x, S y) ->
            f x y

impl Eq S where
    eq = sameBy eq

impl Ord S where
    compare = orderBy compare

-- A method that is no function: what makes a value of a number
type Dec a = Dec (Int -> a)

trait Decx a where
    dec : Dec a

type Opt a = None | Some a

run d n =
    match d
        when Dec f ->
            f n

mapd f d = Dec (\n -> f (run d n))

impl Decx (Opt a) where
    dec =
        Dec \n ->
            if n == 0 then
                None
            else
                Some (run dec (n - 1))

type U = T (Opt U)

impl Decx U where
    dec = mapd T dec

showU u =
    match u
        when T None ->
            "T None"
        when T (Some v) ->
            "T Some " ++ showU v

-- The methods of an impl can differ in what they work out
trait Sample a where
    small : a
    large : a

type P a = P a a | Q

impl Sample (P a) where
    small = Q
    large = P small large

type W = W Int (P Int) (P W)

impl Sample Int where
    small = 1
    large = 100

impl Sample W where
    small = W small large small
    large = W large small (if 1 > 2 then large else P small small)

export
main _ =
    let
        three = N (L 1) (N (L 2) (L 3))
        _ = println three
        _ = println (pretty three)
        _ = println "${S (S Z) == S (S Z)} ${S Z == S (S Z)}"
        _ = println "${compare Z (S Z)} ${compare (S (S Z)) (S Z)}"
        _ = println (showU (run dec 3))
        _ = println W:small
        _ = println W:large
    in 0
