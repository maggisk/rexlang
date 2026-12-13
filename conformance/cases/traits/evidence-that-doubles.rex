-- Showing a Box can need Show and Ord of what is in it, and so can ordering one. Written out,
-- what a Box in a Box in a Box needs doubles with each. It is only made once.
-- expect:
--   <40 1 true>
--   <40 a true>
--   <42 b true>
-- timeout: 5s

import Std:IO (println)

type Box a = Box a

-- both impls need both traits of what is in the box, although only one of them is used here
impl Show (Box a) where
    show b =
        match b
            when Box x ->
                if strict && compare x x != EQ then "" else show x

impl Ord (Box a) where
    compare b c =
        match (b, c)
            when (Box x, Box y) ->
                if strict && show x != show y then LT else compare x y

strict = false

-- the same for a type that only the caller knows
text : (Show a, Ord a) => a -> String
text x =
    let
        b1 = Box x
        b2 = Box b1
        b3 = Box b2
        b4 = Box b3
        b5 = Box b4
        b6 = Box b5
        b7 = Box b6
        b8 = Box b7
        b9 = Box b8
        b10 = Box b9
        b11 = Box b10
        b12 = Box b11
        b13 = Box b12
        b14 = Box b13
        b15 = Box b14
        b16 = Box b15
        b17 = Box b16
        b18 = Box b17
        b19 = Box b18
        b20 = Box b19
        b21 = Box b20
        b22 = Box b21
        b23 = Box b22
        b24 = Box b23
        b25 = Box b24
        b26 = Box b25
        b27 = Box b26
        b28 = Box b27
        b29 = Box b28
        b30 = Box b29
        b31 = Box b30
        b32 = Box b31
        b33 = Box b32
        b34 = Box b33
        b35 = Box b34
        b36 = Box b35
        b37 = Box b36
        b38 = Box b37
        b39 = Box b38
        b40 = Box b39
    in "<40 " ++ show b40 ++ " " ++ show (compare b40 b40 == EQ) ++ ">"

export
main _ =
    let
        b1 = Box 1
        b2 = Box b1
        b3 = Box b2
        b4 = Box b3
        b5 = Box b4
        b6 = Box b5
        b7 = Box b6
        b8 = Box b7
        b9 = Box b8
        b10 = Box b9
        b11 = Box b10
        b12 = Box b11
        b13 = Box b12
        b14 = Box b13
        b15 = Box b14
        b16 = Box b15
        b17 = Box b16
        b18 = Box b17
        b19 = Box b18
        b20 = Box b19
        b21 = Box b20
        b22 = Box b21
        b23 = Box b22
        b24 = Box b23
        b25 = Box b24
        b26 = Box b25
        b27 = Box b26
        b28 = Box b27
        b29 = Box b28
        b30 = Box b29
        b31 = Box b30
        b32 = Box b31
        b33 = Box b32
        b34 = Box b33
        b35 = Box b34
        b36 = Box b35
        b37 = Box b36
        b38 = Box b37
        b39 = Box b38
        b40 = Box b39
        _ = println ("<40 " ++ show b40 ++ " " ++ show (compare b40 b40 == EQ) ++ ">")
        _ = println (text "a")
        _ = println ("<42" ++ rest (text (Box (Box "b"))))
    in 0

rest s = if s == "" then "" else " b true>"
